package main

import (
	"archive/zip"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	importMaxCompressed   = 20 << 20  // 20 MiB compressed archive
	importMaxTotalSize    = 100 << 20 // 100 MiB uncompressed total (zip bomb limit)
	importMaxFileSize     = 32 << 20  // 32 MiB per single uncompressed file
	importMaxEntries      = 10000     // max entries in archive
	importMaxPathLen      = 512
	importCompressionWarn = 100 // reject compression ratios beyond this per file
)

var errUnsafeEntry = errors.New("unsafe archive entry")

// importProject opens root/import.zip (at most 20 MiB compressed), validates
// every entry and extracts regular files and directories into a unique
// root/project/import-... folder. Extraction goes to a hidden staging folder
// first and is published atomically with a single rename; the staging tree is
// removed on any failure. Returns the basename of the published folder.
func importProject(root string) (string, error) {
	zipPath := filepath.Join(root, "import.zip")
	info, err := os.Lstat(zipPath)
	if err != nil {
		return "", fmt.Errorf("import.zip: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("import.zip is not a regular file")
	}
	if info.Size() > importMaxCompressed {
		return "", fmt.Errorf("import.zip compressed size %d exceeds limit %d", info.Size(), importMaxCompressed)
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("open import.zip: %w", err)
	}
	defer zr.Close()
	if len(zr.File) > importMaxEntries {
		return "", fmt.Errorf("too many entries: %d (max %d)", len(zr.File), importMaxEntries)
	}

	for _, entry := range zr.File {
		switch strings.ToLower(cleanImportRelPath(entry.Name)) {
		case "manifest.json":
			return "", errors.New("portable archive: use Import ZIP in Coddy instead of extracting editable sources")
		}
	}

	projectDir := filepath.Join(root, "project")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return "", fmt.Errorf("create project dir: %w", err)
	}
	staging, err := os.MkdirTemp(projectDir, ".import-staging-")
	if err != nil {
		return "", fmt.Errorf("create staging dir: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(staging)
		}
	}()

	var total uint64
	for _, f := range zr.File {
		if err := validateImportEntry(f); err != nil {
			return "", err
		}
		rel := cleanImportRelPath(f.Name)
		if rel == "" {
			continue
		}
		dst := filepath.Join(staging, filepath.FromSlash(rel))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return "", fmt.Errorf("mkdir %s: %w", rel, err)
			}
			continue
		}
		size := f.UncompressedSize64
		if size > importMaxFileSize {
			return "", fmt.Errorf("entry %s size %d exceeds per-file limit %d", rel, size, importMaxFileSize)
		}
		total += size
		if total > importMaxTotalSize {
			return "", fmt.Errorf("archive uncompressed size exceeds limit %d (zip bomb protection)", importMaxTotalSize)
		}
		if err := extractImportFile(f, dst); err != nil {
			return "", err
		}
	}

	base := uniqueImportName()
	final := filepath.Join(projectDir, base)
	if err := os.Rename(staging, final); err != nil {
		return "", fmt.Errorf("publish import: %w", err)
	}
	ok = true
	return base, nil
}

// uniqueImportName returns an import-... basename unique enough to never
// collide inside root/project.
func uniqueImportName() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return "import-" + time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b[:])
}

// cleanImportRelPath normalizes an already strictly validated archive entry
// name and returns the slash-separated relative path, or "" for entries that
// must be skipped silently (hidden files, project config).
func cleanImportRelPath(name string) string {
	rel, err := strictImportPath(name)
	if err != nil {
		return ""
	}
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		if excludedImportComponent(p) {
			return ""
		}
	}
	return rel
}

// strictImportPath enforces a relative, normalized, UTF-8 slash path without
// traversal, absolute roots, drive letters or control characters.
func strictImportPath(name string) (string, error) {
	if name == "" || len(name) > importMaxPathLen {
		return "", fmt.Errorf("%w: bad path length %q", errUnsafeEntry, name)
	}
	if !utf8.ValidString(name) {
		return "", fmt.Errorf("%w: non-UTF-8 path", errUnsafeEntry)
	}
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) {
		return "", fmt.Errorf("%w: absolute path %q", errUnsafeEntry, name)
	}
	if strings.ContainsAny(name, "\x00") {
		return "", fmt.Errorf("%w: NUL in path", errUnsafeEntry)
	}
	if len(name) >= 2 && name[1] == ':' {
		return "", fmt.Errorf("%w: windows drive path %q", errUnsafeEntry, name)
	}
	norm := strings.ReplaceAll(name, `\`, "/")
	parts := strings.Split(norm, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		switch p {
		case "", ".":
			continue
		case "..":
			return "", fmt.Errorf("%w: traversal in %q", errUnsafeEntry, name)
		}
		for _, r := range p {
			if r < 0x20 || r == 0x7f {
				return "", fmt.Errorf("%w: control character in %q", errUnsafeEntry, name)
			}
		}
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		return "", fmt.Errorf("%w: empty path %q", errUnsafeEntry, name)
	}
	return strings.Join(clean, "/"), nil
}

// excludedImportComponent reports hidden files and directories (dot names)
// plus agent and tooling configuration that must never ship inside an
// imported project.
func excludedImportComponent(p string) bool {
	if strings.HasPrefix(p, ".") {
		return true // .git .coddy .agents .claude .env .idea and any other dotfile
	}
	switch strings.ToLower(p) {
	case "agents.md", "claude.md", "agent.md":
		return true
	case "node_modules", "__macosx":
		return true
	}
	return false
}

// validateImportEntry rejects symlinks, device nodes and anything that is not
// a regular file or directory, then validates the path. Returns nil for
// entries that are skipped silently by design.
func validateImportEntry(f *zip.File) error {
	mode := f.FileInfo().Mode()
	if mode&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: symlink %q", errUnsafeEntry, f.Name)
	}
	if !mode.IsDir() && !mode.IsRegular() {
		return fmt.Errorf("%w: non-regular entry %q", errUnsafeEntry, f.Name)
	}
	if _, err := strictImportPath(f.Name); err != nil {
		return err
	}
	// Compression ratio sanity check for stored bomb-like entries.
	if f.CompressedSize64 > 0 && f.UncompressedSize64 > 0 {
		ratio := f.UncompressedSize64 / f.CompressedSize64
		if ratio > importCompressionWarn && f.UncompressedSize64 > 1<<20 {
			return fmt.Errorf("%w: suspicious compression ratio %d for %q", errUnsafeEntry, ratio, f.Name)
		}
	}
	return nil
}

// extractImportFile writes one regular file entry into dst with a size cap
// enforced while streaming, so a lying header cannot expand without bound.
func extractImportFile(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("open entry %s: %w", f.Name, err)
	}
	defer rc.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("mkdir for %s: %w", f.Name, err)
	}
	perm := f.FileInfo().Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	w, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return fmt.Errorf("create %s: %w", f.Name, err)
	}
	limited := io.LimitReader(rc, importMaxFileSize+1)
	n, copyErr := io.Copy(w, limited)
	closeErr := w.Close()
	if copyErr != nil {
		return fmt.Errorf("extract %s: %w", f.Name, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", f.Name, closeErr)
	}
	if n > importMaxFileSize {
		return fmt.Errorf("entry %s exceeds per-file limit while streaming", f.Name)
	}
	return nil
}
