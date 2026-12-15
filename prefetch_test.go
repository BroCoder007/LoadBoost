package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

// Hold the first response open until the second transfer has finished.
// This cannot pass if the player has to ask for segment 2 before it starts.
func TestOverlappingHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	firstRequested := make(chan struct{})
	secondFinished := make(chan struct{})
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/movie0.ts":
			close(firstRequested)
			select {
			case <-secondFinished:
			case <-ctx.Done():
				return
			}
		case "/movie1.ts":
			select {
			case <-firstRequested:
			case <-ctx.Done():
				return
			}
		default:
			t.Error("unexpected segment")
			return
		}
		data, err := clip.ReadFile("demo" + r.URL.Path)
		if err != nil {
			t.Error(err)
			return
		}
		w.Write(data)
	}))
	defer remote.Close()
	e := newEngine(2, 2, func(job context.Context, path, index int, count func(int)) ([]byte, error) {
		if path != index {
			t.Errorf("unexpected path %d for %d", path, index)
		}
		part := []string{"/movie0.ts", "/movie1.ts"}[index]
		data, _, err := download(job, remote.Client(), remote.URL+part, maxSegment, count)
		if index == 1 && err == nil {
			close(secondFinished)
		}
		return data, err
	})
	defer e.close()
	for index, file := range []string{"demo/movie0.ts", "demo/movie1.ts"} {
		want, err := clip.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.get(ctx, index)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal(index, err)
		}
		if e.stats()[index].Bytes != int64(len(want)) {
			t.Fatal(e.stats())
		}
	}
}

func TestHedgeCancelsSlowPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		e := newEngine(1, 2, func(ctx context.Context, path, index int, count func(int)) ([]byte, error) {
			if path == 0 {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return []byte("rescued"), nil
		})
		b, err := e.get(t.Context(), 0)
		e.close()
		if string(b) != "rescued" || err != nil || time.Since(start) != rescueAfter {
			t.Fatal(err, time.Since(start))
		}
		if e.stats()[0].Failures != 0 || e.stats()[1].Delivered != 1 {
			t.Fatal(e.stats())
		}
	})
}
