package main

import (
	"os"
	"regexp"
	"testing"
)

// Blog pages are rendered by the server while every other page comes from
// scripts/build-site.py; both must reference the same immutable site.js URL,
// or one of them keeps serving a stale, year-long cached script.
func TestSiteAssetRevMatchesStaticBuilder(t *testing.T) {
	src, err := os.ReadFile("../../../../scripts/build-site.py")
	if err != nil {
		t.Skipf("build script not available: %v", err)
	}
	m := regexp.MustCompile(`(?m)^ASSET_REV = "([^"]+)"`).FindSubmatch(src)
	if m == nil {
		t.Fatal("ASSET_REV not found in scripts/build-site.py")
	}
	if got := string(m[1]); got != siteAssetRev {
		t.Fatalf("scripts/build-site.py ASSET_REV = %q, siteAssetRev = %q", got, siteAssetRev)
	}
}
