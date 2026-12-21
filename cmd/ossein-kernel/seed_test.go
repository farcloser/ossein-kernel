//go:build darwin && arm64

package main

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mycophonic/primordium/compress"
)

// seedTarball writes a compressed tarball of entries in dir, as the kata release is one.
func seedTarball(t *testing.T, dir string, entries []tar.Header, content []byte) string {
	t.Helper()

	var archive bytes.Buffer

	writer := tar.NewWriter(&archive)

	for _, header := range entries {
		header.Mode = 0o644

		if header.Typeflag == tar.TypeReg {
			header.Size = int64(len(content))
		}

		if err := writer.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}

		if header.Typeflag == tar.TypeReg {
			if _, err := writer.Write(content); err != nil {
				t.Fatal(err)
			}
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	compressed, err := compress.Compress(&archive)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = compressed.Close() }()

	data, err := io.ReadAll(compressed)
	if err != nil {
		t.Fatal(err)
	}

	tarball := filepath.Join(dir, "kata.tar.zst")
	if err := os.WriteFile(tarball, data, 0o600); err != nil {
		t.Fatal(err)
	}

	return tarball
}

// holds lists what dir holds.
func holds(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

func TestExtractSeedKernel(t *testing.T) {
	t.Parallel()

	kernel := []byte("an uncompressed kernel")

	t.Run("the kernel alone lands in the cache", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		tarball := seedTarball(t, dir, []tar.Header{
			{
				Name:     "opt/kata/share/kata-containers/vmlinux.container",
				Typeflag: tar.TypeSymlink,
				Linkname: "vmlinux-6.18",
			},
			{Name: "opt/kata/share/kata-containers/vmlinuz-6.18", Typeflag: tar.TypeReg},
			{Name: "opt/kata/share/kata-containers/vmlinux-6.18", Typeflag: tar.TypeReg},
		}, kernel)

		// The cache directory is made by the extraction.
		cache := filepath.Join(dir, "seed", "vmlinux")
		if err := extractSeedKernel(tarball, cache); err != nil {
			t.Fatal(err)
		}

		if got, err := os.ReadFile(cache); err != nil || !bytes.Equal(got, kernel) {
			t.Fatalf("the cache holds %q, %v", got, err)
		}

		if got, want := holds(t, filepath.Dir(cache)), []string{"vmlinux"}; !slices.Equal(got, want) {
			t.Fatalf("the cache directory holds %q, want %q", got, want)
		}
	})

	t.Run("a tarball with no kernel leaves no cache", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		tarball := seedTarball(t, dir, []tar.Header{
			{Name: "opt/kata/share/kata-containers/vmlinuz-6.18", Typeflag: tar.TypeReg},
		}, kernel)

		cache := filepath.Join(dir, "seed", "vmlinux")
		if err := extractSeedKernel(tarball, cache); !errors.Is(err, errNoSeedVmlinux) {
			t.Fatalf("got %v, want errNoSeedVmlinux", err)
		}

		if _, err := os.Stat(cache); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("the cache exists: %v", err)
		}
	})

	t.Run("a kernel cut short leaves the cache as it was", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		tarball := seedTarball(t, dir, []tar.Header{
			{Name: "opt/kata/share/kata-containers/vmlinux-6.18", Typeflag: tar.TypeReg},
		}, bytes.Repeat(kernel, 1<<16))

		whole, err := os.ReadFile(tarball)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(tarball, whole[:len(whole)/2], 0o600); err != nil {
			t.Fatal(err)
		}

		cache := filepath.Join(dir, "vmlinux")
		if err := os.WriteFile(cache, kernel, 0o600); err != nil {
			t.Fatal(err)
		}

		if err := extractSeedKernel(tarball, cache); err == nil {
			t.Fatal("a tarball cut short was extracted")
		}

		if got, err := os.ReadFile(cache); err != nil || !bytes.Equal(got, kernel) {
			t.Fatalf("the cache holds %d bytes, %v", len(got), err)
		}

		// What was written stays under the name the next extraction writes over.
		want := []string{"kata.tar.zst", "vmlinux", "vmlinux.part"}
		if got := holds(t, dir); !slices.Equal(got, want) {
			t.Fatalf("the directory holds %q, want %q", got, want)
		}
	})
}
