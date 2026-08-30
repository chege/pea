package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveEditorParsesQuotedArguments(t *testing.T) {
	editor := writeExecutable(t, "editor with spaces")

	command, err := resolveEditor(`"`+editor+`" --wait "profile name"`, EditorSourcePEAEditor)
	if err != nil {
		t.Fatal(err)
	}

	if command.Executable != editor {
		t.Fatalf("Executable = %q, want %q", command.Executable, editor)
	}
	if got, want := strings.Join(command.Args, "|"), "--wait|profile name"; got != want {
		t.Fatalf("Args = %q, want %q", got, want)
	}
	if command.Source != EditorSourcePEAEditor {
		t.Fatalf("Source = %q, want %q", command.Source, EditorSourcePEAEditor)
	}
}

func TestResolveEditorUsesStrictPrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PEA_EDITOR", "missing-pea-editor")
	t.Setenv("VISUAL", writeExecutable(t, "visual"))
	t.Setenv("EDITOR", writeExecutable(t, "editor"))
	writeConfig(t, home, `editor = "`+writeExecutable(t, "config")+`"`)

	_, err := ResolveEditor()
	if err == nil {
		t.Fatal("ResolveEditor() succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"missing-pea-editor" from PEA_EDITOR`) {
		t.Fatalf("error = %q, want missing command and PEA_EDITOR source", err)
	}
}

func TestResolveEditorDoesNotReadLowerPrecedenceMalformedConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PEA_EDITOR", writeExecutable(t, "pea"))
	writeConfig(t, home, `editor = "unterminated`)

	command, err := ResolveEditor()
	if err != nil {
		t.Fatal(err)
	}
	if command.Source != EditorSourcePEAEditor {
		t.Fatalf("Source = %q, want %q", command.Source, EditorSourcePEAEditor)
	}
}

func TestResolveEditorPrecedenceAndSources(t *testing.T) {
	tests := []struct {
		name       string
		peaEditor  string
		config     string
		visual     string
		editor     string
		wantSource EditorSource
	}{
		{"PEA_EDITOR", "pea", "config", "visual", "editor", EditorSourcePEAEditor},
		{"config", "", "config", "visual", "editor", EditorSourceConfig},
		{"VISUAL", "", "", "visual", "editor", EditorSourceVisual},
		{"EDITOR", "", "", "", "editor", EditorSourceEditor},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			binDir := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("PATH", binDir)
			t.Setenv("PEA_EDITOR", executableSetting(t, binDir, tt.peaEditor))
			t.Setenv("VISUAL", executableSetting(t, binDir, tt.visual))
			t.Setenv("EDITOR", executableSetting(t, binDir, tt.editor))
			if tt.config != "" {
				writeConfig(t, home, `editor = "`+executableSetting(t, binDir, tt.config)+`"`)
			}

			command, err := ResolveEditor()
			if err != nil {
				t.Fatal(err)
			}
			if command.Source != tt.wantSource {
				t.Fatalf("Source = %q, want %q", command.Source, tt.wantSource)
			}
		})
	}
}

func TestResolveEditorRejectsMalformedCommand(t *testing.T) {
	_, err := resolveEditor(`editor "unterminated`, EditorSourceConfig)
	if err == nil {
		t.Fatal("resolveEditor() succeeded, want error")
	}
	if !strings.Contains(err.Error(), `invalid editor command from config editor`) {
		t.Fatalf("error = %q, want source", err)
	}
}

func TestResolveEditorReportsMissingExecutable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := resolveEditor("not-installed --wait", EditorSourceVisual)
	if err == nil {
		t.Fatal("resolveEditor() succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"not-installed --wait" from VISUAL`) ||
		!strings.Contains(err.Error(), `executable "not-installed" was not found`) {
		t.Fatalf("error = %q, want command, source, and executable", err)
	}
}

func TestResolveEditorFallsBackToVi(t *testing.T) {
	home := t.TempDir()
	binDir := t.TempDir()
	vi := filepath.Join(binDir, "vi")
	writeExecutableAt(t, vi)
	t.Setenv("HOME", home)
	t.Setenv("PATH", binDir)
	t.Setenv("PEA_EDITOR", "")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")

	command, err := ResolveEditor()
	if err != nil {
		t.Fatal(err)
	}
	if command.Executable != vi || command.Source != EditorSourceFallback {
		t.Fatalf("command = %#v, want vi fallback at %q", command, vi)
	}
}

func TestResolveEditorReportsUnavailableViFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("PEA_EDITOR", "")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")

	_, err := ResolveEditor()
	if err == nil {
		t.Fatal("ResolveEditor() succeeded, want error")
	}
	if !strings.Contains(err.Error(), `"vi" from vi fallback`) {
		t.Fatalf("error = %q, want vi fallback source", err)
	}
}

func executableSetting(t *testing.T, dir, name string) string {
	t.Helper()
	if name == "" {
		return ""
	}
	path := filepath.Join(dir, name)
	writeExecutableAt(t, path)
	return path
}

func writeExecutable(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	writeExecutableAt(t, path)
	return path
}

func writeExecutableAt(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func writeConfig(t *testing.T, home, content string) {
	t.Helper()
	base := filepath.Join(home, ".pea")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "config.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
