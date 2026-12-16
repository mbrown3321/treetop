// Package testrepo builds throwaway git repositories for tests.
package testrepo

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Main isolates git from the user's and system config and sets a fixed
// identity for the whole test binary, then runs the tests. Call it from
// TestMain; doing this per test with t.Setenv would rule out t.Parallel.
func Main(m *testing.M) {
	env := map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "test", "GIT_COMMITTER_EMAIL": "test@example.com",
	}
	for k, v := range env {
		os.Setenv(k, v)
	}
	os.Exit(m.Run())
}

// Git runs git in dir and fails the test on error. It returns trimmed output.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	return run(t, dir, nil, args...)
}

// Commit makes an empty commit dated age ago, so tests can control the
// order in which branches sort.
func Commit(t testing.TB, dir, msg string, age time.Duration) {
	t.Helper()
	date := fmt.Sprintf("@%d +0000", time.Now().Add(-age).Unix())
	run(t, dir, []string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date},
		"commit", "-q", "--allow-empty", "-m", msg)
}

func run(t testing.TB, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
