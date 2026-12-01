package database

import (
	"net/url"
	"testing"
)

func TestWindowsDatabasePathURIs(t *testing.T) {
	for _, tc := range []struct{ path, uri string }{
		{`C:\state\db # %.sqlite`, "file:///C:/state/db%20%23%20%25.sqlite"},
		{`C:db.sqlite`, "file:///C:db.sqlite"},
		{`nested\db.sqlite`, "file:nested/db.sqlite"},
		{`\\server\share\db.sqlite`, "file:////server/share/db.sqlite"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			got := databasePathURI(tc.path).String()
			if got != tc.uri {
				t.Fatalf("path URI = %q; want %q", got, tc.uri)
			}
			parsed, err := url.Parse(got)
			if err != nil || parsed.Host != "" {
				t.Fatalf("native path became a URI authority: uri=%q, err=%v", got, err)
			}
		})
	}
}
