package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strconv"

	"moviesearch/web"
)

type PageData struct {
	Title  string
	Active string
	En     bool
	Data   any
}

type Pager struct {
	Page    int
	Total   int
	PrevURL string
	NextURL string
}

func newPager(basePath string, params url.Values, page, total int) Pager {
	p := Pager{Page: page, Total: total}
	if page > 1 {
		p.PrevURL = pageURL(basePath, params, page-1)
	}
	if page < total {
		p.NextURL = pageURL(basePath, params, page+1)
	}
	return p
}

func pageURL(basePath string, params url.Values, page int) string {
	v := make(url.Values, len(params)+1)
	for k, vs := range params {
		v[k] = vs
	}
	v.Set("page", strconv.Itoa(page))
	return basePath + "?" + v.Encode()
}

func buildPages() (map[string]*template.Template, error) {
	files, err := fs.Glob(web.FS, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("no page templates found")
	}

	pages := make(map[string]*template.Template, len(files))
	for _, f := range files {
		t, err := template.ParseFS(web.FS, "templates/layout.html", "templates/partials/*.html", f)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f, err)
		}
		pages[path.Base(f)] = t
	}
	return pages, nil
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, name string, status int, data PageData) {
	t, ok := h.pages[name]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}

	data.En = reqLang(r) == "en"

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "base", data); err != nil {
		h.logger.Error("render template failed", "template", name, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}
