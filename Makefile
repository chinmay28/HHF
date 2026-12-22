.PHONY: build build-web build-go run test test-go test-web test-android build-android fmt vet check

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# Everything: the web client, then the binary that embeds it.
build: build-web build-go

# The web client, built into internal/web/dist, which is committed so that a
# plain `go build` needs no Node. Rebuild and commit it after changing web/.
build-web:
	cd web && npm ci && npm run build

# The hhf binary: static, no cgo.
build-go:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o hhf ./cmd/hhf

# Serve from this tree at http://127.0.0.1:8127.
run:
	go run ./cmd/hhf serve

test: test-go test-web

test-go:
	go test -count=1 ./...

test-web:
	cd web && node --test

# The Android app's logic as plain JVM tests: no Android SDK needed.
test-android:
	cd apps/android && ./gradlew :core:test

# The Android app, with this tree's hhf server inside it. Needs Go, a JDK and
# the Android SDK; see apps/android/README.md.
build-android:
	cd apps/android && ./gradlew :app:assembleRelease

fmt:
	gofmt -l -w .

vet:
	go vet ./...

# What CI runs for the Go and web sides.
check: vet test
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
