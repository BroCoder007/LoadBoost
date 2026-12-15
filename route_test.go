package main

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestPublicSource(t *testing.T) {
	raw := os.Getenv("LOADBOOST_TEST_URL")
	if raw == "" {
		t.Skip("set LOADBOOST_TEST_URL to probe the system route or select an adapter with LOADBOOST_TEST_INTERFACE")
	}
	for _, a := range adapters() {
		if a.Name != os.Getenv("LOADBOOST_TEST_INTERFACE") && !(a.IP == "" && os.Getenv("LOADBOOST_TEST_INTERFACE") == "") {
			continue
		}
		c := clientFor(a)
		defer c.CloseIdleConnections()
		start := time.Now()
		for depth := 0; depth < 2; depth++ {
			b, u, err := download(context.Background(), c, raw, 2<<20, nil)
			if err != nil {
				t.Fatal(err)
			}
			movie, err := parse(b, u)
			if err != nil {
				t.Fatal(err)
			}
			if len(movie.variants) > 0 {
				raw = movie.variants[0].URL
				continue
			}
			data, _, err := download(context.Background(), c, movie.urls[0], maxSegment, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s received %d bytes in %v including playlists", a.Name, len(data), time.Since(start))
			return
		}
		t.Fatal("nested playlist")
	}
	t.Fatal("interface not found")
}
