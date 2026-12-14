package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestModuleVersion(t *testing.T) {
	if got := moduleVersion(nil, false); got != "devel" {
		t.Errorf("missing build info: got %q, want devel", got)
	}
	for _, tc := range []struct{ version, want string }{
		{"", "devel"},
		{"(devel)", "devel"},
		{"v1.2.3", "v1.2.3"},
		{"v1.2.3+dirty", "v1.2.3+dirty"},
		{"v1.2.4-0.20260102030405-abcdef123456", "v1.2.4-0.20260102030405-abcdef123456"},
	} {
		info := &debug.BuildInfo{Main: debug.Module{Version: tc.version}}
		if got := moduleVersion(info, true); got != tc.want {
			t.Errorf("main version %q: got %q, want %q", tc.version, got, tc.want)
		}
	}
}
