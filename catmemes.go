// Package catmemes embeds cats.json.
package catmemes

import _ "embed"

//go:embed cats.json
var CatsJSON []byte
