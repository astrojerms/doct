// Package buildinfo identifies the running doct binary.
package buildinfo

import "runtime/debug"

// Version reports the Go main module version, or devel for an unversioned build.
func Version() string {
	return moduleVersion(debug.ReadBuildInfo())
}

func moduleVersion(info *debug.BuildInfo, ok bool) string {
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "devel"
	}
	return info.Main.Version
}
