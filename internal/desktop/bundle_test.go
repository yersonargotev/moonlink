package desktop_test

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/yersonargotev/moonlink/internal/desktop"
)

// plistKeys reads an Info.plist's top-level dict into key → string value.
func plistKeys(t *testing.T, data []byte) map[string]string {
	t.Helper()
	var doc struct {
		Dict struct {
			Inner []byte `xml:",innerxml"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("Info.plist is not XML: %v\n%s", err, data)
	}
	out := map[string]string{}
	dec := xml.NewDecoder(strings.NewReader(string(doc.Dict.Inner)))
	var key string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			var v string
			if err := dec.DecodeElement(&v, &se); err != nil {
				t.Fatal(err)
			}
			if se.Name.Local == "key" {
				key = v
			} else {
				out[key] = v
			}
		}
	}
	return out
}

func TestInfoPlistNamesTheBundleAndTheCLIVersion(t *testing.T) {
	got := plistKeys(t, desktop.InfoPlist("v1.4.0"))

	want := map[string]string{
		"CFBundleIdentifier":         "io.github.yersonargotev.moonlink",
		"CFBundleName":               "MoonLink",
		"CFBundleDisplayName":        "MoonLink",
		"CFBundleExecutable":         "moonlink-desktop",
		"CFBundlePackageType":        "APPL",
		"CFBundleShortVersionString": "1.4.0",
		"CFBundleVersion":            "1.4.0",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if dev := plistKeys(t, desktop.InfoPlist("dev")); dev["CFBundleShortVersionString"] != "0.0.0" {
		t.Errorf("a dev build's version = %q, want 0.0.0 (a bundle version must be numeric)", dev["CFBundleShortVersionString"])
	}
}
