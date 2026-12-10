.PHONY: build run demo test check package install uninstall

CARGO ?= cargo
NSH ?= nsh
PREFIX ?= $(HOME)/.local
ICON_SIZES := 16 24 32 48 64 128 256

build:
	mkdir -p build
	$(CARGO) build --release
	install -Dm755 target/release/vetra build/vetra

run: build
	./build/vetra $(ARGS)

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
	install -Dm755 build/vetra $(PREFIX)/bin/vetra
	install -Dm644 resources/vetra.svg $(PREFIX)/share/icons/hicolor/scalable/apps/vetra.svg
	install -Dm644 resources/vetra.png $(PREFIX)/share/icons/hicolor/512x512/apps/vetra.png
	for s in $(ICON_SIZES); do \
		install -Dm644 resources/icons/$$s.png $(PREFIX)/share/icons/hicolor/$${s}x$${s}/apps/vetra.png; \
	done
	install -Dm644 resources/vetra.desktop $(PREFIX)/share/applications/vetra.desktop
	-desktop-file-validate $(PREFIX)/share/applications/vetra.desktop
	-update-desktop-database $(PREFIX)/share/applications
	-gtk-update-icon-cache -f -t $(PREFIX)/share/icons/hicolor

uninstall:
	rm -f $(PREFIX)/bin/vetra \
		$(PREFIX)/share/icons/hicolor/scalable/apps/vetra.svg \
		$(PREFIX)/share/icons/hicolor/512x512/apps/vetra.png \
		$(PREFIX)/share/applications/vetra.desktop
	for s in $(ICON_SIZES); do \
		rm -f $(PREFIX)/share/icons/hicolor/$${s}x$${s}/apps/vetra.png; \
	done
	-update-desktop-database $(PREFIX)/share/applications
	-gtk-update-icon-cache -f -t $(PREFIX)/share/icons/hicolor
