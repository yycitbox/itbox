// Package version holds the core platform's own version — separate from
// any module's version (see modules/*/manifest.yaml's own version field),
// and from the module registry's index (see registryclient.IndexEntry's
// MinPlatformVersion, which compares against this to decide whether a
// module update needs a newer platform first).
package version

// Version is set by hand for each release, together with its section in
// CHANGELOG.md. Images are only published when both match the tag.
var Version = "1.10.0"
