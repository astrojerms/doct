// Package skills contains the agent instructions distributed with doct.
package skills

import _ "embed"

// Doct is the exact bundled skill. Treat it as read-only.
//
//go:embed doct/SKILL.md
var Doct []byte
