package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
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

func TestReleaseMetadata(t *testing.T) {
	dir := t.TempDir()
	var want strings.Builder
	var pins []string
	for _, platform := range []string{"darwin-arm64", "darwin-amd64", "linux-arm64", "linux-amd64"} {
		name := "doct-" + tag + "-" + platform + ".tar.gz"
		data := []byte(platform)
		write(t, filepath.Join(dir, name), data)
		hash := sha256.Sum256(data)
		fmt.Fprintf(&want, "%x  %s\n", hash, name)
		if strings.HasPrefix(platform, "darwin-") {
			pins = append(pins, fmt.Sprintf("url \"https://github.com/astrojerms/doct/releases/download/%s/%s\"\n    sha256 \"%x\"", tag, name, hash))
		}
	}
	formula, manifest, err := metadata(dir)
	if err != nil {
		t.Fatal(err)
	}
	wantPins := "if Hardware::CPU.arm?\n    " + pins[0] + "\n  else\n    " + pins[1] + "\n  end"
	if !strings.Contains(formula, wantPins) || strings.Contains(formula, "linux") || strings.Count(formula, "sha256 ") != 2 {
		t.Fatalf("expected only the two native Mac pins, got:\n%s", formula)
	}
	fmt.Fprintf(&want, "%x  doct.rb\n", sha256.Sum256([]byte(formula)))
	if manifest != want.String() {
		t.Fatalf("manifest:\n%swant:\n%s", manifest, &want)
	}
}

func TestRejectBundleEvidence(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"untrusted digest", "digest mismatch"},
		{"corrupt download", "SHA256SUMS"},
		{"missing checksum", "SHA256SUMS"},
		{"duplicate checksum", "SHA256SUMS"},
		{"swapped downloads", "SHA256SUMS"},
		{"oversized manifest", "oversized release file"},
		{"formula with changed URL", "doct.rb"},
		{"rehashed formula with changed pin", "SHA256SUMS"},
		{"missing asset", "expected 6 files"},
		{"extra asset", "expected 6 files"},
		{"symlink", "unexpected entry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, p := range targets {
				write(t, filepath.Join(dir, p.archiveName()), []byte(p.goos+"/"+p.arch))
			}
			arm := filepath.Join(dir, "doct-"+tag+"-linux-arm64.tar.gz")
			intel := filepath.Join(dir, "doct-"+tag+"-darwin-amd64.tar.gz")
			formula, manifest, err := metadata(dir)
			if err != nil {
				t.Fatal(err)
			}
			switch tc.name {
			case "corrupt download":
				write(t, arm, []byte("truncated"))
			case "missing checksum":
				_, manifest, _ = strings.Cut(manifest, "\n")
			case "duplicate checksum":
				manifest = strings.Replace(manifest, "linux-amd64", "linux-arm64", 1)
			case "swapped downloads":
				write(t, arm, []byte("darwin/amd64"))
				write(t, intel, []byte("linux/arm64"))
			case "oversized manifest":
				manifest = strings.Repeat("0", 4097)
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
	for _, name := range []string{"other name", "not executable", "symlink", "oversized", "second file", "bad padding", "missing end block", "second stream", "bad CRC"} {
		t.Run(name, func(t *testing.T) {
			var body bytes.Buffer
			tw := tar.NewWriter(&body)
			h := &tar.Header{Name: "doct", Mode: 0o755, Size: 1, Format: tar.FormatUSTAR}
			switch name {
			case "other name":
				h.Name = "other"
			case "not executable":
				h.Mode = 0o644
			case "symlink":
				h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, "other", 0
			case "oversized":
				h.Size = maxBinarySize + 1
			}
			if err := tw.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if h.Size == 1 {
				if _, err := tw.Write([]byte{1}); err != nil {
					t.Fatal(err)
				}
			}
			if name == "second file" {
				if err := tw.WriteHeader(&tar.Header{Name: "extra"}); err != nil {
					t.Fatal(err)
				}
			}
			if name != "oversized" {
				if err := tw.Close(); err != nil {
					t.Fatal(err)
				}
			}
			switch name {
			case "bad padding":
				body.Bytes()[513] = 1
			case "missing end block":
				body.Truncate(body.Len() - 512)
			}
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			if _, err := gz.Write(body.Bytes()); err != nil {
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
			_, err := readArchive(path, nil)
			if err == nil {
				t.Fatal("accepted invalid archive")
			}
			if name == "oversized" && !strings.Contains(err.Error(), "single regular doct executable") {
				t.Fatalf("did not reject the oversized header before reading the body: %v", err)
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
	var data []byte
	for _, p := range targets {
		t.Run(p.goos+"/"+p.arch, func(t *testing.T) {
			data, err = readArchive(filepath.Join(dir, p.archiveName()), data)
			if err != nil {
				t.Fatal(err)
			}
			for _, other := range targets {
				if p != other && verifyBinary(data, other, revision) == nil {
					t.Errorf("accepted archive as %s/%s", other.goos, other.arch)
				}
			}
			if err := verifyBinary(data, p, strings.Repeat("0", 40)); err == nil {
				t.Error("accepted the wrong source commit")
			}
			checkBinaryIdentity(t, data, p, revision)
		})
	}
}

func checkBinaryIdentity(t *testing.T, data []byte, p target, revision string) {
	// Change the actual machine and executable type fields independently
	// of Go metadata. Only edit build strings in the section buildinfo reads.
	var info []byte
	var machine, kind int
	if p.goos == "linux" {
		machine, kind = 18, 16 // ELF e_machine and e_type
		file, err := elf.NewFile(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		section := file.Section(".go.buildinfo")
		if section == nil {
			t.Fatal("missing Go build information")
		}
		info = data[section.Offset : section.Offset+section.Size]
	} else {
		machine, kind = 4, 12 // Mach-O cputype and filetype
		file, err := macho.NewFile(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		section := file.Section("__go_buildinfo")
		if section == nil {
			t.Fatal("missing Go build information")
		}
		info = data[section.Offset : uint64(section.Offset)+section.Size]
	}
	for _, offset := range []int{machine, kind} {
		data[offset] ^= 1
		if err := verifyBinary(data, p, revision); err == nil {
			t.Errorf("accepted a changed binary header at %d", offset)
		}
		data[offset] ^= 1
	}
	for _, field := range []string{
		toolchain, "path\t" + module + "/cmd/doct", "mod\t" + module + "\t" + tag,
		"GOOS=" + p.goos, "GOARCH=" + p.arch, "CGO_ENABLED=0", "-trimpath=true",
		"vcs=git", "vcs.modified=false",
	} {
		i := bytes.Index(info, []byte(field))
		if i < 0 {
			t.Fatalf("missing build field %q", field)
		}
		i += len(field) - 1
		info[i] ^= 1
		if err := verifyBinary(data, p, revision); err == nil {
			t.Errorf("accepted a changed %q", field)
		}
		info[i] ^= 1
	}
}
