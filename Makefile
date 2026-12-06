PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
# VIM=1 builds tumi with vim keys on by default (--no-vim or TUMI_VIM=0 turns them off).
VIM ?= 0
LDFLAGS := $(if $(filter 1,$(VIM)),-X main.defaultVim=true)

.PHONY: build install uninstall test clean

build:
	go build -ldflags '$(LDFLAGS)' -o tumi ./cmd/tumi

install:
	mkdir -p $(BINDIR)
	go build -ldflags '$(LDFLAGS)' -o $(BINDIR)/tumi ./cmd/tumi

uninstall:
	rm -f $(BINDIR)/tumi

test:
	go vet ./...
	go test ./...

clean:
	rm -f tumi
