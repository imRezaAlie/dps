package ui

import "embed"

// FS holds the operator UI, static assets, and OpenAPI document.
//
//go:embed index.html docs.html openapi.yaml static
var FS embed.FS
