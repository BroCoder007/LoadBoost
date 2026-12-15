package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"sync"
	"time"
)

//go:embed web/*
var web embed.FS

type options struct {
	URL    string   `json:"url"`
	IPs    []string `json:"ips"`
	Boost  bool     `json:"boost"`
	Shared bool     `json:"shared"`
	Demo   bool     `json:"demo"`
}
type session struct {
	id string
	*engine
	manifest, init []byte
	clients        []*http.Client
	last           time.Time
}

func (s *session) stop() {
	s.close()
	for _, c := range s.clients {
		c.CloseIdleConnections()
	}
}

func open(ctx context.Context, o options) (*session, []variant, error) {
	var m movie
	var fetch fetcher
	var err error
	s := &session{id: rand.Text()}
	paths := 1
	if o.Boost {
		paths = 2
	}
	if o.Demo {
		m, err = demoMovie()
		if err != nil {
			return nil, nil, err
		}
		fetch = shaped(m, o.Shared)
	} else {
		adapters, err := getAdapters(o.IPs)
		if err != nil {
			return nil, nil, err
		}
		// An explicitly selected second connection on the same route can help
		// when individual requests are slow, but it cannot add link capacity.
		for i := range paths {
			s.clients = append(s.clients, clientFor(adapters[i%len(adapters)]))
		}
		defer func() {
			if s.engine == nil {
				for _, c := range s.clients {
					c.CloseIdleConnections()
				}
			}
		}()
		data, base, err := download(ctx, s.clients[0], o.URL, 2<<20, nil)
		if err != nil {
			return nil, nil, err
		}
		m, err = parse(data, base)
		if err != nil {
			return nil, nil, err
		}
		if len(m.variants) > 0 {
			return nil, m.variants, nil
		}
		if m.initURL != "" {
			s.init, _, err = download(ctx, s.clients[0], m.initURL, maxSegment, nil)
			if err != nil {
				return nil, nil, err
			}
		}
		fetch = func(ctx context.Context, p, i int, count func(int)) ([]byte, error) {
			data, _, err := download(ctx, s.clients[p], m.urls[i], maxSegment, count)
			return data, err
		}
	}
	s.manifest = m.manifest
	s.engine = newEngine(len(m.urls), paths, fetch)
	return s, nil, nil
}

type server struct {
	mu     sync.Mutex
	active *session
}

func (s *server) replace(next *session) {
	s.mu.Lock()
	old := s.active
	s.active = next
	if next != nil {
		next.last = time.Now()
	}
	s.mu.Unlock()
	if old != nil {
		old.stop()
	}
}

func (s *server) expire() {
	for range time.Tick(30 * time.Second) {
		s.mu.Lock()
		if old := s.active; old != nil && time.Since(old.last) > 3*time.Minute {
			s.active = nil
			s.mu.Unlock()
			old.stop()
		} else {
			s.mu.Unlock()
		}
	}
}

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (s *server) start(w http.ResponseWriter, r *http.Request) {
	var o options
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&o) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	next, variants, err := open(r.Context(), o)
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	if next == nil {
		respond(w, map[string]any{"variants": variants})
		return
	}
	if r.Context().Err() != nil {
		next.stop()
		return
	}
	s.replace(next)
	respond(w, map[string]string{"id": next.id})
}

func (s *server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	a := s.active
	if a == nil || r.PathValue("id") != a.id {
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	a.last = time.Now()
	if r.Method == "POST" {
		s.active = nil
		s.mu.Unlock()
		a.stop()
		w.WriteHeader(204)
		return
	}
	s.mu.Unlock()
	switch r.PathValue("resource") {
	case "movie.m3u8":
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Write(a.manifest)
	case "init":
		w.Header().Set("Content-Type", "video/mp4")
		w.Write(a.init)
	case "stats":
		respond(w, a.stats())
	default:
		n, err := strconv.Atoi(r.PathValue("index"))
		if err != nil || n < 0 || n >= a.total {
			http.NotFound(w, r)
			return
		}
		b, err := a.get(r.Context(), n)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				http.Error(w, err.Error(), 502)
			}
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(len(b)))
		w.Write(b)
	}
}

func (s *server) handler(host string) http.Handler {
	mux := http.NewServeMux()
	assets, _ := fs.Sub(web, "web")
	mux.Handle("GET /", http.FileServerFS(assets))
	mux.HandleFunc("GET /adapters", func(w http.ResponseWriter, r *http.Request) { respond(w, adapters()) })
	mux.HandleFunc("POST /open", s.start)
	mux.HandleFunc("GET /s/{id}/{resource}", s.serve)
	mux.HandleFunc("GET /s/{id}/part/{index}", s.serve)
	mux.HandleFunc("POST /s/{id}/stop", s.serve)
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || (r.Method == "POST" && r.Header.Get("Origin") != "http://"+host) {
			http.Error(w, "local player only", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; media-src 'self' blob:; worker-src blob:; frame-ancestors 'none'; object-src 'none'")
		mux.ServeHTTP(w, r)
	}))
}
