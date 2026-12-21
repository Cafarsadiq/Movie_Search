package users

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func setupClient(t *testing.T, h http.HandlerFunc, opts ...Option) *Client {
	t.Helper()

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	all := append([]Option{WithBaseURL(srv.URL), WithHTTPClient(srv.Client())}, opts...)
	return NewClient("test-key", all...)
}

func TestSearch(t *testing.T) {
	c := setupClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/movie" {
			t.Errorf("got path %q, want /search/movie", r.URL.Path)
		}
		if got := r.URL.Query().Get("query"); got != "matrix" {
			t.Errorf("got query %q, want matrix", got)
		}
		if got := r.URL.Query().Get("api_key"); got != "test-key" {
			t.Errorf("got api_key %q, want test-key", got)
		}
		_, _ = w.Write([]byte(`{"page":1,"total_pages":2,"results":[{"id":603,"title":"The Matrix","release_date":"1999-03-31"}]}`))
	})

	res, err := c.Search(context.Background(), "matrix", 1)
	if err != nil {
		t.Fatalf("Search() failed: %v", err)
	}
	if len(res.Results) != 1 || res.Results[0].Title != "The Matrix" {
		t.Fatalf("unexpected results: %+v", res.Results)
	}
	if got := res.Results[0].Year(); got != "1999" {
		t.Errorf("got year %q, want 1999", got)
	}
}

func TestDetailsNotFound(t *testing.T) {
	c := setupClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})

	_, err := c.Details(context.Background(), 1)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got err %v, want ErrNotFound", err)
	}
}

func TestCache(t *testing.T) {
	var hits atomic.Int32
	c := setupClient(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"page":1,"total_pages":1,"results":[]}`))
	}, WithCacheTTL(25*time.Millisecond))

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if _, err := c.Popular(ctx, 1); err != nil {
			t.Fatalf("Popular() failed: %v", err)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("got %d hits, want 1", got)
	}

	time.Sleep(40 * time.Millisecond)

	if _, err := c.Popular(ctx, 1); err != nil {
		t.Fatalf("Popular() after expire failed: %v", err)
	}
	if got := hits.Load(); got != 2 {
		t.Errorf("got %d hits after expire, want 2", got)
	}
}

func TestPosterURL(t *testing.T) {
	empty := Movie{}
	if got := empty.PosterURL("w342"); got != "" {
		t.Errorf("got %q for empty path, want empty string", got)
	}

	m := Movie{PosterPath: "/a.jpg"}
	if got := m.PosterURL("w342"); got != "https://image.tmdb.org/t/p/w342/a.jpg" {
		t.Errorf("got %q, want full poster url", got)
	}
}
