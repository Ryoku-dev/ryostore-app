GO ?= go
PREFIX ?= /usr/local
DESTDIR ?=
BINDIR := $(DESTDIR)$(PREFIX)/bin
DATADIR := $(DESTDIR)$(PREFIX)/share

.PHONY: all build test test-core vet vet-core check-core install uninstall clean

all: build

build:
	mkdir -p build
	$(GO) build -trimpath -o build/ryostore-content ./cmd/ryostore-content
	$(GO) build -trimpath -o build/ryostore-app ./cmd/ryostore-app
	$(GO) build -trimpath -o build/ryostore-nix ./cmd/ryostore-nix
	$(GO) build -trimpath -o build/ryostore-portable ./cmd/ryostore-portable

test:
	RYOKU_LANG=en $(GO) test ./...

test-core:
	RYOKU_LANG=en $(GO) test ./internal/catalog ./internal/metadata ./internal/model ./internal/nixconfig ./internal/platform ./internal/portable ./internal/provider ./internal/service ./internal/state ./cmd/ryostore-nix ./cmd/ryostore-portable

vet:
	$(GO) vet ./...

vet-core:
	$(GO) vet ./internal/catalog ./internal/metadata ./internal/model ./internal/nixconfig ./internal/platform ./internal/portable ./internal/provider ./internal/service ./internal/state ./cmd/ryostore-nix ./cmd/ryostore-portable

check-core: test-core vet-core

install: build
	install -d "$(DATADIR)/ryostore"
	cp -R content/. "$(DATADIR)/ryostore/"
	install -Dm755 build/ryostore-content $(BINDIR)/ryostore-content
	install -Dm755 build/ryostore-app $(BINDIR)/ryostore-app
	install -Dm755 build/ryostore-nix $(BINDIR)/ryostore-nix
	install -Dm755 build/ryostore-portable $(BINDIR)/ryostore-portable
	install -Dm644 packaging/dev.ryoku.Ryostore.desktop $(DATADIR)/applications/dev.ryoku.Ryostore.desktop
	install -Dm644 packaging/dev.ryoku.Ryostore.metainfo.xml $(DATADIR)/metainfo/dev.ryoku.Ryostore.metainfo.xml
	install -Dm644 assets/ryostore.svg $(DATADIR)/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg

uninstall:
	rm -f $(BINDIR)/ryostore-content
	rm -f $(BINDIR)/ryostore-app $(BINDIR)/ryostore-nix $(BINDIR)/ryostore-portable
	rm -f $(DATADIR)/applications/dev.ryoku.Ryostore.desktop
	rm -f $(DATADIR)/metainfo/dev.ryoku.Ryostore.metainfo.xml
	rm -f $(DATADIR)/icons/hicolor/scalable/apps/dev.ryoku.Ryostore.svg

clean:
	rm -rf build
