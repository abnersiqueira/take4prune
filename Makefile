.PHONY: test macos cli-all clean run-macos

GOCACHE ?= /tmp/take4prune-go-build

test:
	cd core && GOCACHE=$(GOCACHE) go test -v ./...

macos:
	chmod +x scripts/build-macos-app.sh
	GOCACHE=$(GOCACHE) ./scripts/build-macos-app.sh

cli-all:
	mkdir -p dist/cli
	cd core && GOCACHE=$(GOCACHE) CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -ldflags="-s -w" -o ../dist/cli/take4prune-darwin-arm64 ./cmd/take4prune
	cd core && GOCACHE=$(GOCACHE) CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -ldflags="-s -w" -o ../dist/cli/take4prune-darwin-amd64 ./cmd/take4prune
	cd core && GOCACHE=$(GOCACHE) CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -ldflags="-s -w" -o ../dist/cli/take4prune-linux-amd64 ./cmd/take4prune
	cd core && GOCACHE=$(GOCACHE) CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -ldflags="-s -w" -o ../dist/cli/take4prune-linux-arm64 ./cmd/take4prune
	cd core && GOCACHE=$(GOCACHE) CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o ../dist/cli/take4prune-windows-amd64.exe ./cmd/take4prune
	ls -lh dist/cli/

run-macos: macos
	open dist/Take4Prune.app

clean:
	rm -rf build dist
