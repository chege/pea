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
}
