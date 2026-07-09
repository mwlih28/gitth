# ⚓ Kaptan — geliştirme ve derleme kısayolları

BIN     := kaptan
PKG     := ./cmd/kaptan
VERSION := $(shell git describe --tags --always 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build run clean install uninstall fmt vet test cross

all: build

## build: yerel binary derle
build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) $(PKG)
	@echo "✓ $(BIN) ($(VERSION)) hazır"

## run: derleyip yerelde çalıştır (127.0.0.1:9443, ./kaptan-data)
run: build
	./$(BIN) -addr 127.0.0.1:9443 -data ./kaptan-data

## install: sisteme kur (root gerektirir)
install: build
	sudo ./install.sh

## uninstall: sistemden kaldır
uninstall:
	sudo ./install.sh --uninstall

## fmt / vet: kod düzeni ve statik denetim
fmt:
	gofmt -w .
vet:
	go vet ./...

## test: birim testleri
test:
	go test ./...

## cross: yaygın platformlar için binary üret (dist/)
cross:
	@mkdir -p dist
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/kaptan-linux-amd64 $(PKG)
	GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/kaptan-linux-arm64 $(PKG)
	@echo "✓ dist/ içinde binary'ler hazır"

clean:
	rm -f $(BIN) dist/kaptan-* /tmp/kaptan.build
	rm -rf dist
