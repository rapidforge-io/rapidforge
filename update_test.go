package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestVerifyChecksum(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "rapidforge_Linux_x86_64.tar.gz")
	if err := os.WriteFile(archive, []byte("payload"), 0644); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256([]byte("payload"))
	good := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("deadbeef  other.tar.gz\n" + good + "  rapidforge_Linux_x86_64.tar.gz\n"))
		case "/bad":
			w.Write([]byte("0000  rapidforge_Linux_x86_64.tar.gz\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	if err := verifyChecksum(archive, srv.URL+"/ok"); err != nil {
		t.Fatalf("expected checksum to match, got %v", err)
	}
	if err := verifyChecksum(archive, srv.URL+"/bad"); err == nil {
		t.Fatal("expected a mismatch error")
	}
	if err := verifyChecksum(archive, ""); err == nil {
		t.Fatal("expected an error when the release publishes no checksums")
	}
}

func TestSafeJoinRejectsPathsOutsideDest(t *testing.T) {
	dest := t.TempDir()

	if _, err := safeJoin(dest, "rapidforge"); err != nil {
		t.Fatalf("safeJoin for a plain name failed: %v", err)
	}

	for _, name := range []string{"../escape", "../../escape"} {
		if _, err := safeJoin(dest, name); err == nil {
			t.Fatalf("safeJoin(%q) allowed a path outside destDir", name)
		}
	}

	// An absolute name is joined under destDir rather than replacing it.
	absolute, err := safeJoin(dest, "/etc/passwd")
	if err != nil {
		t.Fatalf("safeJoin for an absolute name failed: %v", err)
	}
	if absolute != filepath.Join(dest, "etc", "passwd") {
		t.Fatalf("safeJoin(dest, %q) = %q, want it contained in destDir", "/etc/passwd", absolute)
	}
}
