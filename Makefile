BINARY := gh-kamikaze
VERSION ?= dev

.PHONY: all build test vet clean install-local

all: test build

build:
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(BINARY) ./cmd/gh-kamikaze

test:
	go test ./...

vet:
	go vet ./...

install-local: build
	gh extension install .

clean:
	rm -f $(BINARY) $(BINARY).exe
