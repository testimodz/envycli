BINARY=bin/envycli
DB_URL?=$(shell grep -E '^DATABASE_URL=' .env 2>/dev/null | cut -d= -f2-)

.PHONY: build run test migrate tidy install

build:
	go build -o $(BINARY) .

install:
	go install .

run:
	go run . $(ARGS)

test:
	go test ./...

migrate:
	$(BINARY) db migrate

tidy:
	go mod tidy
