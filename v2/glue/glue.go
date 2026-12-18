// Package glue embeds hogosuru.js, the browser side of the bridge, so that
// native tools and servers can serve the version matching the Go code.
package glue

import _ "embed"

//go:generate go run ../internal/swgen

// JS is the content of hogosuru.js, an ES module.
//
//go:embed hogosuru.js
var JS []byte

// WorkerJS is the content of hogosuru-worker.js, needed by package worker.
//
//go:embed hogosuru-worker.js
var WorkerJS []byte

// ServiceWorkerJS is the content of hogosuru-sw.js, needed by package
// serviceworker.
//
//go:embed hogosuru-sw.js
var ServiceWorkerJS []byte
