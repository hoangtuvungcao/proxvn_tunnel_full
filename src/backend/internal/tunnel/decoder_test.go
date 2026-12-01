package tunnel

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

type repeatingReader struct {
	value byte
	read  int
}

func (r *repeatingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = r.value
	}
	r.read += len(p)
	return len(p), nil
}

func TestControlReaderRejectsUnboundedWhitespaceAndUnknownFields(t *testing.T) {
	const budget = 1024
	for _, prefix := range []string{"", `{"ignored":"`} {
		t.Run(prefix, func(t *testing.T) {
			repeated := &repeatingReader{value: ' '}
			limit := NewControlReader(io.MultiReader(strings.NewReader(prefix), repeated), budget)
			decoder := NewDecoder(limit)
			var message Message
			if err := decoder.Decode(&message); !errors.Is(err, ErrControlMessageTooLarge) {
				t.Fatalf("decode error = %v, want size limit", err)
			}
			if repeated.read+len(prefix) != budget {
				t.Fatalf("read %d bytes, want at most %d", repeated.read+len(prefix), budget)
			}
			if err := decoder.Decode(&message); !errors.Is(err, ErrControlMessageTooLarge) {
				t.Fatalf("oversized frame error was not terminal: %v", err)
			}
		})
	}
}

func TestControlReaderResetSupportsLongLivedConnections(t *testing.T) {
	var wire bytes.Buffer
	encoder := NewEncoder(&wire)
	for i := 0; i < 100; i++ {
		if err := encoder.Encode(Message{Type: "ping", ID: strings.Repeat("x", 32)}); err != nil {
			t.Fatal(err)
		}
	}
	limit := NewControlReader(&wire, 128)
	decoder := NewDecoder(limit)
	for i := 0; i < 100; i++ {
		limit.Reset()
		var message Message
		if err := decoder.Decode(&message); err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
		if message.Type != "ping" || len(message.ID) != 32 {
			t.Fatalf("message %d corrupted: %+v", i, message)
		}
	}
	limit.Reset()
	if err := decoder.Decode(&Message{}); !errors.Is(err, io.EOF) {
		t.Fatalf("end of stream = %v", err)
	}
}

func TestControlReaderRejectsOversizedFrameAfterBufferedLookahead(t *testing.T) {
	const budget = 128
	reader := NewControlReader(strings.NewReader("{\"type\":\"ping\"}\n{\"ignored\":\""+strings.Repeat("x", 4*budget)+"\"}\n"), budget)
	decoder := NewDecoder(reader)
	if err := decoder.Decode(&Message{}); err != nil {
		t.Fatal(err)
	}
	reader.Reset()
	if err := decoder.Decode(&Message{}); !errors.Is(err, ErrControlMessageTooLarge) {
		t.Fatalf("oversized second frame = %v", err)
	}
}

func TestControlReaderPreservesBufferedProxyData(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte("GET / HTTP/1.1\r\n\r\n"),
		[]byte("\n\x00\r\n\xffbinary"),
		bytes.Repeat([]byte{0, 255, '\n', '\r'}, 4096),
	} {
		var wire bytes.Buffer
		if err := NewEncoder(&wire).Encode(Message{Type: "proxy", ID: "request", Key: "secret"}); err != nil {
			t.Fatal(err)
		}
		wire.Write(raw)
		buffered := bufio.NewReader(&wire)
		limit := NewControlReader(buffered, MaxControlMessageBytes)
		decoder := NewDecoder(limit)
		var message Message
		if err := decoder.Decode(&message); err != nil {
			t.Fatal(err)
		}
		remaining := bufio.NewReader(io.MultiReader(decoder.Buffered(), buffered))
		// The server skips exactly the JSON encoder's framing newline before
		// handing the remaining reader to its bidirectional raw proxy.
		delimiter, err := remaining.ReadByte()
		if err != nil || delimiter != '\n' {
			t.Fatalf("missing protocol delimiter: %q (%v)", delimiter, err)
		}
		got, err := io.ReadAll(remaining)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("raw proxy data lost: got %d bytes, want %d (%v)", len(got), len(raw), err)
		}
	}
}

func TestControlReaderLimitsAndZeroLengthRead(t *testing.T) {
	for _, configured := range []int{-1, 0} {
		reader := NewControlReader(strings.NewReader("{}"), configured)
		if reader.remaining != MaxControlMessageBytes {
			t.Fatalf("invalid budget %d was not defaulted", configured)
		}
	}
	reader := NewControlReader(strings.NewReader("longer"), 2)
	data, err := io.ReadAll(reader)
	if string(data) != "lo" || !errors.Is(err, ErrControlMessageTooLarge) {
		t.Fatalf("read = %q, %v", data, err)
	}
	if n, err := reader.Read(nil); n != 0 || err != nil {
		t.Fatalf("empty read = %d, %v", n, err)
	}
	reader = NewControlReader(strings.NewReader("{}"), MaxLegacyControlMessageBytes+1)
	if reader.remaining != MaxLegacyControlMessageBytes {
		t.Fatal("oversized configuration bypassed maximum")
	}
}

func TestControlReaderAllowsLegacyBodyWithExplicitBudget(t *testing.T) {
	// Exercise base64 decoding above the default control budget without making
	// the regression allocate a complete 32 MiB legacy response on every run.
	want := Message{Type: "http_request", Body: bytes.Repeat([]byte{0, 1, 255}, MaxControlMessageBytes/3)}
	var wire bytes.Buffer
	if err := json.NewEncoder(&wire).Encode(want); err != nil {
		t.Fatal(err)
	}
	limit := NewControlReader(&wire, MaxLegacyControlMessageBytes)
	decoder := NewDecoder(limit)
	var got Message
	if err := decoder.Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Body, want.Body) {
		t.Fatal("legacy HTTP body was corrupted")
	}
}
