package main

import (
	"context"
	"embed"
	"net/url"
	"path"
	"sync"
	"time"
)

//go:embed demo/*
var clip embed.FS

func demoMovie() (movie, error) {
	raw, err := clip.ReadFile("demo/movie.m3u8")
	if err != nil {
		return movie{}, err
	}
	return parse(raw, &url.URL{Scheme: "https", Host: "demo.invalid", Path: "/movie.m3u8"})
}

// Pace the actual encoded bytes, including container overhead, on an absolute
// clock. Two workers can share one limiter to simulate the same last mile.
type limiter struct {
	mu   sync.Mutex
	next time.Time
}

func (l *limiter) wait(ctx context.Context, size int) error {
	l.mu.Lock()
	if now := time.Now(); l.next.Before(now) {
		l.next = now
	}
	l.next = l.next.Add(time.Duration(size) * time.Second / 100000) // 0.8 Mbit/s
	wait := time.Until(l.next)
	l.mu.Unlock()
	select {
	case <-time.After(wait):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func shaped(m movie, shared bool) fetcher {
	lanes := [2]*limiter{{}, {}}
	if shared {
		lanes[1] = lanes[0]
	}
	return func(ctx context.Context, p, i int, count func(int)) ([]byte, error) {
		data, err := clip.ReadFile("demo/" + path.Base(m.urls[i]))
		if err != nil {
			return nil, err
		}
		for left := len(data); left > 0; {
			size := min(left, 10000)
			if err := lanes[p].wait(ctx, size); err != nil {
				return nil, err
			}
			count(size)
			left -= size
		}
		return data, nil
	}
}
