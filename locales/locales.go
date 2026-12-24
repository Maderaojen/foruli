// Package locales holds every text a person reads, one file per language.
package locales

import "embed"

//go:embed *.toml
var Files embed.FS
