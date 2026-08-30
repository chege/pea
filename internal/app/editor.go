package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/google/shlex"
)

type EditorSource string

const (
	EditorSourcePEAEditor EditorSource = "PEA_EDITOR"
	EditorSourceConfig    EditorSource = "config editor"
	EditorSourceVisual    EditorSource = "VISUAL"
	EditorSourceEditor    EditorSource = "EDITOR"
	EditorSourceFallback  EditorSource = "vi fallback"
)

type EditorCommand struct {
	Executable string
	Args       []string
	Source     EditorSource
}

func ResolveEditor() (EditorCommand, error) {
	if value := os.Getenv("PEA_EDITOR"); strings.TrimSpace(value) != "" {
		return resolveEditor(value, EditorSourcePEAEditor)
	}

	configEditor, err := configuredEditor()
	if err != nil {
		return EditorCommand{}, err
	}
	if strings.TrimSpace(configEditor) != "" {
		return resolveEditor(configEditor, EditorSourceConfig)
	}
	if value := os.Getenv("VISUAL"); strings.TrimSpace(value) != "" {
		return resolveEditor(value, EditorSourceVisual)
	}
	if value := os.Getenv("EDITOR"); strings.TrimSpace(value) != "" {
		return resolveEditor(value, EditorSourceEditor)
	}

	return resolveEditor("vi", EditorSourceFallback)
}

func resolveEditor(value string, source EditorSource) (EditorCommand, error) {
	words, err := shlex.Split(value)
	if err != nil {
		return EditorCommand{}, fmt.Errorf("invalid editor command from %s %q: %w", source, value, err)
	}
	if len(words) == 0 {
		return EditorCommand{}, fmt.Errorf("invalid editor command from %s %q: no executable specified", source, value)
	}

	executable, err := exec.LookPath(words[0])
	if err != nil {
		return EditorCommand{}, fmt.Errorf(
			"editor command %q from %s is unavailable: executable %q was not found; install it or configure PEA_EDITOR, editor, VISUAL, or EDITOR with an installed editor",
			value, source, words[0],
		)
	}

	return EditorCommand{
		Executable: executable,
		Args:       words[1:],
		Source:     source,
	}, nil
}

func configuredEditor() (string, error) {
	base, _ := DefaultPaths()
	cfgPath := filepath.Join(base, "config.toml")

	var conf Config
	if _, err := toml.DecodeFile(cfgPath, &conf); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("invalid config %s: %w", cfgPath, err)
	}
	return conf.Editor, nil
}
