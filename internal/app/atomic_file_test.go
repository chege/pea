package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteFileAtomicReplacesContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "entry.md")
	if err := os.WriteFile(path, []byte("old content"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := WriteFileAtomic(path, []byte("new content")); err != nil {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "new content"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestWriteFileAtomicCreatesWithDefaultPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix permission bits consistently")
	}

	path := filepath.Join(t.TempDir(), "entry.md")
	if err := WriteFileAtomic(path, []byte("content")); err != nil {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := info.Mode().Perm(), os.FileMode(0o644); got != want {
		t.Fatalf("permissions = %o, want %o", got, want)
	}
}

func TestWriteFileAtomicPreservesExistingPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose Unix permission bits consistently")
	}

	path := filepath.Join(t.TempDir(), "entry.md")
	if err := os.WriteFile(path, []byte("old content"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WriteFileAtomic(path, []byte("new content")); err != nil {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := info.Mode().Perm(), os.FileMode(0o600); got != want {
		t.Fatalf("permissions = %o, want %o", got, want)
	}
}

func TestWriteFileAtomicCleansUpAfterPublishFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "entry.md")
	if err := os.WriteFile(path, []byte("old content"), 0o644); err != nil {
		t.Fatal(err)
	}

	renameFailed := errors.New("rename failed")
	err := writeFileAtomic(path, []byte("new content"), func(string, string) error {
		return renameFailed
	})
	if !errors.Is(err, renameFailed) {
		t.Fatalf("writeFileAtomic() error = %v, want %v", err, renameFailed)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("destination was corrupted: %v", err)
	}
	if got, want := string(data), "old content"; got != want {
		t.Fatalf("destination content = %q, want %q", got, want)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "entry.md" {
		t.Fatalf("temporary files remain after failure: %v", entries)
	}
}
