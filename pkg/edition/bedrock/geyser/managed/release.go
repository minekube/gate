package managed

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	// askTimeout is short, as Gate waits for the answer at each start and can also
	// do without it.
	askTimeout      = 10 * time.Second
	downloadTimeout = 10 * time.Minute
)

// release says what a published version of a program supports. Each release has
// it as the file versions.json.
type release struct {
	Version         string `json:"version"`
	BedrockProtocol int    `json:"bedrockProtocol"` // of the newest Bedrock that can join
	BedrockVersion  string `json:"bedrockVersion"`
}

// releaseVersion is what may become part of a path and of an address.
var releaseVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+[0-9A-Za-z.+-]*$`)

func readRelease(data []byte) (release, error) {
	var r release
	if err := json.Unmarshal(data, &r); err != nil {
		return release{}, err
	}
	if !releaseVersion.MatchString(r.Version) || r.BedrockProtocol <= 0 {
		return release{}, fmt.Errorf("unexpected content %.200q", data)
	}
	return r, nil
}

// program is one that Gate gets from the releases of its repository on GitHub,
// and keeps, so that it also starts without the internet.
type program struct {
	name      string
	releases  string // address of all releases
	checksums string // the file with the SHA-256 of each file of a release
	asset     string // the file for this system, empty if there is none
	dir       string // where to keep it
}

func geyseriteProgram(dir string) program {
	return program{
		name:      "geyserite",
		releases:  "https://github.com/minekube/geyserite/releases",
		checksums: "SHA256SUMS",
		asset:     geyseriteAsset(runtime.GOOS, runtime.GOARCH),
		dir:       filepath.Join(dir, "geyserite"),
	}
}

func geyserliteProgram(dir string) program {
	return program{
		name:      "geyserlite",
		releases:  "https://github.com/minekube/geyserlite/releases",
		checksums: "checksums.txt",
		asset:     geyserliteAsset(runtime.GOOS, runtime.GOARCH),
		dir:       filepath.Join(dir, "geyserlite"),
	}
}

func geyseriteAsset(system, architecture string) string {
	switch target := system + "-" + architecture; target {
	case "linux-amd64", "linux-arm64":
		// The one for Alpine needs nothing of the system, so it runs on every Linux,
		// also on an old one and in an image that only has Gate.
		return "geyserite-" + target + "-musl"
	case "darwin-arm64":
		return "geyserite-" + target
	case "windows-amd64":
		return "geyserite-" + target + ".exe"
	}
	return ""
}

func geyserliteAsset(system, architecture string) string {
	switch target := system + "-" + architecture; target {
	case "linux-amd64", "linux-arm64":
		return "geyserlite-" + target
	case "windows-amd64":
		return "geyserlite-" + target + ".exe"
	}
	return ""
}

// programDir is where Gate keeps programs that it downloads.
func programDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		// Such as for a service without a home
		return filepath.Abs(filepath.Join(".gate", "bedrock"))
	}
	return filepath.Join(cache, "gate", "bedrock"), nil
}

// latest asks for the newest release.
func (p program) latest(ctx context.Context) (release, error) {
	if p.asset == "" {
		return release{}, p.unsupported()
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	data, err := getSmall(ctx, p.releases+"/latest/download/versions.json")
	if err != nil {
		return release{}, fmt.Errorf("can't ask for the newest %s: %w", p.name, err)
	}
	newest, err := readRelease(data)
	if err != nil {
		return release{}, fmt.Errorf("can't ask for the newest %s: %w", p.name, err)
	}
	return newest, nil
}

func (p program) unsupported() error {
	return fmt.Errorf("there is no %s for %s/%s", p.name, runtime.GOOS, runtime.GOARCH)
}

// kept returns the release that was downloaded last, and its program.
func (p program) kept() (release, string, bool) {
	files, _ := filepath.Glob(filepath.Join(p.dir, "*", "versions.json"))
	var (
		newest release
		path   string
		time   time.Time
	)
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil || (path != "" && !info.ModTime().After(time)) {
			continue
		}
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		found, err := readRelease(data)
		if err != nil {
			continue
		}
		program := p.path(found.Version)
		if _, err := os.Stat(program); err != nil {
			continue
		}
		newest, path, time = found, program, info.ModTime()
	}
	return newest, path, path != ""
}

func (p program) path(version string) string { return filepath.Join(p.dir, version, p.asset) }

// get returns the program of a version. It downloads it if it isn't there yet.
func (p program) get(ctx context.Context, version string) (string, error) {
	version = strings.TrimPrefix(version, "v")
	if p.asset == "" {
		return "", p.unsupported()
	}
	if !releaseVersion.MatchString(version) {
		return "", fmt.Errorf("%q is not a version of %s", version, p.name)
	}
	path := p.path(version)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	if err := p.download(ctx, version, path); err != nil {
		return "", fmt.Errorf("can't download %s %s: %w", p.name, version, err)
	}
	return path, nil
}

func (p program) download(ctx context.Context, version, path string) error {
	files := p.releases + "/download/v" + version + "/"
	checksums, err := getSmall(ctx, files+p.checksums)
	if err != nil {
		return err
	}
	want, err := checksumOf(checksums, p.asset)
	if err != nil {
		return err
	}
	// Versions that have none can still be started, but not found without the internet.
	about, err := getSmall(ctx, files+"versions.json")
	if err != nil && !errors.Is(err, errNoSuchFile) {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	body, err := get(ctx, files+p.asset)
	if err != nil {
		return err
	}
	defer body.Close()
	file, err := os.CreateTemp(dir, p.asset+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // It has its final name if all went well
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(file, sum), body); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != want {
		return fmt.Errorf("%s has the checksum %s instead of %s", p.asset, got, want)
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Chmod(file.Name(), 0o755); err != nil {
		return err
	}
	// The program comes last: with it, nothing is downloaded again.
	if about != nil {
		if err := replaceFile(filepath.Join(dir, "versions.json"), about, 0o644); err != nil {
			return err
		}
	}
	return os.Rename(file.Name(), path)
}

// replaceFile writes a file that nobody ever sees half written, also if several do
// it at once. One that is there may belong to somebody else, only its directory has
// to be writable.
func replaceFile(name string, content []byte, mode os.FileMode) error {
	file, err := os.CreateTemp(filepath.Dir(name), filepath.Base(name)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // It has its final name if all went well
	_, err = file.Write(content)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Chmod(file.Name(), mode); err != nil {
		return err
	}
	return os.Rename(file.Name(), name)
}

// checksumOf finds a file in the output of sha256sum.
func checksumOf(checksums []byte, file string) (string, error) {
	lines := bufio.NewScanner(strings.NewReader(string(checksums)))
	for lines.Scan() {
		sum, name, _ := strings.Cut(lines.Text(), " ")
		if strings.TrimLeft(name, " *") == file && len(sum) == hex.EncodedLen(sha256.Size) {
			return strings.ToLower(sum), nil
		}
	}
	return "", fmt.Errorf("the release has no checksum of %s", file)
}

var errNoSuchFile = errors.New("not found")

func get(ctx context.Context, url string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusOK {
		return response.Body, nil
	}
	_ = response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%s: %w", url, errNoSuchFile)
	}
	return nil, fmt.Errorf("%s: %s", url, response.Status)
}

func getSmall(ctx context.Context, url string) ([]byte, error) {
	body, err := get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(io.LimitReader(body, 1<<20))
}
