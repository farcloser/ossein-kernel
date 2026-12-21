//go:build darwin && arm64

package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"go.farcloser.world/integrity/digest"
)

func TestVerifySHA(t *testing.T) {
	t.Parallel()

	content := []byte("a kernel source tarball")

	file := filepath.Join(t.TempDir(), "artifact")
	if err := os.WriteFile(file, content, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := verifySHA(file, digest.SHA256.Of(content)); err != nil {
		t.Fatalf("the file's own digest was refused: %v", err)
	}

	for name, other := range map[string]digest.Digest{
		"another content's digest": digest.SHA256.Of([]byte("another tarball")),
		"another algorithm's":      digest.SHA512.Of(content),
		"no digest":                {},
	} {
		if err := verifySHA(file, other); !errors.Is(err, errSHAMismatch) {
			t.Fatalf("%s: got %v, want errSHAMismatch", name, err)
		}
	}
}

func TestFetchFile(t *testing.T) {
	t.Parallel()

	content := []byte("a kernel source tarball")
	pinned := digest.SHA256.Of(content)

	// fetch asks a server of its own for content, and says how many requests that took.
	fetch := func(t *testing.T, dest string, want digest.Digest) (int64, error) {
		t.Helper()

		var requests atomic.Int64

		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			requests.Add(1)

			_, _ = w.Write(content)
		}))
		defer server.Close()

		err := fetchFile(t.Context(), server.Client(), server.URL, dest, want, "artifact")

		return requests.Load(), err
	}

	t.Run("downloaded and held to its pin", func(t *testing.T) {
		t.Parallel()

		dest := filepath.Join(t.TempDir(), "artifact")
		if _, err := fetch(t, dest, pinned); err != nil {
			t.Fatal(err)
		}

		if got, err := os.ReadFile(dest); err != nil || !bytes.Equal(got, content) {
			t.Fatalf("destination holds %q, %v", got, err)
		}

		if got, want := holds(t, filepath.Dir(dest)), []string{"artifact"}; !slices.Equal(got, want) {
			t.Fatalf("the directory holds %q, want %q", got, want)
		}
	})

	t.Run("refused at another pin", func(t *testing.T) {
		t.Parallel()

		for name, other := range map[string]digest.Digest{
			"another content's digest": digest.SHA256.Of([]byte("another tarball")),
			"no digest":                {},
		} {
			dest := filepath.Join(t.TempDir(), "artifact")
			if _, err := fetch(t, dest, other); !errors.Is(err, errSHAMismatch) {
				t.Fatalf("%s: got %v, want errSHAMismatch", name, err)
			}

			if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("%s: the destination exists: %v", name, err)
			}
		}
	})

	t.Run("cached copy taken at its pin without a request", func(t *testing.T) {
		t.Parallel()

		dest := filepath.Join(t.TempDir(), "artifact")
		if err := os.WriteFile(dest, content, 0o600); err != nil {
			t.Fatal(err)
		}

		if made, err := fetch(t, dest, pinned); err != nil || made != 0 {
			t.Fatalf("%d request(s), %v", made, err)
		}
	})

	t.Run("cached copy that fails its pin is downloaded again", func(t *testing.T) {
		t.Parallel()

		dest := filepath.Join(t.TempDir(), "artifact")
		if err := os.WriteFile(dest, []byte("truncated"), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := fetch(t, dest, pinned); err != nil {
			t.Fatal(err)
		}

		if got, err := os.ReadFile(dest); err != nil || !bytes.Equal(got, content) {
			t.Fatalf("destination holds %q, %v", got, err)
		}
	})
}
