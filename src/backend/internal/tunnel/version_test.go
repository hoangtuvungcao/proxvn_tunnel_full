package tunnel

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePeerVersionAcceptsMatchingMajor(t *testing.T) {
	for _, version := range []string{Version, "9.1.2", "9.0.0-rc.1+build.2", " 9.0.1 "} {
		if err := ValidatePeerVersion(version); err != nil {
			t.Errorf("compatible peer %q rejected: %v", version, err)
		}
	}
}

func TestValidatePeerVersionRejectsLegacyMissingAndFutureVersions(t *testing.T) {
	for _, version := range []string{"", "8.0.0", "10.0.0", "9", "9.", "9.bad.0", strings.Repeat("x", 10000)} {
		err := ValidatePeerVersion(version)
		if !errors.Is(err, ErrIncompatibleVersion) || !strings.Contains(err.Error(), "update both ProxVN client and server") {
			t.Errorf("peer %q did not get an actionable compatibility error: %v", version[:min(len(version), 30)], err)
		}
		if err != nil && len(err.Error()) > 300 {
			t.Error("untrusted version produced an unbounded error")
		}
	}
}
