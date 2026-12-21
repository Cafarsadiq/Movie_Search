.PHONY: run build test docker-build docker-run

run:
	go run ./cmd/server

build:
	go build -o bin/moviesearch ./cmd/server

test:
	go test -race ./...

docker-build:
	docker build -t moviesearch .

docker-run:
	docker run --rm -p 8080:8080 --env-file .env moviesearch
