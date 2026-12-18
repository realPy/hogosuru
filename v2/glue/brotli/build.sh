#!/bin/sh
# Builds ../hogosuru-brotli.wasm from this module with TinyGo, and writes
# ../hogosuru-brotli.sum, which a test of package glue checks:
#   ./build.sh                  in docker, with the image $TINYGO_IMAGE
#   TINYGO=tinygo ./build.sh    with a TinyGo installed
# go generate in this directory runs it.
set -eu
cd "$(dirname "$0")"
version=0.45.0
flags="-target=wasm-unknown -scheduler=none -no-debug -opt=z -o ../hogosuru-brotli.wasm ."
if [ -n "${TINYGO:-}" ]; then
	"$TINYGO" version | grep -q " $version " || { echo "build.sh: TinyGo $version is needed" >&2; exit 1; }
	"$TINYGO" build $flags
else
	# v2 is mounted for the replace of go.mod. The modules come from the
	# cache of the machine: the container has no network, and writes as the
	# user.
	docker run --rm --network none -u "$(id -u):$(id -g)" \
		-v "$PWD/../..:/v2" -w /v2/glue/brotli \
		-v "$(go env GOMODCACHE):/gomod:ro" -e GOMODCACHE=/gomod -e GOFLAGS=-mod=mod -e GOPROXY=off \
		-e HOME=/tmp -e XDG_CACHE_HOME=/tmp \
		"${TINYGO_IMAGE:-tinygo/tinygo:$version}" \
		sh -c "tinygo version | grep -q ' $version ' && tinygo build $flags"
fi
cd ..
{
	echo "tinygo $version $flags"
	sha256sum hogosuru-brotli.wasm brotli/build.sh brotli/go.mod brotli/go.sum $(ls brotli/*.go | grep -v _test.go)
} >hogosuru-brotli.sum
