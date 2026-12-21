package users

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultBaseURL  = "https://api.themoviedb.org/3"
	defaultLanguage = "ru-RU"
	defaultTimeout  = 10 * time.Second
	defaultCacheTTL = 5 * time.Minute
	maxCacheEntries = 500
	maxBodySize     = 4 << 20
)

var ErrNotFound = errors.New("tmdb: not found")

type langCtxKey struct{}

func WithLang(ctx context.Context, lang string) context.Context {
	if lang == "en" {
		return context.WithValue(ctx, langCtxKey{}, "en-US")
	}
	return context.WithValue(ctx, langCtxKey{}, "ru-RU")
}

type cacheEntry struct {
	data    []byte
	expires time.Time
}

type Option func(*Client)

func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if trimmed := strings.TrimRight(baseURL, "/"); trimmed != "" {
			c.baseURL = trimmed
		}
	}
}

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.http = hc
		}
	}
}

func WithCacheTTL(ttl time.Duration) Option {
	return func(c *Client) {
		c.cacheTTL = ttl
	}
}

type Client struct {
	apiKey   string
	baseURL  string
	language string
	http     *http.Client
	cacheTTL time.Duration

	mu    sync.RWMutex
	cache map[string]cacheEntry
}

func NewClient(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:   apiKey,
		baseURL:  defaultBaseURL,
		language: defaultLanguage,
		http:     &http.Client{Timeout: defaultTimeout},
		cacheTTL: defaultCacheTTL,
		cache:    make(map[string]cacheEntry),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) Search(ctx context.Context, query string, page int) (*SearchResult, error) {
	q := url.Values{
		"query": {query},
		"page":  {strconv.Itoa(page)},
	}

	var res SearchResult
	if err := c.get(ctx, "/search/movie", q, &res); err != nil {
		return nil, fmt.Errorf("search movies: %w", err)
	}
	return &res, nil
}

func (c *Client) Popular(ctx context.Context, page int) (*SearchResult, error) {
	q := url.Values{
		"page": {strconv.Itoa(page)},
	}

	var res SearchResult
	if err := c.get(ctx, "/movie/popular", q, &res); err != nil {
		return nil, fmt.Errorf("popular movies: %w", err)
	}
	return &res, nil
}

func (c *Client) Details(ctx context.Context, id int) (*MovieDetails, error) {
	var res MovieDetails
	if err := c.get(ctx, "/movie/"+strconv.Itoa(id), nil, &res); err != nil {
		return nil, fmt.Errorf("movie details %d: %w", id, err)
	}
	return &res, nil
}

func (c *Client) get(ctx context.Context, path string, params url.Values, out any) error {
	lang := c.langFromCtx(ctx)
	cacheKey := c.cacheKey(path, lang, params)
	if data, ok := c.fromCache(cacheKey); ok {
		return json.Unmarshal(data, out)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.buildURL(path, lang, params), nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodySize+1))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxBodySize {
		return fmt.Errorf("response exceeds %d bytes", maxBodySize)
	}

	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	c.toCache(cacheKey, body)
	return nil
}

func (c *Client) langFromCtx(ctx context.Context) string {
	if v, ok := ctx.Value(langCtxKey{}).(string); ok && v != "" {
		return v
	}
	return c.language
}

func (c *Client) buildURL(path, lang string, params url.Values) string {
	q := make(url.Values, len(params)+2)
	for k, v := range params {
		q[k] = v
	}
	q.Set("api_key", c.apiKey)
	q.Set("language", lang)
	return c.baseURL + path + "?" + q.Encode()
}

func (c *Client) cacheKey(path, lang string, params url.Values) string {
	q := make(url.Values, len(params)+1)
	for k, v := range params {
		q[k] = v
	}
	q.Set("language", lang)
	return path + "?" + q.Encode()
}

func (c *Client) fromCache(key string) ([]byte, bool) {
	c.mu.RLock()
	e, ok := c.cache[key]
	c.mu.RUnlock()

	if !ok || time.Now().After(e.expires) {
		return nil, false
	}
	return e.data, true
}

func (c *Client) toCache(key string, data []byte) {
	if c.cacheTTL <= 0 {
		return
	}

	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(c.cache) >= maxCacheEntries {
		for k, e := range c.cache {
			if now.After(e.expires) {
				delete(c.cache, k)
			}
		}
		if len(c.cache) >= maxCacheEntries {
			c.cache = make(map[string]cacheEntry)
		}
	}

	c.cache[key] = cacheEntry{
		data:    data,
		expires: now.Add(c.cacheTTL),
	}
}
