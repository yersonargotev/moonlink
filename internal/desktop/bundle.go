package desktop

import (
	"bytes"
	"regexp"
	"strings"
	"text/template"
)

// BundleID is the desktop app's bundle identifier (spec #71).
const BundleID = "io.github.yersonargotev.moonlink"

// bundleVersion is the numeric part of a release version, "1.4.0" of
// "v1.4.0"; macOS wants digits and dots.
var bundleVersion = regexp.MustCompile(`^v?(\d+(\.\d+){0,2})`)

var infoPlist = template.Must(template.New("Info.plist").Parse(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>{{.ID}}</string>
	<key>CFBundleName</key>
	<string>MoonLink</string>
	<key>CFBundleDisplayName</key>
	<string>MoonLink</string>
	<key>CFBundleExecutable</key>
	<string>moonlink-desktop</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>{{.Version}}</string>
	<key>CFBundleVersion</key>
	<string>{{.Version}}</string>
	<key>CFBundleGetInfoString</key>
	<string>MoonLink {{.Full}}</string>
	<key>LSMinimumSystemVersion</key>
	<string>12.0.0</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
`))

// InfoPlist is the Info.plist of MoonLink.app for the MoonLink version
// version (app.Version, "v1.4.0" or "dev"): the bundle identifier, the
// executable, and the version, which a dev build gives as 0.0.0. Signing
// and notarization are not done here (issue #83).
func InfoPlist(version string) []byte {
	short := "0.0.0"
	if m := bundleVersion.FindStringSubmatch(version); m != nil {
		short = m[1]
	}
	var buf bytes.Buffer
	if err := infoPlist.Execute(&buf, struct{ ID, Version, Full string }{BundleID, short, strings.TrimSpace(version)}); err != nil {
		panic(err) // the template and its data are fixed
	}
	return buf.Bytes()
}
