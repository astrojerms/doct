// Command macos prepares and checks a doct release for macOS and Linux.
// Run from the repository root. Neither operation publishes or runs the assets.
package main

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	module     = "github.com/astrojerms/doct"
	amd64Level = "v1"
	arm64Level = "v8.0"
)

type target struct {
	goos, arch string
}

//go:embed version
var versionFile string

//go:embed go-version
var goVersionFile string

var (
	tag       = strings.TrimSuffix(versionFile, "\n")
	toolchain = "go" + strings.TrimSuffix(goVersionFile, "\n")
	targets   = [...]target{
		{"darwin", "arm64"}, {"darwin", "amd64"},
		{"linux", "arm64"}, {"linux", "amd64"},
	}
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if !(len(args) == 3 && args[0] == "build" || len(args) == 4 && args[0] == "verify") {
		return fmt.Errorf("usage: go run ./packaging/macos {build SHA DIR | verify SHA DIR MANIFEST_SHA256}")
	}
	revision, dir := args[1], args[2]
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(revision) {
		return fmt.Errorf("expected full commit SHA")
	}
	if !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(tag) {
		return fmt.Errorf("invalid release version %q", tag)
	}
	if args[0] == "verify" {
		return verify(dir, revision, args[3])
	}
	if err := build(dir, revision); err != nil {
		return err
	}
	digest, err := fileDigest(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return err
	}
	if err := verify(dir, revision, digest); err != nil {
		return err
	}
	fmt.Println(digest)
	return nil
}

func (p target) archiveName() string {
	return "doct-" + tag + "-" + p.goos + "-" + p.arch + ".tar.gz"
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Derive both pins and the complete manifest from the archives themselves.
// The verifier compares bytes rather than interpreting downloaded Ruby or paths.
func metadata(dir string) (formula, manifest string, err error) {
	var sums strings.Builder
	downloads := make(map[string]string, 2)
	for _, p := range targets {
		name := p.archiveName()
		digest, err := fileDigest(filepath.Join(dir, name))
		if err != nil {
			return "", "", err
		}
		fmt.Fprintf(&sums, "%s  %s\n", digest, name)
		if p.goos == "darwin" {
			downloads[p.arch] = fmt.Sprintf(`url "https://%s/releases/download/%s/%s"
    sha256 "%s"`, module, tag, name, digest)
		}
	}
	formula = fmt.Sprintf(`class Doct < Formula
  desc "Review Markdown and discuss passages locally"
  homepage "https://%s"
  version "%s"

  if Hardware::CPU.arm?
    %s
  else
    %s
  end

  depends_on macos: :sequoia

  def install
    bin.install "doct"
  end

  test do
    assert_equal "doct v#{version}\n", shell_output("#{bin}/doct version")
  end
end
`, module, tag[1:], downloads["arm64"], downloads["amd64"])
	fmt.Fprintf(&sums, "%x  doct.rb\n", sha256.Sum256([]byte(formula)))
	return formula, sums.String(), nil
}
