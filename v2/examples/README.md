# Examples

| | |
|---|---|
| [counter](counter) | a component: signals, a memo, events, a condition |
| [todo](todo) | a list of tasks kept in IndexedDB, on two pages: router, layout, loader, keyed list |
| [worker](worker) | a computation in a web worker, the page staying responsive |

```sh
./build.sh counter                 # with Go
TINYGO=tinygo ./build.sh counter   # or TinyGo
python3 -m http.server -d counter
```

then open http://localhost:8000. `build.sh` puts next to the page what it
needs: `wasm_exec.js` of the compiler, and `hogosuru.js` with
`hogosuru-worker.js` from `glue`.

After changing a tag, run `go generate` in the directory of the example.
