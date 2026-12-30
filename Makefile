BINARY=bin/envy

.PHONY: build run test tidy install

build:
	go build -o $(BINARY) .

install:
	go install .

run:
	go run . $(ARGS)

test:
	go test ./...

tidy:
	go mod tidy
