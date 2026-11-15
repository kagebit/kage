// Package rules embeds rules.yaml, the single source of truth shared with compose-city.
package rules

import _ "embed"

//go:embed rules.yaml
var YAML []byte
