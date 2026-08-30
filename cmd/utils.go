package cmd

import (
	"os"
	"os/exec"

	"pea/internal/app"

	"github.com/spf13/cobra"
)

func openEditor(cmd *cobra.Command, path string) error {
	editor, err := app.ResolveEditor()
	if err != nil {
		return err
	}

	args := append(append([]string{}, editor.Args...), path)
	c := exec.Command(editor.Executable, args...)
	c.Stdin = os.Stdin
	c.Stdout = cmd.OutOrStdout()
	c.Stderr = cmd.ErrOrStderr()

	return c.Run()
}

func isTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func isInputFromPipe() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) == 0
}
