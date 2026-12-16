package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"debug/buildinfo"
	"debug/macho"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

func inventory(dir string, names ...string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != len(names) {
		return fmt.Errorf("expected %d files in %s, got %d", len(names), dir, len(entries))
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !slices.Contains(names, entry.Name()) {
			return fmt.Errorf("unexpected entry %q", entry.Name())
		}
	}
	return nil
}

func checkFile(path, want string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(len(want)) {
		return fmt.Errorf("unexpected type or size for %s", path)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if string(got) != want {
		return fmt.Errorf("unexpected contents of %s", path)
	}
	return nil
}

func verify(dir, revision, digest string) error {
	if err := inventory(dir, "SHA256SUMS", "doct.rb", archiveName("arm64"), archiveName("amd64")); err != nil {
		return err
	}
	path := filepath.Join(dir, "SHA256SUMS")
	got, err := fileDigest(path)
	if err != nil {
		return err
	}
	if got != digest {
		return fmt.Errorf("SHA256SUMS digest mismatch: got %s", got)
	}
	formula, manifest, err := metadata(dir)
	if err != nil {
		return err
	}
	if err := checkFile(path, manifest); err != nil {
		return err
	}
	if err := checkFile(filepath.Join(dir, "doct.rb"), formula); err != nil {
		return err
	}
	for _, arch := range arches {
		name := archiveName(arch)
		binary, err := readArchive(filepath.Join(dir, name))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := verifyBinary(binary, arch, revision); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// Inspect one executable in memory. Never extract paths from a downloaded tarball.
func readArchive(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	in := bufio.NewReader(f)
	gz, err := gzip.NewReader(in)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	gz.Multistream(false)
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil {
		return nil, err
	}
	if h.Format != tar.FormatUSTAR || h.Name != "doct" || h.Typeflag != tar.TypeReg || h.Mode != 0o755 || h.Size < 1 || h.Size > 128<<20 {
		return nil, fmt.Errorf("expected a single regular doct executable")
	}
	data := make([]byte, h.Size)
	if _, err := io.ReadFull(tr, data); err != nil {
		return nil, err
	}
	if _, err := tr.Next(); err != io.EOF {
		return nil, fmt.Errorf("unexpected additional or invalid tar entry")
	}
	// tar EOF is not gzip EOF. Require a valid checksum and no second stream.
	var extra [1]byte
	if _, err := io.ReadFull(gz, extra[:]); err != io.EOF {
		return nil, fmt.Errorf("invalid gzip trailer or trailing tar data")
	}
	if _, err := in.Peek(1); err != io.EOF {
		return nil, fmt.Errorf("trailing archive data")
	}
	return data, nil
}

func verifyBinary(data []byte, arch, revision string) error {
	r := bytes.NewReader(data)
	file, err := macho.NewFile(r)
	if err != nil {
		return err
	}
	cpu := map[string]macho.Cpu{"arm64": macho.CpuArm64, "amd64": macho.CpuAmd64}[arch]
	if file.Type != macho.TypeExec || file.Cpu != cpu || file.Magic != macho.Magic64 {
		return fmt.Errorf("expected a darwin/%s Mach-O executable", arch)
	}
	info, err := buildinfo.Read(r)
	if err != nil {
		return err
	}
	if info.GoVersion != toolchain || info.Path != module+"/cmd/doct" || info.Main.Path != module || info.Main.Version != tag {
		return fmt.Errorf("expected doct %s built with %s, got %s %s %s", tag, toolchain, info.Path, info.Main.Version, info.GoVersion)
	}
	settings := make(map[string]string)
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	if settings["GOOS"] != "darwin" || settings["GOARCH"] != arch || settings["CGO_ENABLED"] != "0" || settings["-trimpath"] != "true" {
		return fmt.Errorf("unexpected build settings for darwin/%s", arch)
	}
	if settings["vcs"] != "git" || settings["vcs.revision"] != revision || settings["vcs.modified"] != "false" {
		return fmt.Errorf("expected a clean build from %s, got revision %q modified %q", revision, settings["vcs.revision"], settings["vcs.modified"])
	}
	return nil
}
