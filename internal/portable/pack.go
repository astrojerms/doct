package portable

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// Pack writes a new archive. Relative asset names resolve at the document,
// not the current working directory. A review is never discovered by glob.
func Pack(input, output string, assets []string, discussions bool) error {
	dir, base, err := archivePath(input)
	if err != nil {
		return err
	}
	parent, err := destination(output)
	if err != nil {
		return err
	}
	if assets == nil {
		assets = []string{}
	}
	m := manifest{1, base, assets, discussions}
	names, err := m.paths(dir)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := snapshot(root, m, names)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(parent, ".doct-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = writeArchive(tmp, m, files)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// Linking a completed sibling refuses even a racing destination.
	return os.Link(tmp.Name(), output)
}

func optional(root *os.Root, name string) (os.FileInfo, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return info, err
}

func snapshot(root *os.Root, m manifest, names []string) ([]entry, error) {
	if m.Discussions {
		// Don't split a cooperating acceptance or sync across two snapshots.
		lock, err := root.Open(".")
		if err != nil {
			return nil, err
		}
		defer lock.Close()
		if err := lockShared(lock); err != nil {
			return nil, err
		}
	}
	// Even an explicitly named asset may be a hard link to private data.
	review, err := optional(root, m.Document+sidecar)
	if err != nil {
		return nil, err
	}
	intent, err := optional(root, m.Document+journal)
	if err != nil {
		return nil, err
	}
	if m.Discussions {
		if intent != nil {
			return nil, fmt.Errorf("pending operation for %q; finish acceptance or sync recovery before packaging discussions", m.Document)
		}
		if review == nil {
			return nil, fmt.Errorf("--with-discussions requires an existing review %q", m.Document+sidecar)
		}
	}
	files := make([]entry, 0, len(names))
	for _, name := range names {
		info, err := regular(root, name)
		if err != nil {
			return nil, err
		}
		if (review != nil && name != m.Document+sidecar && os.SameFile(info, review)) || (intent != nil && os.SameFile(info, intent)) {
			return nil, fmt.Errorf("%q aliases review storage", name)
		}
		files = append(files, entry{name: name, size: info.Size(), open: func() (io.ReadCloser, error) {
			return openChecked(root, name, info)
		}})
	}
	return files, validate(files, m.Discussions)
}

// Root prevents an intermediate symlink swap from escaping; reject even
// in-tree symlinks so the caller explicitly names every included file.
func regular(root *os.Root, name string) (os.FileInfo, error) {
	for i := range name {
		if name[i] == '/' {
			info, err := root.Lstat(name[:i])
			if err != nil {
				return nil, err
			}
			if !info.IsDir() {
				return nil, fmt.Errorf("%q is not a regular directory", name[:i])
			}
		}
	}
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%q must be a regular file, not a link or special file", name)
	}
	return info, nil
}

func openChecked(root *os.Root, name string, expected os.FileInfo) (*os.File, error) {
	f, err := openInput(root, name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && (!info.Mode().IsRegular() || !os.SameFile(expected, info) || info.Size() != expected.Size() || !info.ModTime().Equal(expected.ModTime())) {
		err = fmt.Errorf("%q changed during packaging", name)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func writeArchive(w io.Writer, m manifest, files []entry) error {
	zw := zip.NewWriter(w)
	meta, err := zw.Create(manifestName)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(meta)
	enc.SetEscapeHTML(false)
	if err = enc.Encode(m); err != nil {
		return err
	}
	for _, file := range files {
		part, err := zw.Create(prefix + file.name)
		if err != nil {
			return err
		}
		if err = file.copyTo(part); err != nil {
			return fmt.Errorf("pack %q: %w", file.name, err)
		}
	}
	return zw.Close()
}
