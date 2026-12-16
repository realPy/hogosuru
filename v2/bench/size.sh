#!/bin/sh
# Prints the size of size/button, next to an empty program and to one linking
# only syscall/js, which the Go runtime needs to react to events. Fails if
# hogosuru adds more than MAX_KB, uncompressed, to the latter.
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
