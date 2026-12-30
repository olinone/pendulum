WAILS3 := $(shell command -v wails3 2>/dev/null || echo $(HOME)/go/bin/wails3)
VERSION := $(shell tr -d '[:space:]' < VERSION)

.PHONY: test test-frontend lint sync-version check-version build-cli build-frontend build-desktop check-cross bindings dev

test:
	GOMAXPROCS=1 nice -n 15 go test -p 1 ./...

test-frontend:
	NG_BUILD_MAX_WORKERS=1 GOMAXPROCS=1 nice -n 15 npm --prefix apps/desktop/frontend test -- --watch=false

lint:
	nice -n 15 npm --prefix apps/desktop/frontend run lint

sync-version:
	./scripts/sync-version.sh

check-version:
	./scripts/sync-version.sh --check

build-cli: check-version
	GOMAXPROCS=1 nice -n 15 go build -p 1 -ldflags "-X main.Version=v$(VERSION)" -o bin/pendulum ./cmd/pendulum

build-frontend: check-version
	NG_BUILD_MAX_WORKERS=1 GOMAXPROCS=1 nice -n 15 npm --prefix apps/desktop/frontend run build

build-desktop: check-version build-frontend
	GOMAXPROCS=1 nice -n 15 go build -p 1 -ldflags "-X main.AppVersion=v$(VERSION)" -o bin/pendulum-desktop ./apps/desktop

check-cross:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/pendulum ./internal/... ./apps/desktop
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o /dev/null ./internal/broker
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c -o /dev/null ./cmd/pendulum
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/pendulum ./internal/...
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -o /dev/null ./internal/broker
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -o /dev/null ./cmd/pendulum

bindings:
	cd apps/desktop && $(WAILS3) generate bindings -ts -d frontend/src/bindings

dev:
	cd apps/desktop && PATH="$(HOME)/go/bin:$$PATH" $(WAILS3) dev -config ./build/config.yml -port 9245
