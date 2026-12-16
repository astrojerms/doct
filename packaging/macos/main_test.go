package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/macho"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRejectBundleEvidence(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"untrusted digest", "digest mismatch"},
		{"corrupt download", "SHA256SUMS"},
		{"missing checksum", "SHA256SUMS"},
		{"formula with changed URL", "doct.rb"},
		{"rehashed formula with changed pin", "SHA256SUMS"},
		{"missing asset", "expected 4 files"},
		{"extra asset", "expected 4 files"},
		{"symlink", "unexpected entry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			arm := filepath.Join(dir, archiveName("arm64"))
			intel := filepath.Join(dir, archiveName("amd64"))
			write(t, arm, []byte("Apple silicon archive"))
			write(t, intel, []byte("Intel archive"))
			formula, manifest, err := metadata(dir)
			if err != nil {
				t.Fatal(err)
			}
			switch tc.name {
			case "corrupt download":
				write(t, arm, []byte("truncated"))
			case "missing checksum":
				_, manifest, _ = strings.Cut(manifest, "\n")
			case "formula with changed URL":
				formula = strings.Replace(formula, "github.com/astrojerms/doct/releases", "mirror.com/astrojerms/doct/releases", 1)
			case "rehashed formula with changed pin":
				old := fmt.Sprintf("%x", sha256.Sum256([]byte(formula)))
				formula = strings.Replace(formula, manifest[:64], strings.Repeat("a", 64), 1)
				manifest = strings.Replace(manifest, old, fmt.Sprintf("%x", sha256.Sum256([]byte(formula))), 1)
			case "extra asset":
				write(t, filepath.Join(dir, ".gitconfig"), nil)
			case "missing asset", "symlink":
				if err := os.Remove(intel); err != nil {
					t.Fatal(err)
				}
				if tc.name == "symlink" {
					if err := os.Symlink(arm, intel); err != nil {
						t.Fatal(err)
					}
				}
			}
			write(t, filepath.Join(dir, "doct.rb"), []byte(formula))
			write(t, filepath.Join(dir, "SHA256SUMS"), []byte(manifest))
			digest := fmt.Sprintf("%x", sha256.Sum256([]byte(manifest)))
			if tc.name == "untrusted digest" {
				digest = strings.Repeat("0", 64)
			}
			if err := verify(dir, strings.Repeat("1", 40), digest); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q failure, got %v", tc.want, err)
			}
		})
	}
}

func TestRejectUnexpectedArchiveContents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "candidate.tar.gz")
	for _, name := range []string{"other name", "not executable", "second file", "second stream", "bad CRC"} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			tw := tar.NewWriter(gz)
			h := &tar.Header{Name: "doct", Mode: 0o755, Size: 1, Format: tar.FormatUSTAR}
			switch name {
			case "other name":
				h.Name = "other"
			case "not executable":
				h.Mode = 0o644
			}
			if err := tw.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte{1}); err != nil {
				t.Fatal(err)
			}
			if name == "second file" {
				if err := tw.WriteHeader(&tar.Header{Name: "extra"}); err != nil {
					t.Fatal(err)
				}
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := gz.Close(); err != nil {
				t.Fatal(err)
			}
			data := buf.Bytes()
			switch name {
			case "second stream":
				data = append(data, data...)
			case "bad CRC":
				data[len(data)-8] ^= 1
			}
			write(t, path, data)
			if _, err := readArchive(path); err == nil {
				t.Fatal("accepted invalid archive")
			}
		})
	}
}

// Package CI supplies the actual release candidates, so no second build or
// checked-in binary fixture is needed. Never mutate the candidate on disk.
func TestBuiltBundle(t *testing.T) {
	dir := os.Getenv("DOCT_BUNDLE_DIR")
	if dir == "" {
		t.Skip("set DOCT_BUNDLE_DIR to the absolute path of a built bundle")
	}
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	revision := strings.TrimSpace(string(head))
	digest, err := fileDigest(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	if err := verify(dir, revision, digest); err != nil {
		t.Fatal(err)
	}
	binary, err := readArchive(filepath.Join(dir, archiveName("arm64")))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyBinary(binary, "amd64", revision); err == nil {
		t.Error("accepted a swapped architecture")
	}
	if err := verifyBinary(binary, "arm64", strings.Repeat("0", 40)); err == nil {
		t.Error("accepted the wrong source commit")
	}
	// The linker also emits the module data in __rodata. Change the section
	// debug/buildinfo reads, not the first matching string in the executable.
	file, err := macho.NewFile(bytes.NewReader(binary))
	if err != nil {
		t.Fatal(err)
	}
	section := file.Section("__go_buildinfo")
	if section == nil {
		t.Fatal("missing Go build information")
	}
	info := binary[section.Offset : uint64(section.Offset)+section.Size]
	for _, field := range []string{"path\t" + module + "/cmd/doct", "mod\t" + module + "\t" + tag, "vcs.modified=false"} {
		i := bytes.Index(info, []byte(field))
		if i < 0 {
			t.Fatalf("missing build field %q", field)
		}
		i += len(field) - 1
		info[i] ^= 1
		if err := verifyBinary(binary, "arm64", revision); err == nil {
			t.Errorf("accepted a changed %q", field)
		}
		info[i] ^= 1
	}
}
