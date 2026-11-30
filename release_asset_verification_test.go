package main

import (
	"fmt"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The release publisher must re-read the release that actually landed. These
// tests pin that guard and its ordering.

const (
	verifyAssetsStepName  = "Verify published release assets"
	publishAssetsStepName = "Publish staged release artifacts"
)

type assetWorkflow struct {
	Jobs map[string]assetWorkflowJob `yaml:"jobs"`
}

type assetWorkflowJob struct {
	Needs    assetWorkflowNeeds  `yaml:"needs"`
	RunsOn   yaml.Node           `yaml:"runs-on"`
	Strategy yaml.Node           `yaml:"strategy"`
	Steps    []assetWorkflowStep `yaml:"steps"`
}

type assetWorkflowNeeds []string

func (n *assetWorkflowNeeds) UnmarshalYAML(node *yaml.Node) error {
	switch node.Kind {
	case yaml.ScalarNode:
		*n = []string{node.Value}
		return nil
	case yaml.SequenceNode:
		var needs []string
		if err := node.Decode(&needs); err != nil {
			return err
		}
		*n = needs
		return nil
	default:
		return fmt.Errorf("needs must be a string or list, got YAML kind %d", node.Kind)
	}
}

func TestAssetWorkflowAcceptsScalarAndListNeeds(t *testing.T) {
	for _, raw := range []string{
		"jobs:\n  release:\n    needs: build\n",
		"jobs:\n  release:\n    needs:\n      - build\n",
	} {
		var workflow assetWorkflow
		if err := yaml.Unmarshal([]byte(raw), &workflow); err != nil {
			t.Fatalf("unmarshal %q: %v", raw, err)
		}
		if got := workflow.Jobs["release"].Needs; len(got) != 1 || got[0] != "build" {
			t.Fatalf("needs = %v; want [build]", got)
		}
	}
}

type assetWorkflowStep struct {
	Name string `yaml:"name"`
	Uses string `yaml:"uses"`
	If   string `yaml:"if"`
	Run  string `yaml:"run"`
}

func readReleasePublishWorkflow(t *testing.T) assetWorkflow {
	t.Helper()

	workflowBytes, err := os.ReadFile(".github/workflows/release-publish.yml")
	if err != nil {
		t.Fatal(err)
	}

	var workflow assetWorkflow
	if err := yaml.Unmarshal(workflowBytes, &workflow); err != nil {
		t.Fatal(err)
	}
	return workflow
}

func readReleaseJob(t *testing.T) assetWorkflowJob {
	t.Helper()

	release, ok := readReleasePublishWorkflow(t).Jobs["publish-release"]
	if !ok {
		t.Fatal("publish-release job is missing")
	}
	if len(release.Steps) == 0 {
		t.Fatal("publish-release job has no steps")
	}

	return release
}

func readReleaseJobSteps(t *testing.T) []assetWorkflowStep {
	t.Helper()

	return readReleaseJob(t).Steps
}

func stepIndex(steps []assetWorkflowStep, name string) int {
	for i, step := range steps {
		if step.Name == name {
			return i
		}
	}
	return -1
}

// transitiveNeeds returns every job that must finish before job can start,
// following needs chains to the roots. A dependency counts no matter how deep:
// release-build needing image-build, which needs the platform tests, blocked
// the binaries of v0.83.1 to v0.83.3 although publish-release itself only
// named release-build (minekube/gate#1404).
func transitiveNeeds(t *testing.T, workflow assetWorkflow, job string) map[string]bool {
	t.Helper()

	seen := map[string]bool{}
	var walk func(string)
	walk = func(name string) {
		current, ok := workflow.Jobs[name]
		if !ok {
			t.Fatalf("job %q is needed but not defined", name)
		}
		for _, need := range current.Needs {
			if !seen[need] {
				seen[need] = true
				walk(need)
			}
		}
	}
	walk(job)
	return seen
}

func sortedJobNames(jobs map[string]bool) []string {
	names := make([]string, 0, len(jobs))
	for name := range jobs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// TestReleaseRunsIndependentlyOfCIJobs pins the release job's scheduling
// boundary. A tag's downloadable release must still be attempted when an
// unrelated lint, platform-test, Docker smoke or image-build job flakes, or
// when GitHub cannot acquire a runner for one of them. Only the transitive
// needs prove that: a direct-needs check passed while release-build waited on
// image-build and, through it, on every platform test.
func TestReleaseRunsIndependentlyOfCIJobs(t *testing.T) {
	workflow := readReleasePublishWorkflow(t)

	want := []string{"release-build", "verify-release-tag"}
	if got := sortedJobNames(transitiveNeeds(t, workflow, "publish-release")); !reflect.DeepEqual(got, want) {
		t.Fatalf("publish-release transitively waits on %q; it must only await its verified release chain %q",
			got, want)
	}
}

// TestReleasePublishersNeverWaitOnMacOSRunner pins the runner-capacity half of
// minekube/gate#1404. Every darwin binary is cross-compiled on ubuntu, so no
// published binary or image depends on a macOS runner, and GitHub's hosted
// macOS capacity must not decide whether a release ships.
func TestReleasePublishersNeverWaitOnMacOSRunner(t *testing.T) {
	workflow := readReleasePublishWorkflow(t)

	for _, publisher := range []string{"publish-release", "publish-images"} {
		jobs := transitiveNeeds(t, workflow, publisher)
		jobs[publisher] = true
		for _, name := range sortedJobNames(jobs) {
			job := workflow.Jobs[name]
			for field, node := range map[string]*yaml.Node{"runs-on": &job.RunsOn, "strategy": &job.Strategy} {
				raw, err := yaml.Marshal(node)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(strings.ToLower(string(raw)), "macos") {
					t.Errorf("%s waits on job %q, whose %s selects a macOS runner:\n%s",
						publisher, name, field, raw)
				}
			}
		}
	}
}

// TestReleaseVerifiesPublishedAssets is the core regression guard: the
// publish-release job must fail when the published release carries no
// downloadable artifact.
func TestReleaseVerifiesPublishedAssets(t *testing.T) {
	steps := readReleaseJobSteps(t)

	verifyAt := stepIndex(steps, verifyAssetsStepName)
	if verifyAt < 0 {
		t.Fatalf("publish-release job is missing the %q step; a release that publishes "+
			"no asset would ship green again", verifyAssetsStepName)
	}

	script := steps[verifyAt].Run
	if script == "" {
		t.Fatalf("%q must be a run step that asserts on the published release", verifyAssetsStepName)
	}
	if steps[verifyAt].If != "" {
		t.Errorf("%q is conditional (if: %q); the guard must always run",
			verifyAssetsStepName, steps[verifyAt].If)
	}
}

// TestReleaseVerificationReadsPublishedRelease is the point of the guard.
// Asserting against GoReleaser's own output would rebuild the exact "trust
// the run, not the artifact" defect one layer up, so the check has to go back
// to the GitHub API and read what actually landed.
func TestReleaseVerificationReadsPublishedRelease(t *testing.T) {
	steps := readReleaseJobSteps(t)

	verifyAt := stepIndex(steps, verifyAssetsStepName)
	if verifyAt < 0 {
		t.Fatalf("publish-release job is missing the %q step", verifyAssetsStepName)
	}
	script := steps[verifyAt].Run

	for _, want := range []string{
		"/releases/tags/",    // re-reads the published release by tag
		"checksums.txt",      // the manifest every download path verifies against
		`"uploaded"`,         // only fully-uploaded assets count
		"releases/download/", // proves a build is actually served, not just listed
	} {
		if !strings.Contains(script, want) {
			t.Errorf("%q script does not reference %q; it must assert on the "+
				"published release, not on local build output", verifyAssetsStepName, want)
		}
	}

	// The guard must not be satisfied by inspecting the local dist/ directory:
	// those files exist even when the upload never happened.
	localOnly := !strings.Contains(script, "gh api")
	if localOnly {
		t.Error("verification must call the GitHub API to read the published release")
	}
}

// TestReleaseVerificationRequiresRealBuildArtifact pins the second failure
// condition. A non-empty asset list is not proof of a usable release: a
// release carrying only checksums.txt, signature bundles, SBOMs or a stray
// header has a positive asset count and still offers nothing anyone can run,
// so the guard must classify by name/type rather than count.
func TestReleaseVerificationRequiresRealBuildArtifact(t *testing.T) {
	steps := readReleaseJobSteps(t)

	verifyAt := stepIndex(steps, verifyAssetsStepName)
	if verifyAt < 0 {
		t.Fatalf("publish-release job is missing the %q step", verifyAssetsStepName)
	}
	script := steps[verifyAt].Run

	// The metadata types that must NOT satisfy the guard on their own.
	for _, excluded := range []string{
		`^checksums\\.txt$`,        // the manifest itself
		`^SHA(256|512)SUMS$`,       // checksum manifests
		`^LICENSE`,                 // license metadata
		`^README`,                  // readme metadata
		`\\.sig$`,                  // detached signatures
		`\\.sigstore\\.json$`,      // signature bundles
		`\\.attest\\.spdx\\.json$`, // SBOM attestations
		`\\.spdx\\.json$`,          // SBOM metadata
		`\\.asc$`,                  // armored signatures
		`\\.pem$`,                  // certificate metadata
		`\\.sha256$`,               // checksum sidecars
		`\\.h$`,                    // C headers
		`\\.hpp$`,                  // C++ headers
		`\\.md$`,                   // markdown metadata
		`\\.txt$`,                  // text metadata
	} {
		if !strings.Contains(script, excluded) {
			t.Errorf("build-artifact classifier does not exclude %s; a release of pure "+
				"metadata would pass the guard", excluded)
		}
	}

	// And it must actually gate on the classified count, not just compute it.
	if !regexp.MustCompile(`BUILD_COUNT"\s*-eq\s*0`).MatchString(script) {
		t.Error("guard does not fail on the classified zero build-artifact count")
	}
}

// TestReleaseVerificationRunsAfterUpload pins the ordering. The guard is
// meaningless before the upload; it must be final so no later workflow step
// can bypass it.
func TestReleaseVerificationRunsAfterUpload(t *testing.T) {
	steps := readReleaseJobSteps(t)

	verifyAt := stepIndex(steps, verifyAssetsStepName)
	publishAt := stepIndex(steps, publishAssetsStepName)
	if verifyAt < 0 || publishAt < 0 {
		t.Fatalf("expected both %q (%d) and %q (%d) in the publish-release job",
			publishAssetsStepName, publishAt, verifyAssetsStepName, verifyAt)
	}
	if verifyAt < publishAt {
		t.Errorf("%q runs before %q; it would always see an empty release",
			verifyAssetsStepName, publishAssetsStepName)
	}
}
