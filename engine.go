package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

// One worker per path. A free worker takes the earliest unclaimed segment,
// so a faster path naturally handles more of the movie.
type fetcher func(ctx context.Context, path, index int, count func(int)) ([]byte, error)

const (
	window      = 6
	rescueAfter = 3 * time.Second
	maxFailures = 3
)

type pathStats struct {
	Bytes     int64 `json:"bytes"`
	Delivered int   `json:"delivered"`
	Failures  int   `json:"failures"`
	Active    int   `json:"active"` // one-based, zero when idle
	retry     time.Time
}
type segment struct {
	ctx      context.Context
	cancel   context.CancelFunc
	data     []byte
	active   [2]bool
	started  time.Time
	failures int
	err      error
}

type engine struct {
	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	changed chan struct{}
	total   int
	head    int
	pending map[int]*segment
	paths   []pathStats
	fetch   fetcher
	workers sync.WaitGroup
	first   bool
}

func newEngine(total, paths int, fetch fetcher) *engine {
	ctx, cancel := context.WithCancel(context.Background())
	e := &engine{
		ctx: ctx, cancel: cancel, total: total, head: -1, fetch: fetch,
		changed: make(chan struct{}), pending: make(map[int]*segment),
		paths: make([]pathStats, paths), first: true,
	}
	for i := range paths {
		e.workers.Go(func() { e.run(i) })
	}
	return e
}

func (e *engine) close()  { e.cancel(); e.workers.Wait() }
func (e *engine) notify() { close(e.changed); e.changed = make(chan struct{}) }

func (e *engine) stats() []pathStats {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]pathStats(nil), e.paths...)
}

func (e *engine) get(ctx context.Context, i int) ([]byte, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if i < 0 || i >= e.total {
		return nil, errors.New("invalid index")
	}
	if e.head != i {
		e.head = i
		for n, s := range e.pending {
			if n < i || n >= i+window {
				s.cancel()
				delete(e.pending, n)
			}
		}
		for n := i; n < min(i+window, e.total); n++ {
			if e.pending[n] == nil {
				job, cancel := context.WithCancel(e.ctx)
				e.pending[n] = &segment{ctx: job, cancel: cancel}
			}
		}
		e.notify()
	}
	s := e.pending[i]
	for {
		if e.pending[i] != s {
			return nil, errors.New("playback moved")
		}
		if e.ctx.Err() != nil {
			return nil, e.ctx.Err()
		}
		if s.data != nil {
			return s.data, nil
		}
		if s.failures >= maxFailures && !s.active[0] && !s.active[1] {
			return nil, s.err
		}
		changed := e.changed
		e.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
			e.mu.Lock()
			return nil, ctx.Err()
		case <-e.ctx.Done():
			e.mu.Lock()
			return nil, e.ctx.Err()
		}
		e.mu.Lock()
	}
}

// Only duplicate a late segment the player actually needs. Never race
// speculative requests. A failed path cools down so its peer can take over.
func (e *engine) pick(path int, now time.Time) (int, *segment, time.Duration) {
	if e.head < 0 {
		return 0, nil, 0
	}
	if d := e.paths[path].retry.Sub(now); d > 0 {
		return 0, nil, d
	}
	var wait time.Duration
	for n := e.head; n < min(e.head+window, e.total); n++ {
		// Start the movie on the chosen primary adapter. The second worker
		// can immediately start part two, even if it wakes first.
		if e.first && path == 1 && n == e.head {
			continue
		}
		s := e.pending[n]
		if s.data != nil || s.failures >= maxFailures || s.active[path] {
			continue
		}
		if s.active[1-path] {
			if n != e.head {
				continue
			}
			if d := s.started.Add(rescueAfter).Sub(now); d > 0 {
				wait = d
				continue
			}
		} else {
			s.started = now
		}
		s.active[path] = true
		if path == 0 && e.first {
			e.first = false
			// A peer with no later work may be asleep. Wake it so it can
			// arm the rescue timer even for a one-segment playlist.
			e.notify()
		}
		e.paths[path].Active = n + 1
		return n, s, 0
	}
	return 0, nil, wait
}

func (e *engine) run(path int) {
	for {
		e.mu.Lock()
		if e.ctx.Err() != nil {
			e.mu.Unlock()
			return
		}
		n, s, wait := e.pick(path, time.Now())
		changed := e.changed
		e.mu.Unlock()
		if s == nil {
			var tick <-chan time.Time
			if wait > 0 {
				tick = time.After(wait)
			}
			select {
			case <-changed:
			case <-tick:
			case <-e.ctx.Done():
				return
			}
			continue
		}
		data, err := e.fetch(s.ctx, path, n, func(size int) {
			e.mu.Lock()
			e.paths[path].Bytes += int64(size)
			e.mu.Unlock()
		})
		e.mu.Lock()
		p := &e.paths[path]
		p.Active = 0
		s.active[path] = false
		if s.ctx.Err() == nil {
			if err != nil {
				s.failures++
				s.err = err
				p.Failures++
				p.retry = time.Now().Add(2 * time.Second)
			} else {
				s.data = data
				s.cancel()
				p.Delivered++
			}
		}
		e.notify()
		e.mu.Unlock()
	}
}
