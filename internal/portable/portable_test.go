//go:build linux || darwin

package portable

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("read %q: got %q (%v), want %q", path, got, err, want)
	}
}

func wantAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected output %q (%v)", path, err)
	}
}

const validReview = " {\"version\": 1,\"document_id\":\"private\",\"threads\":[]}\r\n"

func TestPortableRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("source/images/sub", 0700); err != nil {
		t.Fatal(err)
	}
	const doc = "<img src='images/sub/a.bin'>\r\nλ"
	const asset = "\x00\xfa\r\n\xff"
	put(t, "source/plan.html", doc)
	put(t, "source/images/sub/a.bin", asset)
	put(t, "source/plan.html.doct.json", validReview)
	put(t, "source/secret", "omitted")
	if err := Pack("source/plan.html", "selected.doct", []string{"images/sub/a.bin"}, true); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("selected.doct", "restored/"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "restored/plan.html", doc)
	wantFile(t, "restored/plan.html.doct.json", validReview)
	wantFile(t, "restored/images/sub/a.bin", asset)
	wantAbsent(t, "restored/secret")
	wantAbsent(t, "restored/manifest.json")
	for _, name := range []string{"selected.doct", "restored", "restored/images", "restored/plan.html.doct.json", "restored/images/sub/a.bin"} {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("expected private %q: %v %v", name, info, err)
		}
	}
}

func TestDiscussionsRequireExplicitSelectionAndValidStorage(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "p.md", "")
	if err := Pack("p.md", "missing.doct", nil, true); err == nil {
		t.Fatal("missing review accepted")
	}
	put(t, "p.md.doct.json", `{"version":1,"document_id":"private","threads":[],"threads":[]}`)
	if err := Pack("p.md", "clean.doct", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("clean.doct", "clean"); err != nil {
		t.Fatal(err)
	}
	wantFile(t, "clean/p.md", "")
	wantAbsent(t, "clean/p.md.doct.json")
	if err := Pack("p.md", "broken.doct", nil, true); err == nil {
		t.Fatal("accepted duplicate sidecar field")
	}
	put(t, "p.md.doct.json", validReview)
	put(t, "p.md.doct.txn", "in progress")
	if err := Pack("p.md", "partial.doct", nil, true); err == nil {
		t.Fatal("accepted interrupted review")
	}
	for _, name := range []string{"missing.doct", "broken.doct", "partial.doct"} {
		wantAbsent(t, name)
	}
}

func TestPackRejectsAliasesAndSpecialFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("src", 0700); err != nil {
		t.Fatal(err)
	}
	put(t, "src/p.md", "source")
	put(t, "src/p.md.doct.json", validReview)
	put(t, "secret", "private")
	if err := os.Link("src/p.md.doct.json", "src/alias"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../secret", "src/link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", "src/parent"); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo("src/pipe", 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link", "parent/secret", "alias", "p.md.doct.json", "pipe", "../secret", "p.md", "/etc/passwd", "https://example.invalid/a"} {
		if err := Pack("src/p.md", "bad.doct", []string{name}, false); err == nil {
			t.Errorf("included %q", name)
		}
		wantAbsent(t, "bad.doct")
	}
	for _, name := range []string{"src/link", "src/pipe", "src/p.md.doct.json", "https://example.invalid/p.md"} {
		if err := Pack(name, "bad.doct", nil, false); err == nil {
			t.Errorf("packed %q", name)
		}
	}
	if err := Pack("src/p.md", "src/p.md", nil, false); err == nil {
		t.Fatal("overwrote input")
	}
	wantFile(t, "src/p.md", "source")
}

type member struct {
	name, data string
	mode       os.FileMode
}

func archive(t *testing.T, members ...member) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, m := range members {
		h := &zip.FileHeader{Name: m.name, Method: zip.Store}
		h.SetMode(m.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(m.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestUnpackRequiresSafeDeclaredPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	for i, assets := range [][]string{
		{"../escaped"}, {"folder/../../escaped"}, {"/abs"}, {`C:\tmp\x`}, {`a\..\x`}, {"a:stream"}, {"a//b"}, {"a/./b"}, {"CON.txt"}, {"COM¹.foo"}, {"a. "}, {"foo\x00"}, {"p.md.doct.json"}, {"p.md.doct.txn"}, {"x", "X"}, {"K", "K"}, {"a", "a/b"}, {"a/b", "A"}, {"p.MD/x"}, {"logo", "logo"}, {strings.Repeat("a/", 32) + "b"},
	} {
		data, err := json.Marshal(manifest{1, "p.md", assets, false})
		if err != nil {
			t.Fatal(err)
		}
		members := []member{{manifestName, string(data), 0600}, {"files/p.md", "doc", 0600}}
		for _, name := range assets {
			members = append(members, member{"files/" + name, "asset", 0600})
		}
		put(t, "bad.doct", string(archive(t, members...)))
		if err := Unpack("bad.doct", "new"); err == nil {
			t.Fatalf("case %d: accepted %q", i, assets)
		}
		wantAbsent(t, "new")
		wantAbsent(t, "escaped")
	}
}

func TestUnpackRejectsMalformedPackagesAndCleansUp(t *testing.T) {
	t.Chdir(t.TempDir())
	const plain = `{"version":1,"document":"p.md","assets":[],"discussions":false}`
	meta := func(s string) member { return member{manifestName, s, 0600} }
	doc := member{"files/p.md", "doc", 0600}
	for i, members := range [][]member{
		{doc}, {meta(plain)}, {meta(plain), meta(plain), doc}, {meta(plain), doc, doc},
		{meta(plain), doc, {"files/p.md.doct.json", validReview, 0600}},
		{meta(strings.Replace(plain, "false", "true", 1)), doc, {"files/p.md.doct.json", `{"version":1,"document_id":"id","threads":[],"unknown":true}`, 0600}},
		{meta(strings.Replace(plain, "false", "true", 1)), doc},
		{meta(strings.Replace(plain, "1", "2", 1)), doc},
		{meta(strings.Replace(plain, "1", `1,"version":1`, 1)), doc},
		{meta(strings.Replace(plain, `,"discussions":false`, "", 1)), doc},
		{meta(plain), {"files/p.md", "target", os.ModeSymlink}},
		{meta(plain), {"files/p.md", "", os.ModeNamedPipe}},
		{meta(plain), {"files/p.md", "\xff", 0600}},
	} {
		put(t, "bad.doct", string(archive(t, members...)))
		if err := Unpack("bad.doct", "new"); err == nil {
			t.Fatalf("accepted invalid package %d", i)
		}
		wantAbsent(t, "new")
	}
	data := archive(t, meta(strings.Replace(plain, "[]", `["a/b"]`, 1)), doc, member{"files/a/b", "binary", 0600})
	data[bytes.Index(data, []byte("binary"))] ^= 1
	put(t, "bad.doct", string(data))
	if err := Unpack("bad.doct", "new"); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("corrupt final asset: %v", err)
	}
	files, err := os.ReadDir(".")
	if err != nil || len(files) != 1 || files[0].Name() != "bad.doct" {
		t.Fatalf("unexpected artifacts after failure: %v (%v)", files, err)
	}
}

func TestUnpackRefusesForgedExpansionSizes(t *testing.T) {
	t.Chdir(t.TempDir())
	var compressed bytes.Buffer
	stream, err := flate.NewWriter(&compressed, flate.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = stream.Write(bytes.Repeat([]byte("data"), 4096)); err != nil {
		t.Fatal(err)
	}
	if err = stream.Close(); err != nil {
		t.Fatal(err)
	}
	for _, size := range []uint64{1, maxPayload, maxPayload + 1} {
		var raw bytes.Buffer
		zw := zip.NewWriter(&raw)
		for name, data := range map[string]string{
			manifestName: `{"version":1,"document":"p.md","assets":["img"],"discussions":false}`,
			"files/p.md": "document",
		} {
			w, err := zw.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte(data)); err != nil {
				t.Fatal(err)
			}
		}
		w, err := zw.CreateRaw(&zip.FileHeader{
			Name: "files/img", Method: zip.Deflate, UncompressedSize64: size, CompressedSize64: uint64(compressed.Len()),
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(compressed.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err = zw.Close(); err != nil {
			t.Fatal(err)
		}
		put(t, "bad.doct", raw.String())
		err = Unpack("bad.doct", "new")
		if err == nil || size == maxPayload && !strings.Contains(err.Error(), "payload limit") || size > maxPayload && !strings.Contains(err.Error(), "oversized") {
			t.Fatalf("forged expanded size %d: %v", size, err)
		}
		wantAbsent(t, "new")
	}
}

func TestUnpackSizeLimitsAndExclusiveDestination(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "plan.md", "source")
	if err := Pack("plan.md", "file.doct", nil, false); err != nil {
		t.Fatal(err)
	}
	for i, path := range []string{"dest", "staging"} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			put(t, path+"/data", "temporary")
		}
	}
	if err := Unpack("file.doct", "dest"); err == nil {
		t.Fatal("replaced existing directory")
	}
	if err := publish("staging", "dest"); err == nil {
		t.Fatal("replaced racing empty destination")
	}
	wantFile(t, "staging/data", "temporary")
	wantAbsent(t, "dest/data")
	if err := os.Truncate("file.doct", maxArchive+1); err != nil {
		t.Fatal(err)
	}
	if err := Unpack("file.doct", "too-big"); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("archive limit: %v", err)
	}
	if err := os.Truncate("plan.md", maxText+1); err != nil {
		t.Fatal(err)
	}
	if err := Pack("plan.md", "too-big", nil, false); err == nil || !strings.Contains(err.Error(), fmt.Sprint(maxText)) {
		t.Fatalf("document limit: %v", err)
	}
	wantAbsent(t, "too-big")
}
