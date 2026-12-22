//go:build !unix

package proc

import (
	"os/exec"
	"slices"
	"testing"
)

func TestDetachForcesAskpass(t *testing.T) {
	for _, c := range []struct {
		user        string
		wantDecline bool
	}{{"", true}, {"my-askpass", false}} {
		t.Setenv("SSH_ASKPASS", c.user)
		cmd := exec.Command("git")
		NoPrompt(cmd)
		if !slices.Contains(cmd.Env, "SSH_ASKPASS_REQUIRE=force") {
			t.Errorf("SSH_ASKPASS=%q: askpass isn't forced, so ssh can ask on the console", c.user)
		}
		if got := slices.Contains(cmd.Env, "SSH_ASKPASS=false"); got != c.wantDecline {
			t.Errorf("SSH_ASKPASS=%q: declining askpass set = %v, want %v", c.user, got, c.wantDecline)
		}
	}
}
