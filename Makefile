.PHONY: build install test clean

build:
	go build -o bin/snap ./cmd/snap

install:
	go install ./cmd/snap

test:
	go test ./...

clean:
	rm -rf bin
