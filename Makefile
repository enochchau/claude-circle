MODULE   := github.com/enochchau/claude-circle
BINDIR   := bin
BINARIES := claude-circle claude-circle-mcp-server

GO       := go
GOFLAGS  :=
LDFLAGS  :=

.PHONY: all build install fmt vet lint test clean

all: build

build: $(addprefix $(BINDIR)/,$(BINARIES))

$(BINDIR)/claude-circle: main.go $(wildcard cmd/*.go db/*.go)
	$(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $@ .

$(BINDIR)/claude-circle-mcp-server: $(wildcard cmd/claude-circle-mcp-server/*.go db/*.go)
	$(GO) build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $@ ./cmd/claude-circle-mcp-server

install:
	$(GO) install $(GOFLAGS) -ldflags '$(LDFLAGS)' .
	$(GO) install $(GOFLAGS) -ldflags '$(LDFLAGS)' ./cmd/claude-circle-mcp-server

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not found, skipping. Install: https://golangci-lint.run/welcome/install/"; \
	fi

test:
	$(GO) test ./...

clean:
	rm -rf $(BINDIR)
