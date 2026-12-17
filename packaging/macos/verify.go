package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

const maxBinarySize = 128 << 20

func inventory(dir string, names ...string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	entries, err := f.ReadDir(len(names) + 1)
	if err != nil && err != io.EOF {
		return err
	}
	if len(entries) != len(names) {
		return fmt.Errorf("expected %d files in %s, got %d", len(names), dir, len(entries))
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !slices.Contains(names, entry.Name()) {
			return fmt.Errorf("unexpected entry %q", entry.Name())
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		limit := int64(maxBinarySize + 1<<20) // Allow tar and gzip overhead.
		if entry.Name() == "SHA256SUMS" || entry.Name() == "doct.rb" {
			limit = 4096
		}
		if info.Size() > limit {
			return fmt.Errorf("oversized release file %q", entry.Name())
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
	names := make([]string, 0, len(targets)+2)
	names = append(names, "SHA256SUMS", "doct.rb")
	for _, p := range targets {
		names = append(names, p.archiveName())
	}
	if err := inventory(dir, names...); err != nil {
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
	var data []byte
	for _, p := range targets {
		name := p.archiveName()
		data, err = readArchive(filepath.Join(dir, name), data)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := verifyBinary(data, p, revision); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// Inspect one executable in memory. Never extract paths from a downloaded tarball.
func readArchive(path string, data []byte) ([]byte, error) {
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
	// A single USTAR header can't have extended headers before it. Bound
	// header parsing separately from the executable and require both end blocks.
	const block = 512
	h, err := tar.NewReader(io.LimitReader(gz, block)).Next()
	if err != nil {
		return nil, err
	}
	if h.Format != tar.FormatUSTAR || h.Name != "doct" || h.Typeflag != tar.TypeReg ||
		h.Linkname != "" || h.Mode != 0o755 || h.Size < 1 || h.Size > maxBinarySize {
		return nil, fmt.Errorf("expected a single regular doct executable")
	}
	if int64(cap(data)) < h.Size {
		data = make([]byte, h.Size)
	}
	data = data[:h.Size]
	if _, err := io.ReadFull(gz, data); err != nil {
		return nil, err
	}
	var trailer [3 * block]byte
	padding := (block - h.Size%block) % block
	if _, err := io.ReadFull(gz, trailer[:padding+2*block]); err != nil || trailer != [3 * block]byte{} {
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

func verifyFormat(r *bytes.Reader, p target) error {
	switch p.goos {
	case "darwin":
		file, err := macho.NewFile(r)
		if err != nil {
			return err
		}
		cpu := map[string]macho.Cpu{"arm64": macho.CpuArm64, "amd64": macho.CpuAmd64}[p.arch]
		if file.Type != macho.TypeExec || file.Cpu != cpu || file.Magic != macho.Magic64 || file.ByteOrder != binary.LittleEndian {
			return fmt.Errorf("expected a darwin/%s Mach-O executable", p.arch)
		}
	case "linux":
		file, err := elf.NewFile(r)
		if err != nil {
			return err
		}
		machine := map[string]elf.Machine{"arm64": elf.EM_AARCH64, "amd64": elf.EM_X86_64}[p.arch]
		if file.Type != elf.ET_EXEC || file.Machine != machine || file.Class != elf.ELFCLASS64 ||
			file.Data != elf.ELFDATA2LSB || file.OSABI != elf.ELFOSABI_NONE {
			return fmt.Errorf("expected a linux/%s ELF executable", p.arch)
		}
		// The pure Go Linux builds have no dynamic loader. The entry point
		// must be backed by bytes in an executable load segment.
		var entry bool
		for _, prog := range file.Progs {
			switch prog.Type {
			case elf.PT_INTERP, elf.PT_DYNAMIC:
				return fmt.Errorf("expected a static Linux executable")
			case elf.PT_LOAD:
				if prog.Off > uint64(r.Size()) || prog.Filesz > uint64(r.Size())-prog.Off || prog.Filesz > prog.Memsz {
					return fmt.Errorf("invalid ELF load segment")
				}
				if prog.Flags&elf.PF_X != 0 && file.Entry >= prog.Vaddr && file.Entry-prog.Vaddr < prog.Filesz {
					entry = true
				}
			}
		}
		if !entry {
			return fmt.Errorf("invalid ELF entry point")
		}
	default:
		return fmt.Errorf("unsupported platform %q", p.goos)
	}
	return nil
}

func verifyBinary(data []byte, p target, revision string) error {
	r := bytes.NewReader(data)
	if err := verifyFormat(r, p); err != nil {
		return err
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
	if settings["GOOS"] != p.goos || settings["GOARCH"] != p.arch ||
		settings["CGO_ENABLED"] != "0" || settings["-trimpath"] != "true" ||
		settings["-compiler"] != "gc" || settings["-buildmode"] != "exe" ||
		p.arch == "amd64" && settings["GOAMD64"] != amd64Level ||
		p.arch == "arm64" && settings["GOARM64"] != arm64Level {
		return fmt.Errorf("unexpected build settings for %s/%s", p.goos, p.arch)
	}
	if settings["vcs"] != "git" || settings["vcs.revision"] != revision || settings["vcs.modified"] != "false" {
		return fmt.Errorf("expected a clean build from %s, got revision %q modified %q", revision, settings["vcs.revision"], settings["vcs.modified"])
	}
	return nil
}
