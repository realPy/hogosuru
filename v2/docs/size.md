# Size and speed

## Go to develop, TinyGo to publish

The same source builds with both. Go compiles fast and gives clear messages in
the console; TinyGo makes programs about twenty times smaller.

| Brotli | Go 1.27 | TinyGo 0.45 `-no-debug -opt=z` | and `-scheduler=none` |
|---|---|---|---|
| a button (`bench/size/button`) | 454 KB | 19 KB | 9 KB |
| a small application (`bench/size/app`) | 517 KB | 45 KB | 26 KB |

```sh
tinygo build -target wasm -no-debug -opt=z -o app.wasm .
```

- `-no-debug` removes the names of the functions: a panic only says
  `unreachable`. Build without it, or with Go, to know where it is.
- `-opt=z` favors the size over the speed, with little difference in a page.
- `-scheduler=none` removes the goroutines, and halves a program that does not
  use them. It is refused for programs waiting for the browser: `storage`,
  `fetch`, `webcrypto`, `module`, or a page with `ui.Loader`.

Serve the `.wasm` compressed: brotli divides it by about four, gzip by three.
A program only contains what it uses of `dom`.

## Differences between Go and TinyGo

- **An `int` has 32 bits with TinyGo**, 64 with Go. A computation exceeding
  2³¹, a size in bytes, a time in nanoseconds, a product such as `i*i`, must use
  `int64`, or it overflows silently with TinyGo only.
- TinyGo has a simpler garbage collector: avoid allocating in loops that run at
  each frame.
- Some packages of the standard library are partial with TinyGo, notably
  `reflect`; `go vet` and the tests with both compilers find them.

Test with both: `GOOS=js GOARCH=wasm go test -exec hogorun`, and `tinygo test
-target wasm` run by `hogorun -wasm-exec`, see the [README](../README.md#tests).

## What makes a program big

With TinyGo, a few packages or constructions bring much code:

| Avoid | Because | Instead |
|---|---|---|
| `fmt` | reflection, all the formats | `strconv`, concatenation, `println` to debug |
| `encoding/json` | reflection | the `JSON` of the browser through `core`, or a small reader for your type |
| `net/http` | the whole client | package `fetch` |
| `strconv.Atoi` | its error brings reflection | a loop on the digits, or `strconv.ParseInt` once in the program |
| comparing interfaces, `errors.Is` on them | the comparison of any types | compare concrete values; `core.IsNull(err)` |
| `time.Format` for the user | the names of months and days in English only | package `locale`, which asks the browser |

The packages of hogosuru themselves import none of these. To find what weighs,
build with `-size full`, or look at the sections with `wasm-objdump`; adding the
packages one by one is often the fastest.

## Speed

A call from Go to the browser does not go through `syscall/js`, but through
imports dedicated to it, one to two orders of magnitude cheaper. To create 1000 rows of a table, the script takes 8 ms with TinyGo, 11 ms
with Go, and 4 to 5 ms in plain JavaScript (Chrome, i7-4770HQ).

What matters most:

- `ui.List` with a key: the elements of an item are moved, not rebuilt, and all
  the changes go to the browser in a single call;
- a `Memo` for what is computed from several signals: what depends on it runs
  again only if its result changes;
- `signal.Batch` to change several signals at once;
- no work in the functions given to `Computed` that is not needed: they run at
  each change of what they read.

## Compiling

The first compilation of `dom` takes about 2 GB of memory, 16 s with Go and
40 s with TinyGo; it is then kept in the cache of the compiler. On a machine
with little memory, limit the parallel jobs: `GOFLAGS=-p=2`.
