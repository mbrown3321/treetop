package gh

import "testing"

func TestParsePicksOnePRPerBranch(t *testing.T) {
	// gh lists newest first.
	data := []byte(`[
		{"number": 9, "state": "MERGED", "headRefName": "feat/a", "isCrossRepository": false},
		{"number": 8, "state": "OPEN", "headRefName": "feat/a", "isCrossRepository": false, "isDraft": true},
		{"number": 7, "state": "OPEN", "headRefName": "feat/a", "isCrossRepository": false},
		{"number": 6, "state": "CLOSED", "headRefName": "feat/b", "isCrossRepository": false},
		{"number": 5, "state": "MERGED", "headRefName": "feat/b", "isCrossRepository": false},
		{"number": 4, "state": "MERGED", "headRefName": "feat/c", "isCrossRepository": false,
		 "title": "Add C", "url": "https://github.com/o/r/pull/4"}
	]`)
	prs, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		branch string
		number int
		state  string
		draft  bool
	}{
		{"feat/a", 8, "OPEN", true},    // the newest open PR beats a newer merged one
		{"feat/b", 6, "CLOSED", false}, // no open PR: the newest wins
		{"feat/c", 4, "MERGED", false},
	}
	for _, c := range cases {
		pr, ok := prs[c.branch]
		if !ok {
			t.Errorf("%s: no PR", c.branch)
			continue
		}
		if pr.Number != c.number || pr.State != c.state || pr.Draft != c.draft {
			t.Errorf("%s: got #%d %s draft=%v, want #%d %s draft=%v",
				c.branch, pr.Number, pr.State, pr.Draft, c.number, c.state, c.draft)
		}
	}
	if pr := prs["feat/c"]; pr.Title != "Add C" || pr.URL != "https://github.com/o/r/pull/4" {
		t.Errorf("feat/c: title/url not carried over: %+v", pr)
	}
	if len(prs) != 3 {
		t.Errorf("got %d branches, want 3", len(prs))
	}
}

func TestParseIgnoresForkPRs(t *testing.T) {
	// A merged fork PR named like a local branch must not mark it merged, or
	// prune would offer to force-delete the local branch.
	data := []byte(`[
		{"number": 3, "state": "MERGED", "headRefName": "fix/typo", "isCrossRepository": true},
		{"number": 2, "state": "OPEN", "headRefName": "main", "isCrossRepository": true},
		{"number": 1, "state": "CLOSED", "headRefName": "fix/typo", "isCrossRepository": false}
	]`)
	prs, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if pr := prs["fix/typo"]; pr.Number != 1 {
		t.Errorf("fix/typo: got #%d, want the same-repo #1", pr.Number)
	}
	if _, ok := prs["main"]; ok {
		t.Error("main: a fork PR was matched")
	}
}

func TestParseInvalidAndEmpty(t *testing.T) {
	if _, err := parse([]byte(`not json`)); err == nil {
		t.Error("want an error for invalid JSON")
	}
	prs, err := parse([]byte(`[]`))
	if err != nil || len(prs) != 0 {
		t.Errorf("empty list: got %v, %v", prs, err)
	}
}

func TestParseRollup(t *testing.T) {
	data := []byte(`[{"number": 1, "state": "OPEN", "headRefName": "x", "statusCheckRollup": [
		{"__typename": "CheckRun", "status": "COMPLETED", "conclusion": "SUCCESS"},
		{"__typename": "StatusContext", "state": "FAILURE"}
	]}]`)
	prs, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := prs["x"].Checks; got != ChecksFail {
		t.Errorf("checks = %v, want fail", got)
	}

	// Unfinished CheckRuns as gh reports them: no conclusion yet.
	data = []byte(`[{"number": 1, "state": "OPEN", "headRefName": "y", "statusCheckRollup": [
		{"__typename": "CheckRun", "status": "COMPLETED", "conclusion": "SUCCESS"},
		{"__typename": "CheckRun", "status": "IN_PROGRESS", "conclusion": ""},
		{"__typename": "CheckRun", "status": "QUEUED", "conclusion": null}
	]}]`)
	if prs, err = parse(data); err != nil {
		t.Fatal(err)
	}
	if got := prs["y"].Checks; got != ChecksPending {
		t.Errorf("checks = %v, want pending", got)
	}
}

func TestRollup(t *testing.T) {
	run := func(conclusion string) check { return check{Conclusion: conclusion} } // CheckRun
	ctx := func(state string) check { return check{State: state} }                // StatusContext
	unfinished := run("")                                                         // queued or in progress
	cases := []struct {
		name   string
		checks []check
		want   Checks
	}{
		{"no checks", nil, ChecksNone},
		{"all success", []check{run("SUCCESS"), ctx("SUCCESS")}, ChecksPass},
		{"neutral and skipped pass", []check{run("NEUTRAL"), run("SKIPPED")}, ChecksPass},
		{"run unfinished", []check{run("SUCCESS"), unfinished}, ChecksPending},
		{"pending then success", []check{unfinished, run("SUCCESS")}, ChecksPending},
		{"status pending", []check{ctx("PENDING")}, ChecksPending},
		{"status expected", []check{ctx("EXPECTED")}, ChecksPending},
		{"run failure", []check{run("FAILURE")}, ChecksFail},
		{"run cancelled", []check{run("CANCELLED")}, ChecksFail},
		{"run timed out", []check{run("TIMED_OUT")}, ChecksFail},
		{"run action required", []check{run("ACTION_REQUIRED")}, ChecksFail},
		{"run startup failure", []check{run("STARTUP_FAILURE")}, ChecksFail},
		{"status error", []check{ctx("ERROR")}, ChecksFail},
		{"failure after pending", []check{unfinished, ctx("FAILURE")}, ChecksFail},
		{"failure before pending", []check{ctx("FAILURE"), unfinished}, ChecksFail},
		{"lowercase values", []check{ctx("failure")}, ChecksFail},
	}
	for _, c := range cases {
		if got := rollup(c.checks); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
