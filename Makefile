.PHONY: build run test check e2e install uninstall

GO ?= go
PREFIX ?= $(HOME)/.local

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o build/gobox .

run: build
	./build/gobox $(ARGS)

test:
	$(GO) test -count=1 ./...

check:
	$(GO) vet ./...
	python3 -m py_compile scripts/e2e.py

e2e:
	CGO_ENABLED=0 $(GO) build -tags e2e -o build/gobox-e2e .
	python3 scripts/e2e.py

# User-level install: no sudo, and the Omarchy launcher picks up the desktop entry.
install: build
	install -Dm755 build/gobox $(PREFIX)/bin/gobox
	install -Dm644 resources/gobox.svg $(PREFIX)/share/icons/hicolor/scalable/apps/gobox.svg
	install -Dm644 resources/gobox.png $(PREFIX)/share/icons/hicolor/512x512/apps/gobox.png
	install -Dm644 resources/gobox.desktop $(PREFIX)/share/applications/gobox.desktop
	-desktop-file-validate $(PREFIX)/share/applications/gobox.desktop
	-update-desktop-database $(PREFIX)/share/applications
	-gtk-update-icon-cache -f -t $(PREFIX)/share/icons/hicolor

uninstall:
	rm -f $(PREFIX)/bin/gobox \
		$(PREFIX)/share/icons/hicolor/scalable/apps/gobox.svg \
		$(PREFIX)/share/icons/hicolor/512x512/apps/gobox.png \
		$(PREFIX)/share/applications/gobox.desktop
	-update-desktop-database $(PREFIX)/share/applications
