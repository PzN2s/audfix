BINARY   := audfix
GO       := /tmp/go/bin/go
LDFLAGS  := -ldflags="-s -w"
INSTALL  := /usr/local/bin

.PHONY: build clean install strip dev run

build:
	$(GO) build $(LDFLAGS) -o $(BINARY) ./cmd/audfix

clean:
	rm -f $(BINARY)
	rm -f cover.out cover.html

install: build
	install -m 755 $(BINARY) $(INSTALL)/$(BINARY)

strip: build
	strip $(BINARY)

dev:
	$(GO) build -o $(BINARY) ./cmd/audfix

run: build
	sudo ./$(BINARY)
