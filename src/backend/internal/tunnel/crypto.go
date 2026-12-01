package tunnel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"sync"
	"time"
)

// GenerateKey creates a 32-byte random key for AES-256
func GenerateKey() ([]byte, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	return key, nil
}

// EncryptUDP encapsulates data using AES-GCM
// Format: [Nonce 12b][Ciphertext]
func EncryptUDP(key []byte, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, aesgcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := aesgcm.Seal(nonce, nonce, plaintext, nil)
	return ciphertext, nil
}

// DecryptUDP decapsulates data using AES-GCM
func DecryptUDP(key []byte, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := aesgcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}

	nonce, encryptedData := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := aesgcm.Open(nil, nonce, encryptedData, nil)
	if err != nil {
		return nil, err
	}

	return plaintext, nil
}

// UDPRoutingKey identifies a UDP channel without exposing the TLS session's
// reconnect credential. Possessing this public routing value cannot forge a
// packet: every payload is separately authenticated with the secret.
func UDPRoutingKey(secret []byte) string {
	sum := sha256.Sum256(secret)
	return hex.EncodeToString(sum[:])
}

func udpPacketAEAD(key []byte, messageType byte, id string) (cipher.AEAD, []byte, error) {
	if len(key) != 32 {
		return nil, nil, errors.New("UDP authentication requires a 32-byte secret")
	}
	if len(id) > 65535 {
		return nil, nil, errors.New("UDP session ID too long")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	additional := make([]byte, 3+len(id))
	additional[0] = messageType
	binary.BigEndian.PutUint16(additional[1:3], uint16(len(id))) // #nosec G115 -- len(id) is checked <= 65535 above.
	copy(additional[3:], id)
	return aead, additional, nil
}

// EncryptUDPPacket authenticates the packet type and session ID as well as its
// payload, so encrypted data cannot be moved to a different session or reused
// as an unauthenticated close/handshake packet.
func EncryptUDPPacket(key []byte, messageType byte, id string, payload []byte) ([]byte, error) {
	return encryptUDPPacketAt(key, messageType, id, payload, time.Now())
}

func encryptUDPPacketAt(key []byte, messageType byte, id string, payload []byte, now time.Time) ([]byte, error) {
	aead, additional, err := udpPacketAEAD(key, messageType, id)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	plaintext := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint64(plaintext[:8], uint64(now.UnixMilli()))
	copy(plaintext[8:], payload)
	return aead.Seal(nonce, nonce, plaintext, additional), nil
}

// DecryptUDPPacket rejects payloads whose routing metadata was changed.
func DecryptUDPPacket(key []byte, messageType byte, id string, ciphertext []byte) ([]byte, error) {
	aead, additional, err := udpPacketAEAD(key, messageType, id)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) < aead.NonceSize()+aead.Overhead() {
		return nil, errors.New("UDP ciphertext too short")
	}
	plaintext, err := aead.Open(nil, ciphertext[:aead.NonceSize()], ciphertext[aead.NonceSize():], additional)
	if err != nil {
		return nil, err
	}
	if len(plaintext) < 8 {
		return nil, errors.New("UDP packet has no timestamp")
	}
	sentMillis := binary.BigEndian.Uint64(plaintext[:8])
	if sentMillis > 1<<63-1 {
		return nil, errors.New("UDP packet timestamp exceeds allowed range")
	}
	sent := int64(sentMillis)
	now := time.Now().UnixMilli()
	if sent < now-30_000 || sent > now+30_000 {
		return nil, errors.New("UDP packet timestamp outside allowed window")
	}
	return plaintext[8:], nil
}

// UDPReplayWindow rejects already authenticated packets that were captured and
// resent. The zero value is ready for use. Call Accept only after authentication.
// Keeping nonces for twice the timestamp window makes expiry safe even when a
// packet originally arrived with a clock 30 seconds ahead of this peer.
type UDPReplayWindow struct {
	mu        sync.Mutex
	nonces    map[[12]byte]int64
	nextSweep int64
}

func (w *UDPReplayWindow) Accept(ciphertext []byte) bool {
	if len(ciphertext) < 12+16+8 {
		return false
	}
	var nonce [12]byte
	copy(nonce[:], ciphertext[:12])
	now := time.Now().UnixMilli()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.nonces == nil {
		w.nonces = make(map[[12]byte]int64)
	}
	if expiry, exists := w.nonces[nonce]; exists && expiry >= now {
		return false
	}
	if len(w.nonces) >= 65536 {
		if now < w.nextSweep {
			return false
		}
		w.nextSweep = now + 1000
		for old, expiry := range w.nonces {
			if expiry < now {
				delete(w.nonces, old)
			}
		}
		if len(w.nonces) >= 65536 {
			return false
		}
	}
	w.nonces[nonce] = now + 60_000
	return true
}

func (w *UDPReplayWindow) Reset() {
	w.mu.Lock()
	w.nonces = nil
	w.nextSweep = 0
	w.mu.Unlock()
}
