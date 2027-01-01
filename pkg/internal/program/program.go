// Package program downloads and runs the native programs that Gate manages, such as
// Geyserite and Vivianite. Each is published in the releases of its repository on
// GitHub, with the checksums of its files and a versions.json.
package program

import (
	"bufio"
	"cmp"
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

// Release says what a published version of a program supports. Each release has
// it as the file versions.json.
type Release struct {
	Version   string
	Protocol  int    // of the newest Minecraft that it supports, Java or Bedrock
	Minecraft string // the name of that
}

// releaseVersion is what may become part of a path and of an address.
var releaseVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+[0-9A-Za-z.+-]*$`)

func readRelease(data []byte) (Release, error) {
	var file struct {
		Version         string `json:"version"`
		Protocol        int    `json:"protocol"`
		Minecraft       string `json:"minecraft"`
		BedrockProtocol int    `json:"bedrockProtocol"`
		BedrockVersion  string `json:"bedrockVersion"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return Release{}, err
	}
	r := Release{
		Version:   file.Version,
		Protocol:  cmp.Or(file.Protocol, file.BedrockProtocol),
		Minecraft: cmp.Or(file.Minecraft, file.BedrockVersion),
	}
	if !releaseVersion.MatchString(r.Version) || r.Protocol <= 0 {
		return Release{}, fmt.Errorf("unexpected content %.200q", data)
	}
	return r, nil
}

// Program is one that Gate gets from the releases of its repository on GitHub,
// and keeps, so that it also starts without the internet.
type Program struct {
	Name      string
	Releases  string // address of all releases
	Checksums string // the file with the SHA-256 of each file of a release
	Asset     string // the file for this system, empty if there is none
	Dir       string // where to keep it
}

// NativeAsset is the file of a program for a system, as the releases of Geyserite
// and Vivianite name them. It is empty if there is none.
func NativeAsset(name, system, architecture string) string {
	switch target := system + "-" + architecture; target {
	case "linux-amd64", "linux-arm64":
		// The one for Alpine needs nothing of the system, so it runs on every Linux,
		// also on an old one and in an image that only has Gate.
		return name + "-" + target + "-musl"
	case "darwin-arm64":
		return name + "-" + target
	case "windows-amd64":
		return name + "-" + target + ".exe"
	}
	return ""
}

// Dir is where Gate keeps programs that it downloads, in a folder for each purpose.
func Dir(purpose string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		// Such as for a service without a home
		return filepath.Abs(filepath.Join(".gate", purpose))
	}
	return filepath.Join(cache, "gate", purpose), nil
}

// latest asks for the newest release.
func (p Program) latest(ctx context.Context) (Release, error) {
	if p.Asset == "" {
		return Release{}, p.unsupported()
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	data, err := getSmall(ctx, p.Releases+"/latest/download/versions.json")
	if err != nil {
		return Release{}, fmt.Errorf("can't ask for the newest %s: %w", p.Name, err)
	}
	newest, err := readRelease(data)
	if err != nil {
		return Release{}, fmt.Errorf("can't ask for the newest %s: %w", p.Name, err)
	}
	return newest, nil
}

func (p Program) unsupported() error {
	return fmt.Errorf("there is no %s for %s/%s", p.Name, runtime.GOOS, runtime.GOARCH)
}

// Kept returns the release that was downloaded last, and its program.
func (p Program) Kept() (Release, string, bool) {
	files, _ := filepath.Glob(filepath.Join(p.Dir, "*", "versions.json"))
	var (
		newest Release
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

func (p Program) path(version string) string { return filepath.Join(p.Dir, version, p.Asset) }

// Has tells whether a version is on this machine, so that Get needs no internet.
func (p Program) Has(version string) bool {
	version = strings.TrimPrefix(version, "v")
	if !releaseVersion.MatchString(version) {
		return false
	}
	_, err := os.Stat(p.path(version))
	return err == nil
}

// Get returns the program of a version. It downloads it if it isn't there yet.
func (p Program) Get(ctx context.Context, version string) (string, error) {
	version = strings.TrimPrefix(version, "v")
	if p.Asset == "" {
		return "", p.unsupported()
	}
	if !releaseVersion.MatchString(version) {
		return "", fmt.Errorf("%q is not a version of %s", version, p.Name)
	}
	path := p.path(version)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	if err := p.download(ctx, version, path); err != nil {
		return "", fmt.Errorf("can't download %s %s: %w", p.Name, version, err)
	}
	return path, nil
}

func (p Program) download(ctx context.Context, version, path string) error {
	files := p.Releases + "/download/v" + version + "/"
	checksums, err := getSmall(ctx, files+p.Checksums)
	if err != nil {
		return err
	}
	want, err := checksumOf(checksums, p.Asset)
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
	body, err := get(ctx, files+p.Asset)
	if err != nil {
		return err
	}
	defer body.Close()
	file, err := os.CreateTemp(dir, p.Asset+".*.tmp")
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
		return fmt.Errorf("%s has the checksum %s instead of %s", p.Asset, got, want)
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Chmod(file.Name(), 0o755); err != nil {
		return err
	}
	// The program comes last: with it, nothing is downloaded again.
	if about != nil {
		if err := ReplaceFile(filepath.Join(dir, "versions.json"), about, 0o644); err != nil {
			return err
		}
	}
	return os.Rename(file.Name(), path)
}

// ReplaceFile writes a file that nobody ever sees half written, also if several do
// it at once. One that is there may belong to somebody else, only its directory has
// to be writable.
func ReplaceFile(name string, content []byte, mode os.FileMode) error {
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
