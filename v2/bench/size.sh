#!/bin/sh
# Prints the size of size/button, next to an empty program and to one linking
# only syscall/js, which the Go runtime needs to react to events. Fails if
# hogosuru adds more than MAX_KB, uncompressed, to the latter.
#
# With TINYGO=path/to/tinygo, also builds the programs with TinyGo, and fails if
# one exceeds its limit, in KB. size/app has no goroutine, hence needs no
# scheduler.
set -eu
cd "$(dirname "$0")"
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
for p in empty runtime button; do
	GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o "$dir/$p" "./size/$p"
	printf '%-7s %8d bytes, %7d gzip\n' "$p" "$(wc -c <"$dir/$p")" "$(gzip -9c "$dir/$p" | wc -c)"
done
added=$((($(wc -c <"$dir/button") - $(wc -c <"$dir/runtime")) / 1024))
echo "added by hogosuru: $added KB"
[ "$added" -le "${MAX_KB:-80}" ]

if [ -n "${TINYGO:-}" ]; then
	tiny() { # program, limit, options
		"$TINYGO" build -target wasm -no-debug -opt=z $3 -o "$dir/tiny" "./size/$1"
		size=$(wc -c <"$dir/tiny")
		printf 'tinygo %-6s %8d bytes, %7d gzip %s\n' "$1" "$size" "$(gzip -9c "$dir/tiny" | wc -c)" "$3"
		[ "$((size / 1024))" -le "$2" ]
	}
	tiny button 80 ""
	tiny dom 85 ""
	tiny app 190 ""
	tiny app 80 -scheduler=none
fi
