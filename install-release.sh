#!/bin/sh
# Usage: sh install-release.sh [vX.Y.Z]
set -eu

main() {
    repo=furechan/dotsync
    version=${1:-latest}
    if [ "$#" -gt 1 ] || ! printf '%s\n' "$version" | grep -Eq '^(latest|v[0-9]+\.[0-9]+\.[0-9]+)$'; then
        echo 'Usage: sh install-release.sh [vX.Y.Z]' >&2
        exit 1
    fi
    case "$(uname -s)/$(uname -m)" in
        Darwin/arm64) asset=dotsync-darwin-arm64 ;;
        Linux/arm64|Linux/aarch64) asset=dotsync-linux-arm64 ;;
        Linux/x86_64|Linux/amd64) asset=dotsync-linux-amd64 ;;
        *) echo 'Unsupported OS or architecture' >&2; exit 1 ;;
    esac

    bin=$HOME/.local/bin
    mkdir -p "$bin"
    if [ -d "$bin/dotsync" ]; then
        echo "$bin/dotsync is a directory" >&2
        exit 1
    fi
    tmp=$(mktemp -d "$bin/.dotsync-install.XXXXXXXX")
    trap 'rm -f "$tmp/$asset" "$tmp/checksums.txt"; rmdir "$tmp"' EXIT
    trap 'exit 1' HUP INT TERM

    if [ "$version" = latest ]; then
        url="https://github.com/$repo/releases/latest/download"
    else
        url="https://github.com/$repo/releases/download/$version"
    fi
    for name in "$asset" checksums.txt; do
        curl -fsSL "$url/$name" -o "$tmp/$name"
    done

    expected=$(awk -v name="$asset" '$2 == name {print $1}' "$tmp/checksums.txt")
    if command -v sha256sum >/dev/null 2>&1; then
        actual=$(sha256sum "$tmp/$asset")
    else
        actual=$(shasum -a 256 "$tmp/$asset")
    fi
    if [ "$expected" != "${actual%% *}" ]; then
        echo 'SHA-256 verification failed' >&2
        exit 1
    fi
    chmod 755 "$tmp/$asset"
    mv -f "$tmp/$asset" "$bin/dotsync"
    "$bin/dotsync" --version
}
main "$@"
