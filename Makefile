.PHONY: build test check up down
build:
	mkdir -p bin
	go build -o bin/file-service ./cmd/file-service
	go build -o bin/storage-node ./cmd/storage-node
	go build -o bin/storage-cli ./cmd/storage-cli
test:
	go test -race ./...
check:
	go vet ./...
up:
	bash compose.sh dev up -d --build
down:
	bash compose.sh dev down
