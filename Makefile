export CGO_ENABLED=0
GO ?= go
PROFILE ?= smoke

.PHONY: all build test web gen check selftest bench serve clean

all: build test

build:
	$(GO) build -o bin/tm ./cmd/tm

test:
	$(GO) test ./...

web:
	cd web && tsc -p .

gen: build
	./bin/tm gen -profile $(PROFILE)

check: build
	./bin/tm check all -profile $(PROFILE)

selftest: build
	./bin/tm selftest -profile $(PROFILE)

bench: build
	./bin/tm bench -profile $(PROFILE)

serve: build web
	./bin/tm serve -web web

clean:
	rm -rf bin out web/dist
