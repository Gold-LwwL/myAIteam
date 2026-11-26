BINARY := bin/project-center

.PHONY: build test tidy clean run

build:
	go build -o $(BINARY) ./cmd/server

test:
	go test ./...

tidy:
	go mod tidy

clean:
	rm -rf $(BINARY)

run:
	go run ./cmd/server --config configs/config.example.toml
