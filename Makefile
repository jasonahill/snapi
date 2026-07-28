.PHONY: build install test vet clean

build:
	go build -o bin/snapi ./cmd/snapi

install:
	go install ./cmd/snapi

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin
