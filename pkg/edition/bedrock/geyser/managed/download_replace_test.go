package managed

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Regression for gate#1390: replacing an existing Geyser JAR must work when the
// update server sends a newer build. On Windows the rename failed because the
// temp file was still open, so this test fails there without the fix.
func TestDownloadIfNewerReplacesExistingJar(t *testing.T) {
	const etag = `"build-2"`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		_, _ = w.Write([]byte("new jar"))
	}))
	defer srv.Close()

	jar := filepath.Join(t.TempDir(), "geyser-standalone.jar")
	if err := os.WriteFile(jar, []byte("old jar"), 0o644); err != nil {
		t.Fatal(err)
	}

	updated, err := downloadIfNewer(context.Background(), srv.URL, jar)
	if err != nil {
		t.Fatalf("downloadIfNewer: %v", err)
	}
	if !updated {
		t.Fatal("expected the existing jar to be replaced")
	}
	if got, _ := os.ReadFile(jar); string(got) != "new jar" {
		t.Fatalf("jar content = %q, want %q", got, "new jar")
	}
	if _, err := os.Stat(jar + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file left behind: %v", err)
	}

	updated, err = downloadIfNewer(context.Background(), srv.URL, jar)
	if err != nil {
		t.Fatalf("second downloadIfNewer: %v", err)
	}
	if updated {
		t.Fatal("expected 304 Not Modified to keep the jar")
	}
}

// A truncated download must keep the existing JAR and leave no temp file.
func TestDownloadIfNewerKeepsJarOnTruncatedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("partial"))
	}))
	defer srv.Close()

	jar := filepath.Join(t.TempDir(), "geyser-standalone.jar")
	if err := os.WriteFile(jar, []byte("old jar"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := downloadIfNewer(context.Background(), srv.URL, jar); err == nil {
		t.Fatal("expected an error for a truncated body")
	}
	if got, _ := os.ReadFile(jar); string(got) != "old jar" {
		t.Fatalf("jar content = %q, want the old jar", got)
	}
	if _, err := os.Stat(jar + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file left behind: %v", err)
	}
}
