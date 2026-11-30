package main

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const mergeToReleasePolicy = `# Merge-to-release policy (authoritative):
# - Every push to master runs Release Please. When it finds a release-eligible
#   change, this workflow merges the generated release PR, reruns itself on
#   master, creates the tag and GitHub release, and calls release-publish.yml.
# - Merging a release-eligible change to master therefore approves that release.
#   PR text, labels, and task-local instructions such as "do not release" do not
#   suppress it. A release hold must first be implemented in this workflow and
#   protected by matching regression coverage.`

func normalizeWorkflowLineEndings(contents string) string {
	return strings.ReplaceAll(contents, "\r\n", "\n")
}

func TestNormalizeWorkflowLineEndings(t *testing.T) {
	const workflow = "name: Release Please\n\n# Merge-to-release policy (authoritative):\n"
	if got := normalizeWorkflowLineEndings(strings.ReplaceAll(workflow, "\n", "\r\n")); got != workflow {
		t.Fatalf("normalized workflow = %q, want %q", got, workflow)
	}
}

func TestReleasePleaseMergeToReleasePolicy(t *testing.T) {
	workflowBytes, err := os.ReadFile(".github/workflows/release-please.yml")
	if err != nil {
		t.Fatal(err)
	}
	contents := normalizeWorkflowLineEndings(string(workflowBytes))
	workflowBytes = []byte(contents)
	if !strings.Contains(contents, mergeToReleasePolicy) {
		t.Fatal("release-please workflow must state the authoritative merge-to-release policy")
	}

	var workflow struct {
		On struct {
			Push struct {
				Branches []string `yaml:"branches"`
			} `yaml:"push"`
			RepositoryDispatch struct {
				Types []string `yaml:"types"`
			} `yaml:"repository_dispatch"`
		} `yaml:"on"`
		Jobs map[string]struct {
			Needs any    `yaml:"needs"`
			If    string `yaml:"if"`
			Uses  string `yaml:"uses"`
			Steps []struct {
				Name string `yaml:"name"`
				If   string `yaml:"if"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(workflowBytes, &workflow); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(workflow.On.Push.Branches, []string{"master"}) {
		t.Fatalf("release-please push branches = %v, want [master]", workflow.On.Push.Branches)
	}
	if !reflect.DeepEqual(workflow.On.RepositoryDispatch.Types, []string{"release-please-rerun"}) {
		t.Fatalf("release-please repository dispatch types = %v, want [release-please-rerun]", workflow.On.RepositoryDispatch.Types)
	}

	releasePlease := workflow.Jobs["release-please"]
	if releasePlease.If != "" {
		t.Fatalf("release-please job has an additional gate %q", releasePlease.If)
	}
	var mergeStep *struct {
		Name string `yaml:"name"`
		If   string `yaml:"if"`
		Run  string `yaml:"run"`
	}
	for i := range releasePlease.Steps {
		if releasePlease.Steps[i].Name == "Auto-merge release PR" {
			mergeStep = &releasePlease.Steps[i]
			break
		}
	}
	if mergeStep == nil {
		t.Fatal("release-please must auto-merge its generated release PR")
	}
	if mergeStep.If != "${{ steps.rp.outputs.pr }}" {
		t.Fatalf("release PR merge gate = %q, want only the release-please PR output", mergeStep.If)
	}
	// How that payload reaches the shell is pinned in
	// release_please_payload_test.go (env pass-through, no interpolation into
	// `run`), together with the apostrophe harness for it.
	for _, command := range []string{`gh pr merge "$PR_NUMBER"`, "--merge", `-f event_type=release-please-rerun`} {
		if !strings.Contains(mergeStep.Run, command) {
			t.Fatalf("release PR merge step must contain %q", command)
		}
	}

	trigger := workflow.Jobs["trigger-release"]
	if trigger.Needs != "release-please" || trigger.If != "needs.release-please.outputs.release_created == 'true'" {
		t.Fatalf("publisher release gate = needs %q, if %q", trigger.Needs, trigger.If)
	}
	if trigger.Uses != "./.github/workflows/release-publish.yml" {
		t.Fatalf("publisher workflow = %q, want ./.github/workflows/release-publish.yml", trigger.Uses)
	}
}

// TestReleasePleaseDispatchesNothingToMoxy pins the removal of the moxy
// handoff. Actions is disabled on minekube/moxy (its CI is Argo; it takes Gate
// through its Renovate go.minekube.com/gate rule or a manual bump), so every
// dispatched bump-gate.yml run stayed queued forever: 87 of them by
// 2026-11-30 (minekube/gate#1404). No job may dispatch a workflow there again.
func TestReleasePleaseDispatchesNothingToMoxy(t *testing.T) {
	workflowBytes, err := os.ReadFile(".github/workflows/release-please.yml")
	if err != nil {
		t.Fatal(err)
	}

	var workflow struct {
		Jobs map[string]struct {
			Uses  string         `yaml:"uses"`
			With  map[string]any `yaml:"with"`
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(workflowBytes, &workflow); err != nil {
		t.Fatal(err)
	}

	for name, job := range workflow.Jobs {
		if strings.Contains(job.Uses, "dispatch-workflow.yml") {
			t.Errorf("job %q dispatches a workflow in another repository (%s)", name, job.Uses)
		}
		if target, ok := job.With["target-repository"]; ok {
			t.Errorf("job %q targets repository %v", name, target)
		}
		for _, step := range job.Steps {
			if strings.Contains(step.Run, "moxy") {
				t.Errorf("job %q runs a step that addresses moxy:\n%s", name, step.Run)
			}
		}
	}
}
