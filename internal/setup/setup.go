// Package setup manages the bundled agent skill in one explicit skills directory.
package setup

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/portable/pathcheck"
	"github.com/astrojerms/doct/skills"
)

const (
	pkg        = "doct"
	skill      = "SKILL.md"
	receipt    = ".doct-install"
	prefix     = "doct skill v1 sha256:"
	recordSize = len(prefix) + 2*sha256.Size + 1
)

// Result describes the installation after the requested operation.
type Result struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Changed bool   `json:"changed"`
}

type linkedComponent string

func (link linkedComponent) Error() string {
	return fmt.Sprintf("refusing to follow symlink %q; use --skills-dir with the physical skills directory", string(link))
}

// Run installs, inspects or removes the skill. An empty skillsDir selects
// the user's default; explicit directories do not depend on HOME.
func Run(action, skillsDir string) (Result, error) {
	return run(action, skillsDir, nil)
}

// InstallInteractive can install through a symlink after confirm approves
// the exact physical package directory. Approval is only for this call.
func InstallInteractive(skillsDir string, confirm func(link, packageDir string) (bool, error)) (Result, error) {
	return run("install", skillsDir, confirm)
}

func run(action, skillsDir string, confirm func(string, string) (bool, error)) (Result, error) {
	if action != "install" && action != "status" && action != "uninstall" {
		return Result{}, fmt.Errorf("unknown setup action %q", action)
	}
	dir, err := directory(skillsDir)
	if err != nil {
		return Result{}, err
	}
	result := Result{Path: filepath.Join(dir, pkg, skill), Status: "absent"}
	// Check the full target before creating any parents: the appended
	// doct directory itself could be the user's private config directory.
	if err := boundfs.OutsideStorageAllowMissingHome(result.Path); err != nil {
		return Result{}, fmt.Errorf("%q: %w", result.Path, err)
	}
	if err := result.run(action, dir, confirm); err != nil {
		return Result{}, fmt.Errorf("%q: %w", result.Path, err)
	}
	return result, nil
}

func directory(dir string) (string, error) {
	if dir == "" {
		home := os.Getenv("HOME")
		if !filepath.IsAbs(home) {
			return "", errors.New("set an absolute HOME or supply --skills-dir DIR")
		}
		dir = strings.TrimRight(home, "/") + "/.agents/skills"
	}
	first, _, _ := strings.Cut(dir, "/")
	if strings.TrimSpace(dir) == "" || strings.Contains(first, ":") || strings.Contains(dir, "://") || strings.HasPrefix(dir, "//") {
		return "", errors.New("expected a local skills directory")
	}
	if !filepath.IsAbs(dir) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		dir = cwd + "/" + dir
	}
	if !utf8.ValidString(dir) || strings.IndexFunc(dir, unicode.IsControl) >= 0 || strings.Contains(dir, "\\") {
		return "", errors.New("invalid skills directory")
	}
	// Cleaning a link followed by /.. would silently choose a different
	// directory before boundfs could reject the link.
	for part := range strings.SplitSeq(dir, "/") {
		if part == ".." {
			return "", errors.New("use a physical skills directory without .. components")
		}
	}
	dir = filepath.Clean(dir)
	if dir == "/" {
		return "", errors.New("choose a skills directory below the filesystem root")
	}
	if pathcheck.PrivateImage(dir) {
		return "", errors.New("cannot use private doct storage or reserved review paths; choose a separate local path")
	}
	return dir, nil
}

func (result *Result) run(action, dir string, confirm func(string, string) (bool, error)) error {
	var alias string
	var link linkedComponent
	err := checkParents(dir, action == "install" && confirm == nil)
	switch {
	case err == nil:
	case confirm != nil && errors.As(err, &link):
		alias = dir
		dir, err = resolveInstallDir(alias)
		if err != nil {
			return err
		}
	case errors.Is(err, fs.ErrNotExist):
		if action != "install" {
			return nil
		}
		if err := checkParents(dir, true); err != nil {
			return err
		}
	default:
		return err
	}
	root, err := boundfs.Open(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if alias != "" {
		if err := checkParents(dir, false); err != nil {
			return err
		}
		ok, err := confirm(string(link), filepath.Join(dir, pkg))
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("installation canceled; no changes made")
		}
		if current, err := filepath.EvalSymlinks(alias); err != nil || current != dir {
			return errors.New("skills symlink changed; run setup install again to review the destination")
		}
		result.Path = filepath.Join(dir, pkg, skill)
	}
	// Use only the bound physical root from here. Lock rechecks its identity,
	// including any replacement of the confirmed directory during the prompt.
	// Serialize the whole lifecycle on the shared parent. Neither an absent
	// package nor one exchanged by an upgrade provides a stable lock.
	unlock, err := root.Lock(".")
	if err != nil {
		return err
	}
	defer unlock()
	// Permissions may have changed while waiting for the parent lock.
	if err := checkParents(dir, false); err != nil {
		return err
	}
	found, err := inspect(root)
	if err != nil {
		return err
	}
	result.Status = found.status
	if action == "status" || action == "install" && found.status == "current" || action == "uninstall" && found.status == "absent" {
		return nil
	}
	if found.conflict != "" {
		return fmt.Errorf("%s; inspect and back up the package before moving it aside", found.conflict)
	}
	var data map[string][]byte
	result.Status = "absent"
	if action == "install" {
		data = map[string][]byte{skill: skills.Doct, receipt: record(skills.Doct)}
		result.Status = "current"
	}
	if found.replaceEmpty {
		err = root.ReplaceEmptyDir(pkg, data)
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("package conflict: %s/ is not empty; inspect and back up its contents before installing", pkg)
		}
	} else {
		err = root.UpdateDir(pkg, data, found.files...)
	}
	if err != nil {
		return err
	}
	result.Changed = true
	return nil
}

func resolveInstallDir(alias string) (string, error) {
	physical, err := filepath.EvalSymlinks(alias)
	if err != nil {
		return "", fmt.Errorf("cannot resolve symlinked skills directory %q: %w", alias, err)
	}
	dir, err := directory(physical)
	if err != nil {
		return "", err
	}
	target := filepath.Join(dir, pkg, skill)
	if err := boundfs.OutsideStorageAllowMissingHome(target); err != nil {
		return "", err
	}
	// Config paths can themselves be symlinked. Compare the destination
	// against the physical location as well as the configured spelling.
	if config, err := os.UserConfigDir(); err == nil {
		if config, err := filepath.EvalSymlinks(config); err == nil {
			private := filepath.Join(config, pkg)
			for parent := filepath.Dir(target); parent != "/"; parent = filepath.Dir(parent) {
				if strings.EqualFold(parent, private) {
					return "", errors.New("cannot use private doct storage; choose a separate local path")
				}
			}
		}
	}
	return dir, nil
}

func record(data []byte) []byte {
	return fmt.Appendf(nil, prefix+"%x\n", sha256.Sum256(data))
}

func validRecord(data []byte) bool {
	return len(data) == recordSize && bytes.HasPrefix(data, []byte(prefix)) &&
		data[len(data)-1] == '\n' && len(bytes.Trim(data[len(prefix):len(data)-1], "0123456789abcdef")) == 0
}

// Check physical directories before creating children or trusting a receipt.
// A manual package need not be private, but it mustn't allow arbitrary replacement.
func checkDirectory(root *boundfs.Root, name string) (os.FileInfo, error) {
	f, _, err := root.OpenDir(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Mode()&0002 != 0 && info.Mode()&os.ModeSticky == 0 {
		return nil, fmt.Errorf("unsafe world-writable skills path component %q", name)
	}
	return info, nil
}

type inspection struct {
	status       string
	conflict     string
	files        []boundfs.File
	replaceEmpty bool
}

func inspect(root *boundfs.Root) (inspection, error) {
	dir, err := checkDirectory(root, pkg)
	if errors.Is(err, fs.ErrNotExist) {
		return inspection{status: "absent"}, nil
	}
	if err != nil {
		return inspection{}, err
	}
	proof, proofInfo, err := read(root, pkg+"/"+receipt, int64(recordSize))
	if err != nil {
		return inspection{}, err
	}
	if !validRecord(proof.Data) {
		// Check the actual entry even without a receipt. An oversized or
		// empty receipt still exists and must block replacement.
		err := root.CheckFile(pkg+"/"+skill, math.MaxInt64)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return inspection{}, err
		}
		if proofInfo != nil {
			return inspection{status: "unmanaged", conflict: "invalid " + receipt + " receipt"}, nil
		}
		if err == nil {
			return inspection{status: "unmanaged", conflict: "unmanaged skill"}, nil
		}
		if boundfs.CheckOwner(dir) != nil {
			return inspection{}, fmt.Errorf("unsafe owner of %q", pkg)
		}
		return inspection{status: "absent", replaceEmpty: true}, nil
	}
	file, skillInfo, err := read(root, pkg+"/"+skill, 1<<20)
	if err != nil {
		return inspection{}, err
	}
	for _, info := range []os.FileInfo{proofInfo, skillInfo} {
		if info != nil && (info.Mode() != 0600 || boundfs.CheckOwner(info) != nil) {
			return inspection{}, fmt.Errorf("unsafe owner or permissions on %q", info.Name())
		}
	}
	return inspectManaged(root, file, proof)
}

func inspectManaged(root *boundfs.Root, file, proof boundfs.File) (inspection, error) {
	match, err := root.MatchPrivateEntries(pkg, skill, receipt)
	if err != nil {
		return inspection{}, err
	}
	if !match || file.Info == nil || !bytes.Equal(proof.Data, record(file.Data)) {
		return inspection{status: "modified", conflict: "modified package"}, nil
	}
	state := "outdated"
	if bytes.Equal(file.Data, skills.Doct) {
		state = "current"
	}
	return inspection{status: state, files: []boundfs.File{file, proof}}, nil
}

// Missing and oversized files both lack a content snapshot. Only missing
// files lack metadata: managed permissions still apply to oversized edits.
func read(root *boundfs.Root, name string, limit int64) (boundfs.File, os.FileInfo, error) {
	file, info, err := root.ReadOrStat(name, limit)
	if errors.Is(err, fs.ErrNotExist) {
		return boundfs.File{}, nil, nil
	}
	return file, info, err
}
