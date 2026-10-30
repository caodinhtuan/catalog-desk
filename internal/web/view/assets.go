// Package view embeds the application HTML templates and browser assets.
package view

import (
	"embed"
)

//go:embed templates static
var Files embed.FS
