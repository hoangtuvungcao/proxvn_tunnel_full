package main

import (
	"fmt"
	"testing"
	"time"
)

func TestEventRingCoalescesBoundsAndFilters(t *testing.T) {
	r := &eventRing{}
	for i := 0; i < 5; i++ {
		r.add(serverEvent{Kind: "tunnel_refused", IP: "203.0.113.9", Message: "rate limit"})
	}
	if got := r.list(0, 0); len(got) != 1 || got[0].Count != 5 {
		t.Fatalf("identical events not coalesced: %+v", got)
	}
	mark := r.list(0, 0)[0].Seq
	r.add(serverEvent{Kind: "ip_block", IP: "203.0.113.9", Message: "x"})
	if got := r.list(mark, 0); len(got) != 1 || got[0].Kind != "ip_block" {
		t.Fatalf("after filter: %+v", got)
	}
	for i := 0; i < eventRingSize+50; i++ {
		r.add(serverEvent{Kind: "tunnel_open", Message: fmt.Sprint(i)})
	}
	all := r.list(0, 0)
	if len(all) != eventRingSize || all[0].Message != fmt.Sprint(eventRingSize+49) {
		t.Fatalf("ring not bounded/newest-first: len=%d first=%q", len(all), all[0].Message)
	}
	if len(r.list(0, 10)) != 10 {
		t.Fatal("limit ignored")
	}
}

func TestSSHTunnelLifecycleIsRecordedAsEvents(t *testing.T) {
	s, addr := sshTestServer(t, nil)
	before := events().list(0, 1)
	var mark uint64
	if len(before) > 0 {
		mark = before[0].Seq
	}
	c, err := sshDial(t, addr, "tcp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Listen("tcp", "0.0.0.0:0"); err != nil {
		t.Fatal(err)
	}
	waitSSHSession(t, s, func(*clientSession) bool { return true })
	_ = c.Close()
	deadline := time.Now().Add(5 * time.Second)
	var kinds map[string]bool
	for time.Now().Before(deadline) {
		kinds = map[string]bool{}
		for _, e := range events().list(mark, 0) {
			kinds[e.Kind] = true
		}
		if kinds["tunnel_open"] && kinds["tunnel_close"] {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("lifecycle events missing: %v", kinds)
}
