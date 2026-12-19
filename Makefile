BIN := bin/spinloop
PKG := ./cmd/spinloop

.PHONY: build test vet clean

build:
	mkdir -p bin
	go build -o $(BIN) $(PKG)

vet:
	go vet ./...

test:
	go test ./...

clean:
	rm -rf bin
