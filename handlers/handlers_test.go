package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"moviesearch/users"
)

type fakeClient struct {
	search  func(ctx context.Context, query string, page int) (*users.SearchResult, error)
	popular func(ctx context.Context, page int) (*users.SearchResult, error)
	details func(ctx context.Context, id int) (*users.MovieDetails, error)
}

func (f *fakeClient) Search(ctx context.Context, query string, page int) (*users.SearchResult, error) {
	if f.search == nil {
		return nil, errors.New("Search not set")
	}
	return f.search(ctx, query, page)
}

func (f *fakeClient) Popular(ctx context.Context, page int) (*users.SearchResult, error) {
	if f.popular == nil {
		return nil, errors.New("Popular not set")
	}
	return f.popular(ctx, page)
}

func (f *fakeClient) Details(ctx context.Context, id int) (*users.MovieDetails, error) {
	if f.details == nil {
		return nil, errors.New("Details not set")
	}
	return f.details(ctx, id)
}

func setupRouter(t *testing.T, client MovieClient) http.Handler {
	t.Helper()
	if client == nil {
		client = &fakeClient{}
	}

	h, err := New(client, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	return h.Routes()
}

func TestStaticPages(t *testing.T) {
	router := setupRouter(t, nil)

	cases := []struct {
		name   string
		path   string
		code   int
		substr string
	}{
		{"home", "/", http.StatusOK, "Поиск фильмов"},
		{"not found", "/nope", http.StatusNotFound, "404"},
		{"bad id", "/movie/abc", http.StatusNotFound, "404"},
		{"zero id", "/movie/0", http.StatusNotFound, "404"},
		{"css", "/static/style.css", http.StatusOK, ":root"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tc.code {
				t.Fatalf("got status %d, want %d", w.Code, tc.code)
			}
			if !strings.Contains(w.Body.String(), tc.substr) {
				t.Errorf("expected %q in response body", tc.substr)
			}
		})
	}
}

func TestMovieHandler(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		client MovieClient
		code   int
		substr string
	}{
		{
			name: "ok",
			path: "/movie/42",
			client: &fakeClient{
				details: func(_ context.Context, id int) (*users.MovieDetails, error) {
					if id != 42 {
						t.Errorf("got id %d, want 42", id)
					}
					return &users.MovieDetails{Title: "Интерстеллар"}, nil
				},
			},
			code:   http.StatusOK,
			substr: "Интерстеллар",
		},
		{
			name: "not found",
			path: "/movie/99",
			client: &fakeClient{
				details: func(context.Context, int) (*users.MovieDetails, error) {
					return nil, users.ErrNotFound
				},
			},
			code:   http.StatusNotFound,
			substr: "404",
		},
		{
			name: "client error",
			path: "/movie/99",
			client: &fakeClient{
				details: func(context.Context, int) (*users.MovieDetails, error) {
					return nil, errors.New("timeout")
				},
			},
			code:   http.StatusBadGateway,
			substr: "upstream service error",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := setupRouter(t, tc.client)
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tc.code {
				t.Fatalf("got status %d, want %d", w.Code, tc.code)
			}
			if !strings.Contains(w.Body.String(), tc.substr) {
				t.Errorf("expected %q in response body", tc.substr)
			}
		})
	}
}

func TestNewPager(t *testing.T) {
	p := newPager("/popular", nil, 2, 5)
	if p.PrevURL != "/popular?page=1" || p.NextURL != "/popular?page=3" {
		t.Errorf("unexpected urls for middle page: prev=%q next=%q", p.PrevURL, p.NextURL)
	}

	single := newPager("/", nil, 1, 1)
	if single.PrevURL != "" || single.NextURL != "" {
		t.Errorf("expected empty urls for single page, got prev=%q next=%q", single.PrevURL, single.NextURL)
	}
}


