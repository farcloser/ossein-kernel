//go:build darwin && arm64

package main

import (
	"strings"
	"testing"

	"github.com/alecthomas/kong"
)

func TestSHA256PinFlag(t *testing.T) {
	t.Parallel()

	const hash = "039aef84f2b0994aeda3f4fcfc3d02ec9d7a9bbb9020ea264c43f446c860f606"

	cases := []struct {
		name    string
		value   string
		refused bool
	}{
		{"lowercase hexadecimal", hash, false},
		{"uppercase", strings.ToUpper(hash), true},
		{"cut short", hash[:cacheKeyLen], true},
		{"algorithm written out", "sha256:" + hash, true},
		{"empty", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var cli config

			parser, err := kong.New(&cli, kong.Vars{"build_dir": t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}

			_, err = parser.Parse([]string{
				"--kernel-config=fragment",
				"--kernel-patches=patches",
				"--localversion=test",
				"--init=init",
				"--kata-url=https://example.com/kata.tar.zst",
				"--kata-sha256=" + hash,
				"--image=debian",
				"--debian-suite=trixie",
				"--apt-snapshot=20260701T025158Z",
				"--source-url=https://example.com/linux.tar.xz",
				"--source-sha256=" + tc.value,
				"--llvm-url=https://example.com/llvm.tar.xz",
				"--llvm-sha256=" + hash,
			})

			switch {
			case tc.refused && err == nil:
				t.Fatalf("--source-sha256=%q was taken, as %s", tc.value, cli.SourceSHA)
			case !tc.refused && err != nil:
				t.Fatalf("--source-sha256=%q was refused: %v", tc.value, err)
			case !tc.refused && cli.SourceSHA.Hex() != hash:
				t.Fatalf("--source-sha256=%q reads as %s", tc.value, cli.SourceSHA)
			}
		})
	}
}
