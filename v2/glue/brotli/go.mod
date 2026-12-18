module github.com/realPy/hogosuru/v2/glue/brotli

go 1.24

require github.com/andybalholm/brotli v1.2.2

// For the tests, run in a browser: they use this version of v2.
require github.com/realPy/hogosuru/v2 v2.1.0

replace github.com/realPy/hogosuru/v2 => ../..
