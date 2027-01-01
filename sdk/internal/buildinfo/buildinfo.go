// Package buildinfo reads the version of the SDK a binary was built from, from Go's build information: the SDK's
// health answer and the build tool's version both report it.
package buildinfo

import "runtime/debug"

// sdkModule is the SDK's module path.
const sdkModule = "github.com/grodt-app/grodt/sdk"

// SDKVersion is the version of the SDK module the running binary was built from: its tag when built from one, as by
// `go tool` in a plugin repository or `go run …/grodt-plugin@vX.Y.Z`, else none, "(devel)" or a pseudo-version. It is
// "" when there is no build information, or when the SDK comes from a folder, such as a go.work's: not that version's
// code.
func SDKVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	mods := append([]*debug.Module{&info.Main}, info.Deps...)
	for _, m := range mods {
		if m.Path == sdkModule {
			if m.Replace != nil { // built from a folder: not that version's code
				return ""
			}
			return m.Version
		}
	}
	return ""
}
