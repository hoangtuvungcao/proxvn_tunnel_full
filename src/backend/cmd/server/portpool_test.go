package main

import (
	"net"
	"testing"
)

func TestParsePortRanges(t *testing.T) {
	r, bad := parsePortRanges("3000, 18787;25000-25002,abc,9-1")
	if len(r) != 3 || len(bad) != 2 {
		t.Fatalf("got %v bad %v", r, bad)
	}
	if r[2].lo != 25000 || r[2].hi != 25002 {
		t.Fatalf("range parse wrong: %v", r[2])
	}
}

func TestAllocateSkipsExcludedAndBusy(t *testing.T) {
	// Occupy a real port so the pool must skip it.
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Skip("cannot listen")
	}
	defer ln.Close()
	busy := ln.Addr().(*net.TCPAddr).Port
	start, end := busy-2, busy+2
	pool := newPortPool(start, end, []portRange{{busy - 1, busy - 1}})

	var held []net.Listener
	defer func() {
		for _, l := range held {
			l.Close()
		}
	}()
	got := map[int]bool{}
	for i := 0; i < 3; i++ {
		port, err := pool.allocate("k", 0, nil, func(p int) error {
			l, err := bindTCP(p)
			if err == nil {
				held = append(held, l)
			}
			return err
		})
		if err != nil {
			// other processes may hold neighbouring ports in CI; tolerate
			break
		}
		if port == busy || port == busy-1 {
			t.Fatalf("allocated excluded/busy port %d", port)
		}
		if got[port] {
			t.Fatalf("port %d handed out twice", port)
		}
		got[port] = true
	}
	if len(got) == 0 {
		t.Fatal("no port allocated")
	}
}

func TestPreferredPortSameKey(t *testing.T) {
	pool := newPortPool(41000, 41100, nil)
	var l net.Listener
	bind := func(p int) error {
		var err error
		l, err = bindTCP(p)
		return err
	}
	p1, err := pool.allocate("keyA", 0, nil, bind)
	if err != nil {
		t.Skip(err)
	}
	l.Close() // client disconnected, port still owned by keyA (reservation)
	if _, err := pool.allocate("keyB", p1, nil, bind); err == nil && pool.owners[p1] == "keyB" {
		t.Fatal("other key must not take a held port")
	}
	if l != nil {
		l.Close()
	}
	p2, err := pool.allocate("keyA", p1, nil, bind)
	if err != nil || p2 != p1 {
		t.Fatalf("same key should get its port back: %d vs %d (%v)", p2, p1, err)
	}
	l.Close()
	pool.release(p1, "keyA")
	if _, held := pool.owners[p1]; held {
		t.Fatal("release failed")
	}
}

func TestCompressPorts(t *testing.T) {
	s := compressPorts(map[int]struct{}{1: {}, 2: {}, 3: {}, 7: {}, 9: {}, 10: {}})
	if s != "1-3, 7, 9-10" {
		t.Fatalf("got %q", s)
	}
}
