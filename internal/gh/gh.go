// Package gh reads pull request status through the GitHub CLI.
package gh

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// Checks summarises a PR's CI status.
type Checks int

const (
	ChecksNone Checks = iota
	ChecksPending
	ChecksPass
	ChecksFail
)

// PR is the subset of pull request data treetop shows.
type PR struct {
	Number int
	State  string // OPEN, CLOSED or MERGED
	Draft  bool
	Title  string
	URL    string
	Checks Checks
}

type rawPR struct {
	Number            int    `json:"number"`
	State             string `json:"state"`
	IsDraft           bool   `json:"isDraft"`
	Title             string `json:"title"`
	URL               string `json:"url"`
	HeadRefName       string `json:"headRefName"`
	IsCrossRepository bool   `json:"isCrossRepository"`
	StatusCheckRollup []struct {
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		State      string `json:"state"`
	} `json:"statusCheckRollup"`
}

// Available reports whether the gh binary is on PATH.
func Available() bool {
	_, err := exec.LookPath("gh")
	return err == nil
}

// List returns the most relevant PR per head branch: an open one if any,
// otherwise the most recent.
func List(dir string) (map[string]PR, error) {
	cmd := exec.Command("gh", "pr", "list", "--state", "all", "--limit", "100",
		"--json", "number,state,isDraft,title,url,headRefName,isCrossRepository,statusCheckRollup")
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if i := strings.IndexByte(msg, '\n'); i > 0 {
			msg = msg[:i]
		}
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s", msg)
	}
	var raw []rawPR
	if err := json.Unmarshal(out.Bytes(), &raw); err != nil {
		return nil, err
	}
	res := map[string]PR{}
	for _, r := range raw { // gh returns newest first
		// A fork's PR can share a name with an unrelated local branch; matching
		// it could mark that branch merged and offer it for pruning.
		if r.IsCrossRepository {
			continue
		}
		if prev, ok := res[r.HeadRefName]; ok && (prev.State == "OPEN" || r.State != "OPEN") {
			continue
		}
		res[r.HeadRefName] = PR{
			Number: r.Number, State: r.State, Draft: r.IsDraft,
			Title: r.Title, URL: r.URL, Checks: rollup(r),
		}
	}
	return res, nil
}

func rollup(r rawPR) Checks {
	if len(r.StatusCheckRollup) == 0 {
		return ChecksNone
	}
	pending := false
	for _, c := range r.StatusCheckRollup {
		s := strings.ToUpper(c.Conclusion + c.State)
		switch {
		case strings.Contains(s, "FAIL"), strings.Contains(s, "ERROR"),
			strings.Contains(s, "CANCELLED"), strings.Contains(s, "TIMED_OUT"),
			strings.Contains(s, "ACTION_REQUIRED"):
			return ChecksFail
		case c.Conclusion == "" && c.State == "", strings.Contains(s, "PENDING"),
			strings.Contains(s, "EXPECTED"):
			pending = true
		}
	}
	if pending {
		return ChecksPending
	}
	return ChecksPass
}

// OpenInBrowser opens a PR's page with `gh pr view --web`.
func OpenInBrowser(dir string, number int) error {
	cmd := exec.Command("gh", "pr", "view", fmt.Sprint(number), "--web")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("gh: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
