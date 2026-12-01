package tunnel

import (
	"bytes"
	"strings"
	"sync"
)

const (
	MaxQueuedControlMessages = 256
	MaxQueuedControlBytes    = 16 << 20
	queuedMessageOverhead    = 512
	queuedHeaderOverhead     = 64
)

type ControlMessageQueue struct {
	mu          sync.Mutex
	messages    []Message
	queuedBytes int
}

func NewControlMessageQueue() *ControlMessageQueue {
	return &ControlMessageQueue{
		messages: make([]Message, 0),
	}
}

// Push retains an independent snapshot of msg. New messages are rejected when
// the queue is full, preserving the ordering of messages already accepted.
func (q *ControlMessageQueue) Push(msg Message) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.messages) >= MaxQueuedControlMessages {
		return false
	}
	size, ok := retainedMessageSize(msg)
	if !ok || size > MaxQueuedControlBytes-q.queuedBytes {
		return false
	}
	q.messages = append(q.messages, cloneQueuedMessage(msg))
	q.queuedBytes += size
	return true
}

// Include all variable-size fields plus approximate struct/map overhead. Stop
// counting before arithmetic can overflow or an oversized header map is walked.
func retainedMessageSize(msg Message) (int, bool) {
	size := queuedMessageOverhead
	add := func(bytes int) bool {
		if bytes > MaxQueuedControlBytes-size {
			return false
		}
		size += bytes
		return true
	}
	if !add(len(msg.Body)) {
		return 0, false
	}
	for _, value := range []string{msg.Type, msg.Key, msg.ClientID, msg.Target, msg.ID, msg.Error, msg.Version, msg.Protocol, msg.RemoteAddr, msg.Payload, msg.Subdomain, msg.Method, msg.Path, msg.UDPSecret, msg.BaseDomain, msg.PublicHost, msg.Token, msg.Account} {
		if !add(len(value)) {
			return 0, false
		}
	}
	if len(msg.Headers) > (MaxQueuedControlBytes-size)/queuedHeaderOverhead {
		return 0, false
	}
	for key, value := range msg.Headers {
		if !add(queuedHeaderOverhead) || !add(len(key)) || !add(len(value)) {
			return 0, false
		}
	}
	return size, true
}

func cloneQueuedMessage(msg Message) Message {
	// Copy backing allocations as well as containers. A one-byte body slice or
	// substring must not keep a much larger original allocation alive offline.
	for _, value := range []*string{&msg.Type, &msg.Key, &msg.ClientID, &msg.Target, &msg.ID, &msg.Error, &msg.Version, &msg.Protocol, &msg.RemoteAddr, &msg.Payload, &msg.Subdomain, &msg.Method, &msg.Path, &msg.UDPSecret, &msg.BaseDomain, &msg.PublicHost, &msg.Token, &msg.Account} {
		*value = strings.Clone(*value)
	}
	msg.Body = bytes.Clone(msg.Body)
	if msg.Headers != nil {
		headers := make(map[string]string, len(msg.Headers))
		for key, value := range msg.Headers {
			headers[strings.Clone(key)] = strings.Clone(value)
		}
		msg.Headers = headers
	}
	return msg
}

func (q *ControlMessageQueue) PopAll() []Message {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.messages) == 0 {
		return nil
	}
	res := q.messages
	q.messages = nil
	q.queuedBytes = 0
	return res
}

func (q *ControlMessageQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.messages)
}
