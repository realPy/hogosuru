#!/bin/sh
# Builds an example, with what its page needs next to it:
#   ./build.sh counter            with Go
#   TINYGO=tinygo ./build.sh todo with TinyGo
# then serve the directory of the example, for example with
#   python3 -m http.server -d counter
set -e
cd "$(dirname "$0")/$1"
if [ -n "$TINYGO" ]; then
	"$TINYGO" build -target wasm -no-debug -opt=z -o app.wasm .
	cp "$("$TINYGO" env TINYGOROOT)/targets/wasm_exec.js" .
else
	GOOS=js GOARCH=wasm go build -trimpath -ldflags=-s -o app.wasm .
	cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" .
fi
cp ../../glue/hogosuru.js ../../glue/hogosuru-worker.js .
ls -l app.wasm
