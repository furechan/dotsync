VERSION ?= dev
LDFLAGS = -s -w -X main.buildVersion=$(VERSION)
PLATFORMS = darwin/arm64 linux/arm64 linux/amd64
ARTIFACTS = $(addprefix dotsync-,$(subst /,-,$(PLATFORMS)))

.PHONY: test build dist

test:
	CGO_ENABLED=0 go test ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o dotsync ./cmd/dotsync

dist:
	mkdir -p dist
	@set -e; for target in $(PLATFORMS); do \
		os=$${target%/*}; arch=$${target#*/}; \
		echo "Building $$target"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags '$(LDFLAGS)' -o dist/dotsync-$$os-$$arch ./cmd/dotsync; \
	done
	CGO_ENABLED=0 sh scripts/licenses.sh > dist/THIRD-PARTY-NOTICES.txt
	cd ./dist && shasum -a 256 $(ARTIFACTS) THIRD-PARTY-NOTICES.txt > checksums.txt
