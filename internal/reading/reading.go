// Package reading embeds the shared live and offline document controls.
package reading

import _ "embed"

//go:embed rich.css
var Style string

//go:embed rich.js
var Script string
