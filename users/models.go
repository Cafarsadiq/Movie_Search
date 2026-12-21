package users

const tmdbImageBase = "https://image.tmdb.org/t/p/"

type Movie struct {
	ID          int     `json:"id"`
	Title       string  `json:"title"`
	Overview    string  `json:"overview"`
	ReleaseDate string  `json:"release_date"`
	PosterPath  string  `json:"poster_path"`
	VoteAverage float64 `json:"vote_average"`
}

func (m Movie) Year() string {
	if len(m.ReleaseDate) < 4 {
		return ""
	}
	return m.ReleaseDate[:4]
}

func (m Movie) PosterURL(size string) string {
	if m.PosterPath == "" {
		return ""
	}
	return tmdbImageBase + size + m.PosterPath
}

type SearchResult struct {
	Page       int     `json:"page"`
	Results    []Movie `json:"results"`
	TotalPages int     `json:"total_pages"`
}

type Genre struct {
	Name string `json:"name"`
}

type MovieDetails struct {
	Movie
	Tagline string  `json:"tagline"`
	Runtime int     `json:"runtime"`
	Genres  []Genre `json:"genres"`
}
