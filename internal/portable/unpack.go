package portable

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/strictjson"
)

// Unpack publishes only a complete new directory. Never replace even an
// empty directory created by another process while we were extracting.
func Unpack(input, output string) error {
	dir, base, err := archivePath(input)
	if err != nil {
		return err
	}
	output = strings.TrimRight(output, "/")
	parent, err := destination(output)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := regular(root, base)
	if err != nil {
		return err
	}
	if info.Size() > maxArchive {
		return errors.New("archive exceeds 132 MiB limit")
	}
	file, err := openChecked(root, base, info)
	if err != nil {
		return err
	}
	defer file.Close()
	files, err := readArchive(file, info.Size(), filepath.Join(parent, filepath.Base(output)))
	if err != nil {
		return fmt.Errorf("invalid package %q: %w", input, err)
	}

	staged, err := os.MkdirTemp(parent, ".doct-*")
	if err != nil {
		return err
	}
	if err = extract(staged, files); err == nil {
		if err = publish(staged, output); err != nil {
			err = fmt.Errorf("publish %q: %w", output, err)
		}
	}
	if err != nil {
		return errors.Join(err, os.RemoveAll(staged))
	}
	return nil
}

// archive/zip may consume arbitrarily many central directory records before
// returning its file list. Bound that work separately from payload reads.
type budgetReader struct {
	r    io.ReaderAt
	left int64
}

func (r *budgetReader) ReadAt(p []byte, off int64) (int, error) {
	if int64(len(p)) > r.left {
		return 0, errors.New("ZIP read limit exceeded")
	}
	n, err := r.r.ReadAt(p, off)
	r.left -= int64(n)
	return n, err
}

func zipEntry(z *zip.File) entry {
	return entry{name: strings.TrimPrefix(z.Name, prefix), size: int64(z.UncompressedSize64), open: z.Open, checkZeroCRC: z.CRC32 == 0 && z.Flags&8 == 0 && z.UncompressedSize64 != 0}
}

func readArchive(file io.ReaderAt, size int64, root string) ([]entry, error) {
	reader := &budgetReader{file, 2 << 20}
	zr, err := zip.NewReader(reader, size)
	if err != nil {
		return nil, err
	}
	reader.left = maxArchive
	if len(zr.File) > maxAssets+3 {
		return nil, errors.New("too many ZIP entries")
	}
	index := make(map[string]*zip.File, len(zr.File))
	for _, z := range zr.File {
		if index[z.Name] != nil {
			return nil, fmt.Errorf("duplicate ZIP entry %q", z.Name)
		}
		if !z.Mode().IsRegular() || z.NonUTF8 || z.Flags & ^uint16(0x080e) != 0 || (z.Method != zip.Store && z.Method != zip.Deflate) {
			return nil, fmt.Errorf("unsupported ZIP entry %q", z.Name)
		}
		if z.UncompressedSize64 > maxPayload || z.CompressedSize64 > maxArchive {
			return nil, fmt.Errorf("oversized ZIP entry %q", z.Name)
		}
		index[z.Name] = z
	}
	if index[manifestName] == nil {
		return nil, errors.New("missing manifest.json")
	}
	meta := zipEntry(index[manifestName])
	if err := meta.read(maxManifest); err != nil {
		return nil, err
	}
	var m manifest
	if err := strictjson.Decode(meta.data, &m, func(field string, value any) error {
		if field == "" && !value.(map[string]bool)["discussions"] {
			return errors.New("missing discussions flag")
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("invalid manifest: %w", err)
	}
	names, err := m.paths(root)
	if err != nil {
		return nil, err
	}
	if len(names)+1 != len(index) {
		return nil, errors.New("ZIP entries do not match manifest")
	}
	files := make([]entry, 0, len(names))
	for _, name := range names {
		z := index[prefix+name]
		if z == nil {
			return nil, fmt.Errorf("missing ZIP entry %q", prefix+name)
		}
		files = append(files, zipEntry(z))
	}
	return files, validate(files, m.Discussions)
}

func extract(dir string, files []entry) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, file := range files {
		if parent := path.Dir(file.name); parent != "." {
			if err := root.MkdirAll(parent, 0700); err != nil {
				return err
			}
		}
		out, err := root.OpenFile(file.name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		err = file.copyTo(out)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return fmt.Errorf("unpack %q: %w", file.name, err)
		}
	}
	// A volume may equate names that Unicode simple folding doesn't.
	// A declared sidecar is always second and protected by O_EXCL above.
	for _, suffix := range []string{sidecar, journal} {
		name := files[0].name + suffix
		if suffix == sidecar && len(files) > 1 && files[1].name == name {
			continue
		}
		info, err := optional(root, name)
		if err != nil {
			return err
		}
		if info != nil {
			return fmt.Errorf("staged entry aliases reserved path %q", name)
		}
	}
	return nil
}
