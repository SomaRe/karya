BINARY = karya
INSTALL_DIR = /usr/local/bin

.PHONY: build install test clean web

build:
	go build -o $(BINARY) .

# Build the Svelte UI into cmd/web/, which the binary embeds. The output is committed.
web:
	cd web && npm ci && npm run build

install: build
	sudo install -m 755 $(BINARY) $(INSTALL_DIR)/$(BINARY)

test:
	go test ./...

clean:
	rm -f $(BINARY)
