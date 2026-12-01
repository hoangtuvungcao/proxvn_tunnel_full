package cache

import (
	"sync"
	"testing"
	"time"
)

func TestCacheConcurrentAccessAndClose(t *testing.T) {
	c := NewCache(10, time.Minute)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				c.Set("key", j)
				c.Get("key")
				c.Stats()
			}
			c.Close()
		}()
	}
	wg.Wait()
	c.Close()
}

func TestCacheReplacementDoesNotEvictAnotherKey(t *testing.T) {
	c := NewCache(2, time.Minute)
	defer c.Close()
	c.Set("first", 1)
	c.Set("second", 2)
	c.Set("second", 3)
	if _, ok := c.Get("first"); !ok {
		t.Fatal("updating a cached key evicted an unrelated key")
	}
}

func TestCacheEvictsEmptyKeyAndRemovesExpired(t *testing.T) {
	c := NewCache(1, time.Minute)
	defer c.Close()
	c.Set("", 1)
	c.Set("next", 2)
	if _, ok := c.Get(""); ok {
		t.Fatal("empty key escaped eviction")
	}
	c.items["next"].Expiry = time.Now().Add(-time.Second)
	if _, ok := c.Get("next"); ok || len(c.items) != 0 {
		t.Fatal("expired cache entry was not removed")
	}
}

func TestCacheDisabledForInvalidLimits(t *testing.T) {
	for _, maxSize := range []int{0, -1} {
		c := NewCache(maxSize, time.Minute)
		c.Set("key", 1)
		if _, ok := c.Get("key"); ok {
			t.Fatalf("cache with maxSize %d stored a value", maxSize)
		}
		c.Close()
	}
}
