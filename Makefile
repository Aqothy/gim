run: build
	./bin/gim

build:
	go build -o bin/gim cmd/gim/main.go

test:
	go test ./...
