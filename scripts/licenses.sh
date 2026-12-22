#!/bin/sh
set -eu
cat LICENSE.txt
goroot=$(go env GOROOT)
license=$goroot/LICENSE
if [ ! -f "$license" ]; then license=$goroot/../LICENSE; fi
printf '\nGo standard library\n\n'
cat "$license"
modules=$(go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}@{{.Module.Version}} {{.Module.Dir}}{{end}}{{end}}' ./cmd/dotsync | sort -u)
printf '%s\n' "$modules" | while read -r module dir; do
    [ -n "$dir" ] || continue
    for notice in "$dir"/LICENSE*; do
        [ -f "$notice" ] || continue
        printf '\n%s %s\n\n' "$module" "${notice##*/}"
        cat "$notice"
    done
done
