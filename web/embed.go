package web

import "embed"

// FS holds the public site assets compiled into the binary.
//
//go:embed index.html privacy.html terms.html robots.txt llms.txt shared lumen memo ime
var FS embed.FS
