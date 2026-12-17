package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func build(dir, revision string) error {
	if runtime.Version() != toolchain {
		return fmt.Errorf("build with %s, not %s", toolchain, runtime.Version())
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		if err := inventory(dir); err != nil {
			return fmt.Errorf("need an empty output directory: %w", err)
		}
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "doct-release-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, "src")
	if err := os.Mkdir(src, 0o700); err != nil {
		return err
	}
	// Do not let a caller's Git environment redirect the checkout or tag.
	var env []string
	for _, pair := range os.Environ() {
		if !strings.HasPrefix(pair, "GIT_") {
			env = append(env, pair)
		}
	}
	env = append(env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "PWD="+src)
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env, cmd.Stderr = src, env, os.Stderr
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	// Fetch just the checked-out commit, never the user's tags or working files.
	if _, err := git("init", "-q"); err != nil {
		return err
	}
	if _, err := git("fetch", "-q", "--no-tags", "--depth=1", root, "HEAD"); err != nil {
		return err
	}
	head, err := git("rev-parse", "FETCH_HEAD")
	if err != nil {
		return err
	}
	if head != revision {
		return fmt.Errorf("HEAD is %s, expected %s", head, revision)
	}
	if _, err := git("checkout", "-q", "--detach", revision); err != nil {
		return err
	}
	for name, want := range map[string]string{"version": versionFile, "go-version": goVersionFile} {
		if err := checkFile(filepath.Join(src, "packaging/macos", name), want); err != nil {
			return err
		}
	}
	if _, err := git("tag", tag, revision); err != nil {
		return err
	}

	env = append(env, "GOTOOLCHAIN=local", "GOENV=off", "GOWORK=off", "GOFLAGS=", "GOEXPERIMENT=",
		"CGO_ENABLED=0", "GOAMD64="+amd64Level, "GOARM64="+arm64Level)
	binary := filepath.Join(tmp, "doct")
	for _, p := range targets {
		cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin/go"), "build", "-mod=readonly",
			"-buildvcs=true", "-trimpath", "-o", binary, "./cmd/doct")
		cmd.Dir, cmd.Env, cmd.Stderr = src, append(env, "GOOS="+p.goos, "GOARCH="+p.arch), os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("build %s/%s: %w", p.goos, p.arch, err)
		}
		if err := archive(filepath.Join(dir, p.archiveName()), binary); err != nil {
			return err
		}
	}
	formula, manifest, err := metadata(dir)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "doct.rb"), []byte(formula), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(manifest), 0o644)
}

func archive(path, binary string) error {
	in, err := os.Open(binary)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	// Keep checkout paths, timestamps, owners and the host umask out of the archive.
	err = tw.WriteHeader(&tar.Header{Name: "doct", Mode: 0o755, Size: info.Size(), Format: tar.FormatUSTAR})
	if err == nil {
		_, err = io.Copy(tw, in)
	}
	return errors.Join(err, tw.Close(), gz.Close(), out.Close())
}
