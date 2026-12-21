## Запуск в Docker

```bash
make docker-build
make docker-run
```
# MovieSearch

Small Go web app for searching movies and browsing popular titles in the TMDB API. Supports switching between Russian and English (saved in a cookie) and caches API responses in memory

## Stack

- Go 1.24+ (`net/http`, `html/template`, `embed`, `log/slog`)
- TMDB API v3

## Run locally

1. Clone the repo and create `.env` from `.env.example` with your TMDB API key:

```bash
git clone https://github.com/Cafarsadiq/Movie_Search.git
cd moviesearch
cp .env.example .env
```

2. Start the server:

```bash
make run
```

Open `http://localhost:8080`.

## Tests

```bash
make test
```

## Docker

```bash
make docker-build
make docker-run
```

## License

MIT
