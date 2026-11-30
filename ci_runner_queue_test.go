package main

import (
	"encoding/json"
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

// Every release moves master. Before minekube/gate#1404 that made Renovate
// rebase all of its open PRs, each rebase started a full `ci` run with a macOS
// leg, and the superseded runs stayed queued: about 18 between 18:20Z and
// 18:31Z on 2026-11-30, competing with the release's own runner requests. These
// tests pin both halves of the fix.

// TestCISupersedesRunsOffMaster pins ci.yml's concurrency: a newer push to a
// branch cancels the older run, while master is never cancelled so every
// master commit keeps a complete run.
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

	if got, want := workflow.Concurrency.Group, "ci-${{ github.ref }}"; got != want {
		t.Errorf("ci.yml concurrency group is %q, want %q (one run per branch)", got, want)
	}
	if got, want := workflow.Concurrency.CancelInProgress, "${{ github.ref != 'refs/heads/master' }}"; got != want {
		t.Errorf("ci.yml cancel-in-progress is %q, want %q (supersede off master, never on master)", got, want)
	}
}

// TestRenovateDoesNotRebaseOnEveryMasterMove pins rebaseWhen. With automerge
// rules, Renovate's default ("auto") resolves to behind-base-branch and
// rebases every open PR whenever master moves; master requires no up-to-date
// check, so rebasing only on conflict loses nothing.
func TestRenovateDoesNotRebaseOnEveryMasterMove(t *testing.T) {
	raw, err := os.ReadFile("renovate.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		RebaseWhen string `json:"rebaseWhen"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if config.RebaseWhen != "conflicted" {
		t.Errorf("renovate.json rebaseWhen is %q, want \"conflicted\"", config.RebaseWhen)
	}
}
