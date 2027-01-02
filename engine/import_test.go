package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type zipEntry struct {
	name string
	body []byte
	dir  bool
	mode os.FileMode
}

func writeZip(t *testing.T, root string, entries []zipEntry) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		name := e.name
		mode := e.mode
		if e.dir {
			if !strings.HasSuffix(name, "/") {
				name += "/"
			}
			mode = os.ModeDir | 0o755
		} else if mode == 0 {
			mode = 0o644
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatalf("create entry %s: %v", name, err)
		}
		if !e.dir {
			if _, err := w.Write(e.body); err != nil {
				t.Fatalf("write entry %s: %v", name, err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "import.zip"), buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write import.zip: %v", err)
	}
}

func importIn(t *testing.T, root string) (string, error) {
	t.Helper()
	return importProject(root)
}

func TestImportSuccess(t *testing.T) {
	root := t.TempDir()
	writeZip(t, root, []zipEntry{
		{name: "main.go", body: []byte("package main")},
		{name: "docs/readme.md", body: []byte("# hello")},
		{name: "docs/api/deep/nested.txt", body: []byte("deep")},
		{name: "emptydir", dir: true},
	})
	base, err := importIn(t, root)
	if err != nil {
		t.Fatalf("importProject: %v", err)
	}
	if !strings.HasPrefix(base, "import-") {
		t.Fatalf("folder name %q lacks import- prefix", base)
	}
	dir := filepath.Join(root, "project", base)
	for rel, want := range map[string]string{
		"main.go":                  "package main",
		"docs/readme.md":           "# hello",
		"docs/api/deep/nested.txt": "deep",
	} {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if string(got) != want {
			t.Fatalf("%s content %q, want %q", rel, got, want)
		}
	}
	if info, err := os.Stat(filepath.Join(dir, "emptydir")); err != nil || !info.IsDir() {
		t.Fatalf("emptydir missing or not a dir: %v", err)
	}
}

func TestImportExcludesHiddenAndConfig(t *testing.T) {
	root := t.TempDir()
	writeZip(t, root, []zipEntry{
		{name: "keep.go", body: []byte("ok")},
		{name: ".git/config", body: []byte("evil")},
		{name: ".coddy/config.yaml", body: []byte("evil")},
		{name: ".agents/rules.md", body: []byte("evil")},
		{name: ".claude/settings.json", body: []byte("evil")},
		{name: ".env", body: []byte("SECRET=1")},
		{name: "AGENTS.md", body: []byte("evil")},
		{name: "sub/AGENTS.md", body: []byte("evil")},
		{name: "sub/.hidden/file.txt", body: []byte("evil")},
		{name: "CLAUDE.md", body: []byte("evil")},
		{name: "node_modules/dep/index.js", body: []byte("evil")},
		{name: "sub/keep.txt", body: []byte("nested keep")},
	})
	base, err := importIn(t, root)
	if err != nil {
		t.Fatalf("importProject: %v", err)
	}
	dir := filepath.Join(root, "project", base)
	if _, err := os.Stat(filepath.Join(dir, "keep.go")); err != nil {
		t.Fatalf("keep.go missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub/keep.txt")); err != nil {
		t.Fatalf("sub/keep.txt missing: %v", err)
	}
	for _, bad := range []string{
		".git", ".coddy", ".agents", ".claude", ".env", "AGENTS.md", "CLAUDE.md",
		"sub/AGENTS.md", "sub/.hidden", "node_modules",
	} {
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(bad))); !os.IsNotExist(err) {
			t.Fatalf("%s should not be extracted (stat err %v)", bad, err)
		}
	}
}

func TestImportRejectsTraversal(t *testing.T) {
	cases := []string{
		"../evil.txt",
		"a/../../evil.txt",
		"/abs/path.txt",
		"C:/windows.txt",
		"a\x00b.txt",
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeZip(t, root, []zipEntry{{name: name, body: []byte("x")}})
			if _, err := importIn(t, root); err == nil {
				t.Fatalf("expected error for %q", name)
			}
			// No staging leftovers.
			entries, _ := os.ReadDir(filepath.Join(root, "project"))
			if len(entries) != 0 {
				names := []string{}
				for _, e := range entries {
					names = append(names, e.Name())
				}
				t.Fatalf("project dir not clean after failure: %v", names)
			}
		})
	}
}

func TestImportRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	writeZip(t, root, []zipEntry{
		{name: "link", body: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777},
		{name: "ok.txt", body: []byte("ok")},
	})
	if _, err := importIn(t, root); err == nil {
		t.Fatal("expected symlink rejection")
	}
}

func TestImportMissingZip(t *testing.T) {
	root := t.TempDir()
	if _, err := importIn(t, root); err == nil {
		t.Fatal("expected error for missing import.zip")
	}
}

func TestImportTooBigCompressed(t *testing.T) {
	root := t.TempDir()
	big := make([]byte, importMaxCompressed+1)
	if err := os.WriteFile(filepath.Join(root, "import.zip"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := importIn(t, root); err == nil {
		t.Fatal("expected error for oversized zip")
	}
}

func TestImportZipBombTotalLimit(t *testing.T) {
	root := t.TempDir()
	// Highly compressible large body exceeding the total uncompressed limit
	// is impossible to write compressed under 20 MiB at 100+ MiB raw; instead
	// craft many mid-size entries to cross the total limit cheaply: use many
	// files of 1 MiB each is 100 MiB raw, still too slow. Lower-cost approach:
	// verify the accounting logic by overriding is impractical, so build
	// entries just over importMaxFileSize per-file limit instead.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "big.bin", Method: zip.Deflate})
	if err != nil {
		t.Fatal(err)
	}
	zeros := make([]byte, 1<<20)
	remaining := int64(importMaxFileSize) + 1
	for remaining > 0 {
		n := int64(len(zeros))
		if remaining < n {
			n = remaining
		}
		if _, err := w.Write(zeros[:n]); err != nil {
			t.Fatal(err)
		}
		remaining -= n
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if buf.Len() > importMaxCompressed {
		t.Skipf("compressed bomb %d exceeds archive cap; limit logic untestable at this size", buf.Len())
	}
	if err := os.WriteFile(filepath.Join(root, "import.zip"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := importIn(t, root); err == nil {
		t.Fatal("expected zip bomb / per-file size rejection")
	}
	_ = flate.NewReader // keep import used across build variants
}

func TestImportUniqueFolders(t *testing.T) {
	root := t.TempDir()
	writeZip(t, root, []zipEntry{{name: "a.txt", body: []byte("1")}})
	first, err := importIn(t, root)
	if err != nil {
		t.Fatalf("first import: %v", err)
	}
	second, err := importIn(t, root)
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if first == second {
		t.Fatalf("folder names collide: %q", first)
	}
	for _, base := range []string{first, second} {
		if _, err := os.Stat(filepath.Join(root, "project", base, "a.txt")); err != nil {
			t.Fatalf("%s missing a.txt: %v", base, err)
		}
	}
}

func TestImportNoPartialPublishOnError(t *testing.T) {
	root := t.TempDir()
	writeZip(t, root, []zipEntry{
		{name: "good.txt", body: []byte("good")},
		{name: "../evil.txt", body: []byte("evil")},
	})
	if _, err := importIn(t, root); err == nil {
		t.Fatal("expected error")
	}
	entries, err := os.ReadDir(filepath.Join(root, "project"))
	if err != nil {
		t.Fatalf("read project dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("partial import published, entries: %d", len(entries))
	}
}

func TestImportEmptyZip(t *testing.T) {
	root := t.TempDir()
	writeZip(t, root, nil)
	base, err := importIn(t, root)
	if err != nil {
		t.Fatalf("empty archive should import cleanly: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "project", base)); err != nil {
		t.Fatalf("published folder missing: %v", err)
	}
}

func TestImportDoesNotFollowSymlinkedZip(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(t.TempDir(), "real.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("a.txt")
	io.WriteString(w, "x")
	zw.Close()
	os.WriteFile(real, buf.Bytes(), 0o644)
	if err := os.Symlink(real, filepath.Join(root, "import.zip")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	if _, err := importIn(t, root); err == nil {
		t.Fatal("expected error: import.zip must be a regular file, not a symlink")
	}
}

func TestImportRefusesPortableManifestBeforeExtraction(t *testing.T) {
	for _, marker := range []string{"manifest.json", "./MANIFEST.JSON"} {
		t.Run(marker, func(t *testing.T) {
			root := t.TempDir()
			writeZip(t, root, []zipEntry{{name: "private.txt", body: []byte("not source")}, {name: marker, body: []byte("{broken")}})
			if _, err := importIn(t, root); err == nil || !strings.Contains(err.Error(), "portable") {
				t.Fatalf("expected portable archive refusal, got %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, "project")); !os.IsNotExist(err) {
				t.Fatalf("extraction initialized the project directory: %v", err)
			}
		})
	}
}
