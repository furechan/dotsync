.PHONY: test dist

test:
	CGO_ENABLED=0 go test ./...

dist:
	mkdir -p dist
	@set -e; for target in darwin/arm64 linux/arm64 linux/amd64; do \
		os=$${target%/*}; arch=$${target#*/}; \
		echo "Building $$target"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -o dist/dotsync-$$os-$$arch ./cmd/dotsync; \
	done
