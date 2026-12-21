package main

import "testing"

func TestVersionString(t *testing.T) {
	for _, c := range []struct{ name, stamped, module, want string }{
		{"release build", "v0.1.0", "v0.0.0-20261221-abc", "v0.1.0"},
		{"go install at a tag", "", "v0.1.0", "v0.1.0"},
		{"outside a repository", "", "(devel)", "dev"},
		{"no build info", "", "", "dev"},
	} {
		if got := versionString(c.stamped, c.module); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
