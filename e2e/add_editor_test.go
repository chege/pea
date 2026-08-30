package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddOpensEditorWhenNoStdin(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()
	store := filepath.Join(home, "prompts")
	editor := filepath.Join(home, "editor.sh")
	script := "#!/bin/sh\nset -eu\nprintf 'edited\\n' > \"$1\"\n"
	if err := os.WriteFile(editor, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "add", "edited_entry")
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"PEA_STORE="+store,
		"PEA_EDITOR=",
		"VISUAL=",
		"EDITOR="+editor,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("add via editor failed: %v\n%s", err, out)
	}

	content, err := os.ReadFile(filepath.Join(store, "edited_entry.md"))
	if err != nil {
		t.Fatalf("missing entry: %v", err)
	}
	if got, want := string(content), "edited\n"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestAddEditorSupportsQuotedArguments(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()
	store := filepath.Join(home, "prompts")
	editorDir := filepath.Join(home, "editor tools")
	if err := os.MkdirAll(editorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	editor := filepath.Join(editorDir, "fake editor")
	script := `#!/bin/sh
set -eu
[ "$1" = "--content" ]
[ "$2" = "argument value" ]
sleep 0.1
printf 'edited with arguments\n' > "$3"
`
	if err := os.WriteFile(editor, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "add", "editor_args")
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"PEA_STORE="+store,
		`PEA_EDITOR="`+editor+`" --content "argument value"`,
		"VISUAL=",
		"EDITOR=",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("add via editor failed: %v\n%s", err, out)
	}

	content, err := os.ReadFile(filepath.Join(store, "editor_args.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(content), "edited with arguments\n"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestAddMissingConfiguredEditorDoesNotFallThrough(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()
	store := filepath.Join(home, "prompts")
	fallback := filepath.Join(home, "fallback-editor")
	if err := os.WriteFile(fallback, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bin, "add", "missing_editor")
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"PEA_STORE="+store,
		"PEA_EDITOR=definitely-not-an-installed-editor",
		"VISUAL="+fallback,
		"EDITOR="+fallback,
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("add succeeded, want failure\n%s", out)
	}
	message := string(out)
	if !strings.Contains(message, `"definitely-not-an-installed-editor" from PEA_EDITOR`) ||
		!strings.Contains(message, `executable "definitely-not-an-installed-editor" was not found`) {
		t.Fatalf("error = %q, want missing command and PEA_EDITOR source", message)
	}
	if _, err := os.Stat(filepath.Join(store, "missing_editor.md")); !os.IsNotExist(err) {
		t.Fatalf("destination exists after editor launch failure: %v", err)
	}
	assertNoAddTempFiles(t, store)
}

func TestAddEditorEmptyOutputLeavesStoreUnchanged(t *testing.T) {
	bin := buildBinary(t)

	t.Run("new entry is not created", func(t *testing.T) {
		home := t.TempDir()
		store := filepath.Join(home, "prompts")
		editor := writeAddEditor(t, home, "#!/bin/sh\nset -eu\n: > \"$1\"\n")

		out, err := runEditorAdd(bin, home, store, editor, "empty_new", "")
		if err == nil {
			t.Fatalf("add succeeded, want failure\n%s", out)
		}
		if !strings.Contains(string(out), "empty content") {
			t.Fatalf("error = %q, want empty content", out)
		}
		if _, err := os.Stat(filepath.Join(store, "empty_new.md")); !os.IsNotExist(err) {
			t.Fatalf("destination exists after empty edit: %v", err)
		}
		assertNoAddTempFiles(t, store)
	})

	t.Run("existing entry is preserved", func(t *testing.T) {
		home := t.TempDir()
		store := filepath.Join(home, "prompts")
		addEntryFromStdin(t, bin, home, store, "existing", "original\n")
		editor := writeAddEditor(t, home, "#!/bin/sh\nset -eu\n: > \"$1\"\n")

		out, err := runEditorAdd(bin, home, store, editor, "existing", "")
		if err == nil {
			t.Fatalf("add succeeded, want failure\n%s", out)
		}
		content, readErr := os.ReadFile(filepath.Join(store, "existing.md"))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if got, want := string(content), "original\n"; got != want {
			t.Fatalf("content = %q, want %q", got, want)
		}
		assertNoAddTempFiles(t, store)
	})
}

func TestAddEditorCommitsSuccessfulAddition(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()
	store := filepath.Join(home, "prompts")
	editor := writeAddEditor(t, home, "#!/bin/sh\nset -eu\nprintf 'committed\\n' > \"$1\"\n")

	out, err := runEditorAdd(bin, home, store, editor, "committed_entry", "")
	if err != nil {
		t.Fatalf("add failed: %v\n%s", err, out)
	}

	log := gitOutput(t, store, "log", "-1", "--format=%s")
	if got, want := strings.TrimSpace(log), "feat: add committed_entry.md"; got != want {
		t.Fatalf("commit subject = %q, want %q", got, want)
	}
	assertNoAddTempFiles(t, store)
}

func TestAddEditorUnchangedExistingEntryDoesNotCommit(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()
	store := filepath.Join(home, "prompts")
	addEntryFromStdin(t, bin, home, store, "unchanged", "same\n")
	before := strings.TrimSpace(gitOutput(t, store, "rev-list", "--count", "HEAD"))
	editor := writeAddEditor(t, home, "#!/bin/sh\nset -eu\nexit 0\n")

	out, err := runEditorAdd(bin, home, store, editor, "unchanged", "")
	if err != nil {
		t.Fatalf("add failed: %v\n%s", err, out)
	}
	after := strings.TrimSpace(gitOutput(t, store, "rev-list", "--count", "HEAD"))
	if after != before {
		t.Fatalf("commit count changed from %s to %s", before, after)
	}
}

func TestUnnamedAddUsesTemporaryFileInStoreWithSpaces(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()
	store := filepath.Join(home, "store with spaces")
	editorDir := filepath.Join(home, "editor tools")
	if err := os.MkdirAll(editorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	editor := writeAddEditor(t, editorDir, "#!/bin/sh\nset -eu\nprintf 'unnamed content\\n' > \"$1\"\n")

	out, err := runEditorAdd(bin, home, store, editor, "", "unnamed_entry\n")
	if err != nil {
		t.Fatalf("unnamed add failed: %v\n%s", err, out)
	}
	content, err := os.ReadFile(filepath.Join(store, "unnamed_entry.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(content), "unnamed content\n"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
	assertNoAddTempFiles(t, store)
}

func TestAddEditorPreservesLegacyExtension(t *testing.T) {
	bin := buildBinary(t)
	home := t.TempDir()
	store := filepath.Join(home, "prompts")
	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "legacy.txt"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	editor := writeAddEditor(t, home, "#!/bin/sh\nset -eu\nprintf 'updated\\n' >> \"$1\"\n")

	out, err := runEditorAdd(bin, home, store, editor, "legacy", "")
	if err != nil {
		t.Fatalf("add failed: %v\n%s", err, out)
	}
	content, err := os.ReadFile(filepath.Join(store, "legacy.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(content), "old\nupdated\n"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(store, "legacy.md")); !os.IsNotExist(err) {
		t.Fatalf("unexpected markdown destination: %v", err)
	}
}

func writeAddEditor(t *testing.T, dir, script string) string {
	t.Helper()
	editor := filepath.Join(dir, "add-editor")
	if err := os.WriteFile(editor, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return editor
}

func runEditorAdd(bin, home, store, editor, name, stdin string) ([]byte, error) {
	args := []string{"add"}
	if name != "" {
		args = append(args, name)
	}
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"PEA_STORE="+store,
		`PEA_EDITOR="`+editor+`"`,
		"VISUAL=",
		"EDITOR=",
	)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	return cmd.CombinedOutput()
}

func addEntryFromStdin(t *testing.T, bin, home, store, name, content string) {
	t.Helper()
	cmd := exec.Command(bin, "add", name)
	cmd.Env = append(os.Environ(), "HOME="+home, "PEA_STORE="+store)
	cmd.Stdin = strings.NewReader(content)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("seed add failed: %v\n%s", err, out)
	}
}

func gitOutput(t *testing.T, store string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = store
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return string(out)
}

func assertNoAddTempFiles(t *testing.T, store string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(store, ".pea-add-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary add files remain: %v", matches)
	}
}
