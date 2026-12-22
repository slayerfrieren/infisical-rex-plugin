// Package assets contains the Rex integration shipped with each native build.
package assets

import "embed"

//go:embed infisical.lua infisical_blocks.lua quick.lua LICENSE cmd/infisical-rex/icons/LICENSE cmd/infisical-rex/icons/README.md
var Files embed.FS
