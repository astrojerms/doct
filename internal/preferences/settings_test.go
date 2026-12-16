package preferences

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReaderProfile(t *testing.T) {
	file := filepath.Join(filepath.Dir(configPath(t)), "settings.json")
	check := func(t *testing.T, want Reader) {
		t.Helper()
		if got, err := Load(); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("settings: got %+v, %v; want %+v", got, err, want)
		}
	}
	defaults := Reader{Theme: "dark", Density: "automatic"}
	check(t, defaults)
	if _, err := os.Stat(filepath.Dir(file)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("reading absent preferences created a directory: %v", err)
	}
	if err := SetAuthor("Saved"); err != nil {
		t.Fatal(err)
	}
	const body = `{"theme":"dark","width":72,"confirm":true,"hide_resolved":true,"addr":"localhost:0"}`
	if err := os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	addr := "localhost:0"
	want := Reader{Theme: "dark", Density: "automatic", Width: 72, Confirm: true, HideResolved: true, Addr: &addr}
	check(t, want)
	t.Run("independent profile", func(t *testing.T) {
		configPath(t)
		check(t, defaults)
	})
	if err := SetAuthor(""); err != nil {
		t.Fatal(err)
	}
	check(t, want)
	if data, err := os.ReadFile(file); err != nil || string(data) != body {
		t.Fatalf("clearing the display name changed reading preferences: %q, %v", data, err)
	}
	if err := os.WriteFile(file, []byte(`{"width":20,"addr":"[::1]:65535"}`), 0600); err != nil {
		t.Fatal(err)
	}
	addr = "[::1]:65535"
	check(t, Reader{Theme: "dark", Density: "automatic", Width: 20, Addr: &addr})
	if err := os.WriteFile(file, []byte(`{"theme":"system","width":20}`), 0600); err != nil {
		t.Fatal(err)
	}
	check(t, Reader{Theme: "system", Density: "automatic", Width: 20})
	for _, density := range []string{"automatic", "comfortable", "compact"} {
		body := `{"theme":"light","width":240,"density":"` + density + `"}`
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		check(t, Reader{Theme: "light", Density: density, Width: 240})
	}
}

func TestInvalidReaderSettings(t *testing.T) {
	file := filepath.Join(filepath.Dir(configPath(t)), "settings.json")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	invalid := []string{
		``, `null`, `{} {}`, `{"width":null}`, `{"Width":60}`, `{"confirm":true,"confirm":false}`,
		`{"theme":"PRIVATE"}`, `{"theme":""}`, `{"width":-1}`, `{"width":19}`, `{"width":241}`,
		`{"density":null}`, `{"density":false}`, `{"density":""}`, `{"density":"Compact"}`,
		`{"theme":"light","width":72,"density":"PRIVATE"}`, `{"density":"auto"}`,
		`{"width":20.5}`, `{"hide_resolved":1}`, `{"confirm":"false"}`, `{"theme":"dark","author":"PRIVATE"}`,
		`{"access":"PRIVATE"}`, `{"token":"PRIVATE"}`, `{"key":"PRIVATE"}`, `{"cert":"PRIVATE"}`,
		`{"PRIVATE":true}`, `{}` + strings.Repeat(" ", 16<<10),
	}
	for _, addr := range []string{
		"", "localhost", "localhost:65536", "localhost:http", ":0", "[::]:0", "0.0.0.0:0",
		"[::1%eth0]:0", "[::ffff:127.0.0.1]:0", "192.0.2.1:443", "review.example.org:443", "localhost.evil:80",
	} {
		invalid = append(invalid, `{"theme":"light","addr":"`+addr+`"}`)
	}
	for _, body := range invalid {
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(); err == nil || got != (Reader{}) || strings.Contains(err.Error(), "PRIVATE") {
			t.Errorf("expected safe rejection of %.80q, got %+v, %v", body, got, err)
		}
	}
}

func TestReaderRejectsLinkedSettings(t *testing.T) {
	file := filepath.Join(filepath.Dir(configPath(t)), "settings.json")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(other, []byte(`{"confirm":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, file); err != nil {
		t.Skip(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("followed a link to another profile")
	}
}

func TestReaderWithoutAbsoluteConfigIgnoresWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, ".")
	}
	if err := os.Mkdir("doct", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("doct", "settings.json"), []byte(`{"theme":"light"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(); err != nil || got.Theme != "dark" {
		t.Fatalf("working directory affected settings: %+v, %v", got, err)
	}
}
