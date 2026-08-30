package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditModifiesFileAndCommits(t *testing.T) {
	bin, home, store, env := setupEditEntry(t, "my_entry", "original content")
	editor := writeEditEditor(t, home, `printf '\nappended\n' >> "$1"`)
	before := editCommitCount(t, store)

	out, err := runEditCommand(bin, env, editor, "my_entry")
	if err != nil {
		t.Fatalf("edit failed: %v\n%s", err, out)
	}

	content := readEditEntry(t, filepath.Join(store, "my_entry.md"))
	if content != "original content\nappended\n" {
		t.Fatalf("content = %q, want edited content", content)
	}
	if after := editCommitCount(t, store); after != before+1 {
		t.Fatalf("commit count = %d, want %d", after, before+1)
	}
}

func TestEditNoChangeNoCommit(t *testing.T) {
	bin, home, store, env := setupEditEntry(t, "fixed_entry", "static content")
	editor := writeEditEditor(t, home, "exit 0")
	before := editCommitCount(t, store)

	out, err := runEditCommand(bin, env, editor, "fixed_entry")
	if err != nil {
		t.Fatalf("edit failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "no changes") {
		t.Fatalf("output = %q, want no changes", out)
	}
	if after := editCommitCount(t, store); after != before {
		t.Fatalf("commit count = %d, want %d", after, before)
	}
	if got := readEditEntry(t, filepath.Join(store, "fixed_entry.md")); got != "static content" {
		t.Fatalf("content = %q, want original content", got)
	}
}

func TestEditEmptyResultPreservesOriginal(t *testing.T) {
	bin, home, store, env := setupEditEntry(t, "empty_result", "keep every byte\n")
	editor := writeEditEditor(t, home, `: > "$1"`)
	before := editCommitCount(t, store)

	out, err := runEditCommand(bin, env, editor, "empty_result")
	if err == nil || !strings.Contains(string(out), "edit aborted: empty content") {
		t.Fatalf("edit error = %v, output = %q; want empty-content failure", err, out)
	}
	if got := readEditEntry(t, filepath.Join(store, "empty_result.md")); got != "keep every byte\n" {
		t.Fatalf("content = %q, want original content", got)
	}
	if after := editCommitCount(t, store); after != before {
		t.Fatalf("commit count = %d, want %d", after, before)
	}
}

func TestEditLaunchFailurePreservesOriginal(t *testing.T) {
	bin, _, store, env := setupEditEntry(t, "failed_edit", "untouched")
	before := editCommitCount(t, store)

	if out, err := runEditCommand(bin, env, "definitely-not-an-installed-editor", "failed_edit"); err == nil {
		t.Fatalf("edit succeeded, output = %q; want editor failure", out)
	}
	if got := readEditEntry(t, filepath.Join(store, "failed_edit.md")); got != "untouched" {
		t.Fatalf("content = %q, want original content", got)
	}
	if after := editCommitCount(t, store); after != before {
		t.Fatalf("commit count = %d, want %d", after, before)
	}
}

func TestEditPreservesLegacyTxtEntry(t *testing.T) {
	bin, home, store, env := setupEditEntry(t, "legacy", "legacy content")
	mdPath := filepath.Join(store, "legacy.md")
	txtPath := filepath.Join(store, "legacy.txt")
	if err := os.Rename(mdPath, txtPath); err != nil {
		t.Fatal(err)
	}
	commitEditFixture(t, store, "use legacy extension")
	editor := writeEditEditor(t, home, `printf '\nupdated' >> "$1"`)

	if out, err := runEditCommand(bin, env, editor, "legacy"); err != nil {
		t.Fatalf("edit failed: %v\n%s", err, out)
	}
	if got := readEditEntry(t, txtPath); got != "legacy content\nupdated" {
		t.Fatalf("content = %q, want edited legacy content", got)
	}
	if _, err := os.Stat(mdPath); !os.IsNotExist(err) {
		t.Fatalf("legacy edit created markdown entry: %v", err)
	}
}

func TestEditRetainsFrontMatter(t *testing.T) {
	const original = "---\ndescription: retained\n---\nbody\n"

	bin, home, store, env := setupEditEntry(t, "front_matter", original)
	editor := writeEditEditor(t, home, `printf 'more\n' >> "$1"`)

	if out, err := runEditCommand(bin, env, editor, "front_matter"); err != nil {
		t.Fatalf("edit failed: %v\n%s", err, out)
	}
	if got := readEditEntry(t, filepath.Join(store, "front_matter.md")); got != original+"more\n" {
		t.Fatalf("content = %q, want front matter and edited body", got)
	}
}

func setupEditEntry(t *testing.T, name, content string) (bin, home, store string, env []string) {
	t.Helper()

	bin = buildBinary(t)
	home = t.TempDir()
	store = filepath.Join(home, ".pea", "prompts")
	env = append(os.Environ(), "HOME="+home)

	cmd := exec.Command(bin, "add", name)
	cmd.Env = env
	cmd.Stdin = strings.NewReader(content)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("setup add failed: %v\n%s", err, out)
	}
	return bin, home, store, env
}

func writeEditEditor(t *testing.T, home, body string) string {
	t.Helper()

	path := filepath.Join(home, "edit-editor.sh")
	script := fmt.Sprintf("#!/bin/sh\nset -eu\n%s\n", body)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func runEditCommand(bin string, env []string, editor, name string) ([]byte, error) {
	cmd := exec.Command(bin, "edit", name)
	cmd.Env = append(env, "PEA_EDITOR="+editor)
	return cmd.CombinedOutput()
}

func readEditEntry(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func editCommitCount(t *testing.T, store string) int {
	t.Helper()

	cmd := exec.Command("git", "rev-list", "--count", "HEAD")
	cmd.Dir = store
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("count commits: %v\n%s", err, out)
	}
	var count int
	if _, err := fmt.Sscanf(string(out), "%d", &count); err != nil {
		t.Fatalf("parse commit count %q: %v", out, err)
	}
	return count
}

func commitEditFixture(t *testing.T, store, message string) {
	t.Helper()

	cmd := exec.Command("git", "add", "-A")
	cmd.Dir = store
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add fixture: %v\n%s", err, out)
	}
	cmd = exec.Command("git", "commit", "-m", message)
	cmd.Dir = store
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git commit fixture: %v\n%s", err, out)
	}
}
