package handlers

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"moviesearch/users"
	"moviesearch/web"
)

const maxTMDBPage = 500

type MovieClient interface {
	Search(ctx context.Context, query string, page int) (*users.SearchResult, error)
	Popular(ctx context.Context, page int) (*users.SearchResult, error)
	Details(ctx context.Context, id int) (*users.MovieDetails, error)
}

type Handler struct {
	movies MovieClient
	pages  map[string]*template.Template
	static fs.FS
	logger *slog.Logger
}

func New(client MovieClient, logger *slog.Logger) (*Handler, error) {
	if client == nil {
		return nil, errors.New("nil movie client")
	}
	if logger == nil {
		logger = slog.Default()
	}

	pages, err := buildPages()
	if err != nil {
		return nil, fmt.Errorf("build pages: %w", err)
	}

	static, err := fs.Sub(web.FS, "static")
	if err != nil {
		return nil, fmt.Errorf("sub static fs: %w", err)
	}

	return &Handler{
		movies: client,
		pages:  pages,
		static: static,
		logger: logger,
	}, nil
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.index)
	mux.HandleFunc("GET /popular", h.popular)
	mux.HandleFunc("GET /movie/{id}", h.movie)
	mux.HandleFunc("GET /lang/{code}", h.setLang)
	mux.Handle("GET /static/", cacheControl(http.StripPrefix("/static/", http.FileServerFS(h.static))))
	mux.HandleFunc("/", h.notFound)

	return chain(mux, recoverer, securityHeaders, logging)
}

type indexData struct {
	Query    string
	Searched bool
	Movies   []users.Movie
	Pager    Pager
	Error    string
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	lang := reqLang(r)
	title := "Поиск"
	if lang == "en" {
		title = "Search"
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	data := indexData{Query: q}

	if q == "" {
		h.render(w, r, "index.html", http.StatusOK, PageData{Title: title, Active: "search", Data: data})
		return
	}

	data.Searched = true
	page := pageParam(r)
	ctx := users.WithLang(r.Context(), lang)

	res, err := h.movies.Search(ctx, q, page)
	if err != nil || res == nil {
		h.logger.Error("search failed", "query", q, "page", page, "err", err)
		if lang == "en" {
			data.Error = "Search failed, please try again later"
		} else {
			data.Error = "Не удалось выполнить поиск, попробуйте позже"
		}
		h.render(w, r, "index.html", http.StatusBadGateway, PageData{Title: title, Active: "search", Data: data})
		return
	}

	data.Movies = res.Results
	data.Pager = newPager("/", url.Values{"q": {q}}, res.Page, res.TotalPages)
	h.render(w, r, "index.html", http.StatusOK, PageData{Title: title, Active: "search", Data: data})
}

type popularData struct {
	Movies []users.Movie
	Pager  Pager
	Error  string
}

func (h *Handler) popular(w http.ResponseWriter, r *http.Request) {
	lang := reqLang(r)
	title := "Популярное"
	if lang == "en" {
		title = "Popular"
	}

	page := pageParam(r)
	ctx := users.WithLang(r.Context(), lang)

	res, err := h.movies.Popular(ctx, page)
	if err != nil || res == nil {
		h.logger.Error("popular failed", "page", page, "err", err)
		errText := "Не удалось загрузить список"
		if lang == "en" {
			errText = "Failed to load movies"
		}
		h.render(w, r, "popular.html", http.StatusBadGateway, PageData{Title: title, Active: "popular", Data: popularData{Error: errText}})
		return
	}

	data := popularData{
		Movies: res.Results,
		Pager:  newPager("/popular", nil, res.Page, res.TotalPages),
	}
	h.render(w, r, "popular.html", http.StatusOK, PageData{Title: title, Active: "popular", Data: data})
}

func (h *Handler) movie(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		h.notFound(w, r)
		return
	}

	ctx := users.WithLang(r.Context(), reqLang(r))
	movie, err := h.movies.Details(ctx, id)
	if errors.Is(err, users.ErrNotFound) || (err == nil && movie == nil) {
		h.notFound(w, r)
		return
	}
	if err != nil {
		h.logger.Error("movie details failed", "id", id, "err", err)
		http.Error(w, "upstream service error", http.StatusBadGateway)
		return
	}

	h.render(w, r, "movie.html", http.StatusOK, PageData{Title: movie.Title, Data: movie})
}

func (h *Handler) setLang(w http.ResponseWriter, r *http.Request) {
	lang := "ru"
	if r.PathValue("code") == "en" {
		lang = "en"
	}

	http.SetCookie(w, &http.Cookie{
		Name:   "lang",
		Value:  lang,
		Path:   "/",
		MaxAge: 365 * 24 * 3600,
	})

	back := r.Referer()
	if back == "" {
		back = "/"
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}

func (h *Handler) notFound(w http.ResponseWriter, r *http.Request) {
	title := "Не найдено"
	if reqLang(r) == "en" {
		title = "Not found"
	}
	h.render(w, r, "404.html", http.StatusNotFound, PageData{Title: title})
}

func reqLang(r *http.Request) string {
	c, err := r.Cookie("lang")
	if err == nil && c.Value == "en" {
		return "en"
	}
	return "ru"
}

func pageParam(r *http.Request) int {
	p, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || p < 1 {
		return 1
	}
	if p > maxTMDBPage {
		return maxTMDBPage
	}
	return p
}
