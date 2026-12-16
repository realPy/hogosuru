// Package glue embeds hogosuru.js, the browser side of the bridge, so that
// native tools and servers can serve the version matching the Go code.
package glue

import _ "embed"

// JS is the content of hogosuru.js, an ES module.
//
//go:embed hogosuru.js
var JS []byte
