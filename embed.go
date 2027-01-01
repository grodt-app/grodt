package grodt

import _ "embed"

// Install is install.sh, the install script `grodt install` prints.
//
//go:embed install.sh
var Install string
