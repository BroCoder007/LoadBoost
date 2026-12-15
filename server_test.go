package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPlayerSession(t *testing.T) {
	s := &server{}
	defer s.replace(nil)
	h := s.handler("127.0.0.1")
	send := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(`{"demo":true,"boost":true}`))
		r.Header.Set("Origin", "http://127.0.0.1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	created := send("POST", "/open")
	var res struct{ ID string }
	if json.Unmarshal(created.Body.Bytes(), &res) != nil || res.ID == "" {
		t.Fatal(created.Body)
	}
	base := "/s/" + res.ID + "/"
	m := send("GET", base+"movie.m3u8")
	if m.Code != 200 || !strings.Contains(m.Body.String(), "part/11") {
		t.Fatal(m.Body)
	}
	if send("GET", base+"part/-1").Code != 404 {
		t.Fatal("negative index")
	}
	if send("GET", base+"stats").Code != 200 {
		t.Fatal("missing stats")
	}
	if send("POST", base+"stop").Code != 204 || send("GET", base+"stats").Code != 404 {
		t.Fatal("stop failed")
	}
}

func TestSecondaryRescuesFailedPrimary(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	e := newEngine(1, 2, func(ctx context.Context, path, i int, count func(int)) ([]byte, error) {
		if path == 0 {
			return nil, context.DeadlineExceeded
		}
		return []byte("ok"), nil
	})
	defer e.close()
	b, err := e.get(ctx, 0)
	if err != nil || string(b) != "ok" || e.stats()[0].Failures != 1 {
		t.Fatal(err, e.stats())
	}
}

func TestStopCancelsInflightRequests(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	started := make(chan int, 2)
	e := newEngine(2, 2, func(job context.Context, path, i int, count func(int)) ([]byte, error) {
		started <- path
		select {
		case <-job.Done():
			return nil, job.Err()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	done := make(chan error, 1)
	go func() { _, err := e.get(ctx, 0); done <- err }()
	for range 2 {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	e.close()
	if <-done == nil || ctx.Err() != nil {
		t.Fatal("stop did not cancel both transfers")
	}
}
