module github.com/realPy/hogosuru/v2/bench

go 1.24

require (
	github.com/realPy/hogosuru v0.0.0
	github.com/realPy/hogosuru/v2 v2.0.0
)

replace (
	github.com/realPy/hogosuru => ../..
	github.com/realPy/hogosuru/v2 => ..
)
