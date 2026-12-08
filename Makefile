PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
# VIM=1 builds tumi with vim keys on by default (--no-vim or TUMI_VIM=0 turns them off).
VIM ?= 0
LDFLAGS := $(if $(filter 1,$(VIM)),-X main.defaultVim=true)

.PHONY: build install uninstall test clean demo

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

demo: build
	asciinema rec --overwrite -q --window-size 90x22 -c "expect docs/demo.exp" docs/demo.cast
	agg --font-size 16 --idle-time-limit 2 docs/demo.cast docs/demo.gif
	asciinema rec --overwrite -q --window-size 110x32 -c "expect docs/math.exp" docs/math.cast
	agg --font-size 16 --idle-time-limit 2 docs/math.cast docs/math.gif
