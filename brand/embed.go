// Package brand embeds the brand token map so runtime packages can render theme
// targets without reading the repository tree.
package brand

import _ "embed"

// TokensJSON is brand/tokens/umbra.json.
//
//go:embed tokens/umbra.json
var TokensJSON []byte
