package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// Every release moves master. Before minekube/gate#1404 that made Renovate
// rebase all of its open PRs, each rebase started a full `ci` run with a macOS
// leg, and the superseded runs stayed queued: about 18 between 18:20Z and
// 18:31Z on 2026-11-30, competing with the release's own runner requests. These
// tests pin both halves of the fix.

// TestCISupersedesRunsOffMaster pins ci.yml's concurrency: a newer push to a
// branch cancels the older run, while every master run has a group of its own.
// A shared master group with cancel-in-progress false would not be enough:
// GitHub keeps one running and one pending run per group and cancels the
// pending one when another queues, so a master commit could lose its run.
func TestCISupersedesRunsOffMaster(t *testing.T) {
	raw, err := os.ReadFile(ciWorkflowPath)
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Concurrency struct {
			Group            string `yaml:"group"`
			CancelInProgress string `yaml:"cancel-in-progress"`
		} `yaml:"concurrency"`
	}
	if err := yaml.Unmarshal(raw, &workflow); err != nil {
		t.Fatal(err)
	}

	if got, want := workflow.Concurrency.Group, "ci-${{ github.ref == 'refs/heads/master' && github.run_id || github.ref }}"; got != want {
		t.Errorf("ci.yml concurrency group is %q, want %q (one group per branch, one per master run)", got, want)
	}
	if got, want := workflow.Concurrency.CancelInProgress, "true"; got != want {
		t.Errorf("ci.yml cancel-in-progress is %q, want %q (a newer branch push supersedes the older run)", got, want)
	}
}

// TestRenovateDoesNotRebaseOnEveryMasterMove pins rebaseWhen. With automerge
// rules, Renovate's default ("auto") resolves to behind-base-branch and
// rebases every open PR whenever master moves. Only the geyserlite rule keeps
// that: its fix(deps) merge cuts a release whose binaries no test holds back,
// so it must have passed ci.yml on the current master, and it is one PR.
func TestRenovateDoesNotRebaseOnEveryMasterMove(t *testing.T) {
	raw, err := os.ReadFile("renovate.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		RebaseWhen   string `json:"rebaseWhen"`
		PackageRules []struct {
			MatchPackageNames []string `json:"matchPackageNames"`
			RebaseWhen        string   `json:"rebaseWhen"`
		} `json:"packageRules"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if config.RebaseWhen != "conflicted" {
		t.Errorf("renovate.json rebaseWhen is %q, want \"conflicted\"", config.RebaseWhen)
	}
	for _, rule := range config.PackageRules {
		want := ""
		if slices.Contains(rule.MatchPackageNames, "go.minekube.com/geyserlite") {
			want = "behind-base-branch"
		}
		if rule.RebaseWhen != want {
			t.Errorf("renovate.json rule for %v has rebaseWhen %q, want %q", rule.MatchPackageNames, rule.RebaseWhen, want)
		}
	}
}
