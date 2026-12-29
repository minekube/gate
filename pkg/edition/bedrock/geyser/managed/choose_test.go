package managed

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	bconfig "go.minekube.com/gate/pkg/edition/bedrock/config"
)

// published is a stand-in for the releases of a program on GitHub.
type published struct {
	program
	files     map[string]string
	downloads atomic.Int32
}

func publish(t *testing.T, name, dir string) *published {
	t.Helper()
	p := &published{files: map[string]string{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, ok := p.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/"+name) {
			p.downloads.Add(1)
		}
		_, _ = w.Write([]byte(content))
	}))
	t.Cleanup(server.Close)
	p.program = program{
		name: name, releases: server.URL, checksums: "SUMS", asset: name, dir: filepath.Join(dir, name),
	}
	return p
}

func (p *published) release(version string, protocol int) {
	about := fmt.Sprintf(`{"version":%q,"bedrockProtocol":%d,"bedrockVersion":"26.%d"}`, version, protocol, protocol)
	content := p.name + " " + version
	files := "/download/v" + version + "/"
	p.files["/latest/download/versions.json"] = about
	p.files[files+"versions.json"] = about
	p.files[files+p.asset] = content
	p.files[files+"SUMS"] = fmt.Sprintf("%x  other\n%x  %s\n", sha256.Sum256(nil), sha256.Sum256([]byte(content)), p.asset)
}

func (p *published) offline() { clear(p.files) }

func expectChoice(t *testing.T, want string, programs ...*published) {
	t.Helper()
	var all []program
	for _, p := range programs {
		all = append(all, p.program)
	}
	name, path, err := choose(context.Background(), slog.Default(), all)
	if err != nil {
		t.Fatalf("choose() error = %v, want %s", err, want)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != want || !strings.HasPrefix(want, name) {
		t.Fatalf("choose() = %s with %q, want %q", name, content, want)
	}
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Fatalf("%s can't be started: %s", path, info.Mode())
	}
}

func TestChoosesGeyseriteUnlessGeyserliteSupportsANewerBedrock(t *testing.T) {
	dir := t.TempDir()
	geyserite, geyserlite := publish(t, "geyserite", dir), publish(t, "geyserlite", dir)
	geyserite.release("0.2.0", 70)
	expectChoice(t, "geyserite 0.2.0", geyserite, geyserlite) // whose releases don't say what they support
	geyserlite.release("0.8.0", 70)
	expectChoice(t, "geyserite 0.2.0", geyserite, geyserlite)
	geyserlite.release("0.8.1", 80)
	expectChoice(t, "geyserlite 0.8.1", geyserite, geyserlite)
	geyserite.release("0.3.0", 80)
	expectChoice(t, "geyserite 0.3.0", geyserite, geyserlite)
	expectChoice(t, "geyserite 0.3.0", geyserite, geyserlite)
	if got := geyserite.downloads.Load(); got != 2 {
		t.Fatalf("geyserite was downloaded %d times, want once per version", got)
	}
}

func TestChoosesWithoutTheInternet(t *testing.T) {
	dir := t.TempDir()
	geyserite, geyserlite := publish(t, "geyserite", dir), publish(t, "geyserlite", dir)
	if _, _, err := choose(context.Background(), slog.Default(), []program{geyserite.program, geyserlite.program}); err == nil {
		t.Fatal("choose() error = nil, although there is nothing to start")
	}
	geyserite.release("0.9.0", 70)
	expectChoice(t, "geyserite 0.9.0", geyserite, geyserlite)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(geyserite.dir, "0.9.0", "versions.json"), old, old); err != nil {
		t.Fatal(err)
	}
	geyserite.release("0.10.0", 70)
	expectChoice(t, "geyserite 0.10.0", geyserite, geyserlite)
	geyserite.offline()
	expectChoice(t, "geyserite 0.10.0", geyserite, geyserlite)

	// The choice stays the same, too.
	geyserlite.release("0.8.0", 80)
	expectChoice(t, "geyserlite 0.8.0", geyserite, geyserlite)
	geyserlite.offline()
	expectChoice(t, "geyserlite 0.8.0", geyserite, geyserlite)
}

func TestNeverStartsWhatHasAnotherChecksum(t *testing.T) {
	dir := t.TempDir()
	geyserite, geyserlite := publish(t, "geyserite", dir), publish(t, "geyserlite", dir)
	geyserite.release("0.2.0", 70)
	expectChoice(t, "geyserite 0.2.0", geyserite, geyserlite)
	geyserite.release("0.3.0", 80)
	geyserite.files["/download/v0.3.0/geyserite"] = "something else"
	expectChoice(t, "geyserite 0.2.0", geyserite, geyserlite)
	if files, _ := os.ReadDir(filepath.Join(geyserite.dir, "0.3.0")); len(files) != 0 {
		t.Fatalf("a failed download left %v", files)
	}

	// Without an older one, the other engine is better than none.
	if err := os.RemoveAll(geyserite.dir); err != nil {
		t.Fatal(err)
	}
	geyserlite.release("0.8.0", 70)
	expectChoice(t, "geyserlite 0.8.0", geyserite, geyserlite)
}

func TestWhatWasDownloadedBeforeCountsWithWhatItSupports(t *testing.T) {
	dir := t.TempDir()
	geyserite, geyserlite := publish(t, "geyserite", dir), publish(t, "geyserlite", dir)
	geyserlite.release("0.8.0", 60)
	expectChoice(t, "geyserlite 0.8.0", geyserlite)

	// The newest one can't be downloaded, and the one before is behind Geyserite.
	geyserlite.release("0.9.0", 80)
	delete(geyserlite.files, "/download/v0.9.0/geyserlite")
	geyserite.release("0.2.0", 70)
	expectChoice(t, "geyserite 0.2.0", geyserite, geyserlite)
}

func TestProgramIsOnlyKeptWithWhatItSupports(t *testing.T) {
	geyserite := publish(t, "geyserite", t.TempDir())
	geyserite.release("0.2.0", 70)
	inTheWay := filepath.Join(geyserite.dir, "0.2.0", "versions.json", "folder")
	if err := os.MkdirAll(inTheWay, 0o755); err != nil {
		t.Fatal(err)
	}
	if path, err := geyserite.get(context.Background(), "0.2.0"); err == nil {
		t.Fatalf("get() = %s, although versions.json can't be written", path)
	}
	if err := os.RemoveAll(filepath.Dir(inTheWay)); err != nil {
		t.Fatal(err)
	}
	expectChoice(t, "geyserite 0.2.0", geyserite)
	geyserite.offline()
	expectChoice(t, "geyserite 0.2.0", geyserite)
}

func TestReleasesCantLeaveTheirFolder(t *testing.T) {
	for _, version := range []string{"", "../../etc", "1.0.0/../..", `1.0.0\..`, "latest"} {
		if _, err := readRelease(fmt.Appendf(nil, `{"version":%q,"bedrockProtocol":1}`, version)); err == nil {
			t.Errorf("version %q was accepted", version)
		}
		if _, err := publish(t, "geyserite", t.TempDir()).get(context.Background(), version); err == nil {
			t.Errorf("version %q was downloaded", version)
		}
	}
	if r, err := readRelease([]byte(`{"version":"1.2.3-rc.1","bedrockProtocol":1,"later":true}`)); err != nil || r.Version != "1.2.3-rc.1" {
		t.Errorf("readRelease() = %v, %v", r, err)
	}
}

func TestChoiceOfTheOperatorNeedsNoInternet(t *testing.T) {
	for _, own := range []bconfig.Geyserite{{BinaryPath: "/opt/geyserite"}, {Version: "0.2.0"}} {
		own.DataDir, own.MemoryLimit = "data", "256m"
		cfg := &bconfig.Config{Managed: &bconfig.ManagedGeyser{Enabled: true, Geyserite: &own}}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		chosen, err := Choose(ctx, cfg, true)
		if err != nil {
			t.Fatalf("Choose() error = %v", err)
		}
		managed := chosen.GetManaged()
		if managed.Engine != bconfig.ManagedEngineGeyserite || managed.Geyserite.BinaryPath != own.BinaryPath ||
			managed.Geyserite.Version != own.Version || managed.Geyserite.MemoryLimit != "256m" {
			t.Fatalf("Choose() = %q with %+v", managed.Engine, managed.Geyserite)
		}
	}
}

// The names of the files are a promise between the repositories.
func TestFilesOfTheReleases(t *testing.T) {
	for target, want := range map[[2]string][2]string{
		{"linux", "amd64"}:   {"geyserite-linux-amd64-musl", "geyserlite-linux-amd64"},
		{"linux", "arm64"}:   {"geyserite-linux-arm64-musl", "geyserlite-linux-arm64"},
		{"darwin", "arm64"}:  {"geyserite-darwin-arm64", ""},
		{"windows", "amd64"}: {"geyserite-windows-amd64.exe", "geyserlite-windows-amd64.exe"},
		{"freebsd", "amd64"}: {"", ""},
	} {
		if got := [2]string{geyseriteAsset(target[0], target[1]), geyserliteAsset(target[0], target[1])}; got != want {
			t.Errorf("%v has %q, want %q", target, got, want)
		}
	}
}
