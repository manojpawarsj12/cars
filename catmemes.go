// Package catmemes holds the cat image list, built into the binaries.
package catmemes

import _ "embed"

// CatsJSON is cats.json, rebuilt by `go run ./cmd/cats manifest`.
//
//go:embed cats.json
var CatsJSON []byte
