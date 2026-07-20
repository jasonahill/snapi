.PHONY: build install test clean

build:
	go build -o bin/snapi ./cmd/snapi

install:
	go install ./cmd/snapi

test:
	go test ./...

clean:
	rm -rf bin
