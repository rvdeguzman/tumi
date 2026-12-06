PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin

.PHONY: build install uninstall test clean

build:
	go build -o tumi ./cmd/tumi

install:
	mkdir -p $(BINDIR)
	go build -o $(BINDIR)/tumi ./cmd/tumi

uninstall:
	rm -f $(BINDIR)/tumi

test:
	go vet ./...
	go test ./...

clean:
	rm -f tumi
