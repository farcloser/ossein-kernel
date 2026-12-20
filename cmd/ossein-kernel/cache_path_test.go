//go:build darwin && arm64

package main

import (
	"path/filepath"
	"testing"

	"go.farcloser.world/integrity/digest"
)

func TestCachePath(t *testing.T) {
	t.Parallel()

	pinned, err := digest.Parse("sha256:039aef84f2b0994aeda3f4fcfc3d02ec9d7a9bbb9020ea264c43f446c860f606")
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		base string
		sha  digest.Digest
		want string
	}{
		{
			"keyed by digest",
			filepath.Join("scratch", "source.tar.xz"),
			pinned,
			filepath.Join("scratch", "source-039aef84f2b0.tar.xz"),
		},
		{
			"whole extension chain kept",
			filepath.Join("scratch", "seed-kernel.tar.zst"),
			pinned,
			filepath.Join("scratch", "seed-kernel-039aef84f2b0.tar.zst"),
		},
		{
			"no digest, no key",
			filepath.Join("scratch", "source.tar.xz"),
			digest.Digest{},
			filepath.Join("scratch", "source.tar.xz"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := cachePath(tc.base, tc.sha); got != tc.want {
				t.Fatalf("cachePath(%q, %q) = %q, want %q", tc.base, tc.sha, got, tc.want)
			}
		})
	}
}
