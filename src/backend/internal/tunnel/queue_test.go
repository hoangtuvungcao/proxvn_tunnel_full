package tunnel

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestControlQueueRejectsOverflowWithoutReordering(t *testing.T) {
	queue := NewControlMessageQueue()
	for i := 0; i < MaxQueuedControlMessages; i++ {
		if !queue.Push(Message{Type: "proxy", ID: fmt.Sprint(i)}) {
			t.Fatalf("message %d unexpectedly rejected", i)
		}
	}
	if queue.Push(Message{ID: "overflow"}) {
		t.Fatal("full queue accepted another message")
	}
	if queue.Len() != MaxQueuedControlMessages {
		t.Fatalf("queue size = %d", queue.Len())
	}
	messages := queue.PopAll()
	for i, message := range messages {
		if message.ID != fmt.Sprint(i) {
			t.Fatalf("message %d reordered: %q", i, message.ID)
		}
	}
	if queue.Len() != 0 || queue.queuedBytes != 0 || queue.messages != nil {
		t.Fatal("PopAll retained queued data")
	}
	if !queue.Push(Message{ID: "fresh"}) {
		t.Fatal("queue did not reopen after PopAll")
	}
	if got := queue.PopAll(); len(got) != 1 || got[0].ID != "fresh" {
		t.Fatalf("fresh queue returned %+v", got)
	}
	if got := queue.PopAll(); got != nil {
		t.Fatal("empty queue returned a non-nil result")
	}
}

func TestControlQueueBoundsRetainedBytes(t *testing.T) {
	queue := NewControlMessageQueue()
	body := bytes.Repeat([]byte("b"), 6<<20)
	for i := 0; i < 2; i++ {
		if !queue.Push(Message{Type: "http_response", Body: body}) {
			t.Fatal("in-budget body rejected")
		}
	}
	if queue.Push(Message{Body: body}) {
		t.Fatal("queue accepted bytes above its memory budget")
	}
	if queue.Len() != 2 || queue.queuedBytes > MaxQueuedControlBytes {
		t.Fatal("byte overflow changed queue")
	}
	queue.PopAll()
	if !queue.Push(Message{Body: body}) {
		t.Fatal("PopAll did not reset byte budget")
	}
}

func TestControlQueueAccountsForEveryMessageString(t *testing.T) {
	oversized := strings.Repeat("x", MaxQueuedControlBytes)
	messageType := reflect.TypeOf(Message{})
	for i := 0; i < messageType.NumField(); i++ {
		if messageType.Field(i).Type.Kind() != reflect.String {
			continue
		}
		message := reflect.New(messageType).Elem()
		message.Field(i).SetString(oversized)
		if NewControlMessageQueue().Push(message.Interface().(Message)) {
			t.Fatalf("string field %s escaped byte budget", messageType.Field(i).Name)
		}
	}
	for _, message := range []Message{
		{Body: []byte(oversized)},
		{Headers: map[string]string{"name": oversized}},
		{Headers: map[string]string{oversized: "value"}},
	} {
		if NewControlMessageQueue().Push(message) {
			t.Fatal("body or header escaped byte budget")
		}
	}
}

func TestControlQueueOwnsAcceptedMessageData(t *testing.T) {
	queue := NewControlMessageQueue()
	backing := make([]byte, 1024)
	backing[0] = 'a'
	message := Message{Body: backing[:1], Headers: map[string]string{"name": "original"}}
	if !queue.Push(message) {
		t.Fatal("message rejected")
	}
	backing[0] = 'b'
	message.Headers["name"] = "changed"
	message.Headers["extra"] = "new"
	got := queue.PopAll()[0]
	if string(got.Body) != "a" || got.Headers["name"] != "original" || len(got.Headers) != 1 {
		t.Fatal("queued snapshot was changed by its caller")
	}
	if cap(got.Body) >= cap(backing) {
		t.Fatal("small body retained oversized backing storage")
	}
}

func TestControlQueueConcurrentPushPop(t *testing.T) {
	var queue ControlMessageQueue // The zero value must also be usable.
	var accepted, popped atomic.Int64
	var workers sync.WaitGroup
	for i := 0; i < 20; i++ {
		workers.Add(1)
		go func(worker int) {
			defer workers.Done()
			for j := 0; j < 100; j++ {
				if queue.Push(Message{Type: "ping", ID: fmt.Sprintf("%d-%d", worker, j)}) {
					accepted.Add(1)
				}
				if queue.Len() > MaxQueuedControlMessages {
					t.Error("concurrent queue exceeded capacity")
				}
				if j%7 == 0 {
					popped.Add(int64(len(queue.PopAll())))
				}
			}
		}(i)
	}
	workers.Wait()
	popped.Add(int64(len(queue.PopAll())))
	if got, want := popped.Load(), accepted.Load(); got != want {
		t.Fatalf("popped %d accepted messages, want %d", got, want)
	}
}
