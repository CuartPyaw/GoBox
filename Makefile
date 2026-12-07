.PHONY: build run demo test check package install uninstall

CARGO ?= cargo
NSH ?= nsh
PREFIX ?= $(HOME)/.local

build:
	mkdir -p build
	$(CARGO) build --release
	install -Dm755 target/release/gobox build/gobox

run: build
	./build/gobox $(ARGS)

demo:
	./scripts/demo.sh $(ARGS)

test:
	$(CARGO) test

check:
	$(CARGO) clippy --all-targets -- -D warnings

package:
	$(NSH) package --target linux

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
