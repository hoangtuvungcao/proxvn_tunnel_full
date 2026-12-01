package tunnel

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

func TestUDPPacketAuthentication(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	for _, payload := range [][]byte{nil, []byte("packet")} {
		packet, err := EncryptUDPPacket(key, 2, "session-a", payload)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecryptUDPPacket(key, 2, "session-a", packet)
		if err != nil || !bytes.Equal(got, payload) {
			t.Fatalf("roundtrip: %q, %v", got, err)
		}
		for _, metadata := range []struct {
			kind byte
			id   string
		}{{3, "session-a"}, {2, "session-b"}, {2 | 0x80, "session-a"}} {
			if _, err := DecryptUDPPacket(key, metadata.kind, metadata.id, packet); err == nil {
				t.Fatal("changed routing metadata authenticated")
			}
		}
		packet[len(packet)-1] ^= 1
		if _, err := DecryptUDPPacket(key, 2, "session-a", packet); err == nil {
			t.Fatal("modified packet authenticated")
		}
	}
	if _, err := EncryptUDPPacket(nil, 1, "", nil); err == nil {
		t.Fatal("missing secret accepted")
	}
}

func TestUDPPacketTimestampWindow(t *testing.T) {
	key := bytes.Repeat([]byte{4}, 32)
	for _, delta := range []time.Duration{-time.Minute, time.Minute} {
		packet, err := encryptUDPPacketAt(key, 1, "", nil, time.Now().Add(delta))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecryptUDPPacket(key, 1, "", packet); err == nil {
			t.Fatalf("timestamp %v accepted", delta)
		}
	}
}

func TestUDPReplayWindowConcurrent(t *testing.T) {
	key := bytes.Repeat([]byte{9}, 32)
	packet, err := EncryptUDPPacket(key, 1, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	var window UDPReplayWindow
	var wg sync.WaitGroup
	accepted := make(chan bool, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); accepted <- window.Accept(packet) }()
	}
	wg.Wait()
	close(accepted)
	count := 0
	for ok := range accepted {
		if ok {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("accepted %d replays, want one", count)
	}
	if UDPRoutingKey(key) == string(key) || len(UDPRoutingKey(key)) != 64 {
		t.Fatal("invalid routing token")
	}
}
