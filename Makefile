VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all web build build-arm64 test package clean

all: web build

web:
	cd web && npm ci && npm run build

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o build/amd64/portpanel ./cmd/portpanel

build-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o build/arm64/portpanel ./cmd/portpanel

test:
	go vet ./... && go test ./...

package: web build build-arm64
	mkdir -p dist
	for a in amd64 arm64; do \
		cp scripts/portpanel.sh scripts/portpanel.service build/$$a/ ; \
		tar -C build/$$a -czf dist/portpanel-linux-$$a.tar.gz portpanel portpanel.sh portpanel.service ; \
	done

clean:
	rm -rf build dist
