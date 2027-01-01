// Package web holds the built web app, embedded so the core ships as one file.
package web

import "embed"

// Dist is the output of `npm run build`; build it before compiling Go.
//
//go:embed all:dist
var Dist embed.FS
