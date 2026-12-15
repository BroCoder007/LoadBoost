package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestParallelLookaheadAndSeek(t *testing.T) {
	started := make(chan int, 20)
	release := make(chan struct{})
	e := newEngine(100, 2, func(ctx context.Context, path, i int, count func(int)) ([]byte, error) {
		started <- i
		if i == 0 {
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		count(1)
		return []byte{byte(i)}, nil
	})
	defer e.close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := e.get(ctx, 0); done <- err }()
	seen := map[int]bool{}
	for len(seen) < window {
		select {
		case n := <-started:
			seen[n] = true
		case <-ctx.Done():
			t.Fatal("prefetch stuck")
		}
	}
	if !seen[0] || !seen[window-1] {
		t.Fatal(seen)
	}
	e.mu.Lock()
	size := len(e.pending)
	e.mu.Unlock()
	if size != window {
		t.Fatal(size)
	}
	b, err := e.get(ctx, 99)
	if err != nil || b[0] != 99 {
		t.Fatal(b, err)
	}
	if <-done == nil {
		t.Fatal("old request still active")
	}
	if _, err = e.get(ctx, 100); err == nil {
		t.Fatal("past end")
	}
}

func TestPathFailure(t *testing.T) {
	e := newEngine(1, 2, func(ctx context.Context, path, i int, count func(int)) ([]byte, error) {
		return nil, errors.New("offline")
	})
	defer e.close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	go e.get(ctx, 0)
	for ctx.Err() == nil {
		stats := e.stats()
		if stats[0].Failures == 1 && stats[1].Failures == 1 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("second path did not retry")
}

func TestOrderedDelivery(t *testing.T) {
	for _, paths := range []int{1, 2} {
		e := newEngine(50, paths, func(ctx context.Context, path, i int, count func(int)) ([]byte, error) {
			count(1)
			return []byte{byte(i)}, nil
		})
		for i := range 50 {
			b, err := e.get(t.Context(), i)
			if err != nil || int(b[0]) != i {
				t.Fatal(i, err)
			}
		}
		e.close()
		var total int64
		for _, p := range e.stats() {
			total += p.Bytes
		}
		if total != 50 {
			t.Fatal(total)
		}
	}
}

func TestParse(t *testing.T) {
	base, _ := url.Parse("https://example.org/level/index.m3u8")
	raw := "#EXTM3U\n#EXT-X-VERSION:6\n#EXT-X-TARGETDURATION:5\n%s#EXTINF:5,\n../a.ts?q=1\n#EXT-X-ENDLIST\n"
	m, err := parse([]byte(fmt.Sprintf(raw, "#EXT-X-MAP:URI=\"init.mp4\"\n")), base)
	if err != nil || m.urls[0] != "https://example.org/a.ts?q=1" || m.initURL != "https://example.org/level/init.mp4" || !strings.Contains(string(m.manifest), "part/0") {
		t.Fatal(m, err)
	}
	for _, tag := range []string{"#EXT-X-KEY:METHOD=AES-128,URI=\"key\"\n", "#EXT-X-BYTERANGE:20@0\n"} {
		if _, err = parse([]byte(fmt.Sprintf(raw, tag)), base); err == nil {
			t.Fatal(tag)
		}
	}
	if _, err = parse([]byte(fmt.Sprintf(strings.ReplaceAll(raw, "#EXT-X-ENDLIST", ""), "")), base); err == nil {
		t.Fatal("accepted live")
	}
}
