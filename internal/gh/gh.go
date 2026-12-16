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
	Number            int     `json:"number"`
	State             string  `json:"state"`
	IsDraft           bool    `json:"isDraft"`
	Title             string  `json:"title"`
	URL               string  `json:"url"`
	HeadRefName       string  `json:"headRefName"`
	IsCrossRepository bool    `json:"isCrossRepository"`
	StatusCheckRollup []check `json:"statusCheckRollup"`
}

// check is one entry of statusCheckRollup: a CheckRun (conclusion, empty
// until it completes) or a StatusContext (state).
type check struct {
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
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
	return parse(out.Bytes())
}

// parse turns `gh pr list --json` output into the PR to show per head branch.
func parse(data []byte) (map[string]PR, error) {
	var raw []rawPR
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing gh pr list output: %w", err)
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
			Title: r.Title, URL: r.URL, Checks: rollup(r.StatusCheckRollup),
		}
	}
	return res, nil
}

// rollup summarises checks: any failure fails, else anything unfinished is
// pending, else they pass.
func rollup(checks []check) Checks {
	if len(checks) == 0 {
		return ChecksNone
	}
	res := ChecksPass
	for _, c := range checks {
		switch classify(c) {
		case ChecksFail:
			return ChecksFail
		case ChecksPending:
			res = ChecksPending
		}
	}
	return res
}

func classify(c check) Checks {
	// A CheckRun has a conclusion once completed; a StatusContext has a state.
	v := c.Conclusion
	if v == "" {
		v = c.State
	}
	switch strings.ToUpper(v) {
	case "FAILURE", "ERROR", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE":
		return ChecksFail
	case "", "PENDING", "EXPECTED":
		return ChecksPending // "" is a CheckRun that is queued or in progress
	default: // SUCCESS, NEUTRAL, SKIPPED, STALE
		return ChecksPass
	}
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
