.PHONY: build test vet fmt install clean

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PKG := br4zz4/thepurge/internal/version
LDFLAGS := -X $(PKG).Version=$(VERSION)

build:
	go build -ldflags "$(LDFLAGS)" -o thepurge ./cmd/thepurge

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

SIGN_IDENTITY ?= thepurge-local-signing

install: build
	install -m 0755 thepurge $(HOME)/.local/bin/thepurge
	@if [ "$$(uname -s)" = Darwin ] && security find-identity -v -p codesigning | grep -q "$(SIGN_IDENTITY)"; then \
		codesign --force -s "$(SIGN_IDENTITY)" -i br4zz4.thepurge $(HOME)/.local/bin/thepurge && echo "signed with $(SIGN_IDENTITY)"; \
	else \
		echo "unsigned: macOS will re-ask TCC access after each install (see README)"; \
	fi

clean:
	rm -f thepurge
