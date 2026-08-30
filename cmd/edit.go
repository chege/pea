package cmd

import (
	"bytes"
	"fmt"
	"os"

	"pea/internal/app"

	"github.com/spf13/cobra"
)

func addEditCommand(root *cobra.Command) {
	cmd := &cobra.Command{
		Use:   "edit [name]",
		Short: "edit a snippet in $EDITOR",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEdit(cmd, args[0])
		},
	}
	root.AddCommand(cmd)
}

func runEdit(cmd *cobra.Command, nameRaw string) error {
	store, err := app.EnsureStore()
	if err != nil {
		return err
	}

	name, err := app.NormalizeName(nameRaw)
	if err != nil {
		return err
	}

	path, ext, err := app.ExistingEntryPath(store, name)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("entry not found: %s", name)
		}
		return err
	}

	// Read original content
	originalContent, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read entry: %w", err)
	}

	tmpFile, err := os.CreateTemp(store, ".pea-edit-*"+ext)
	if err != nil {
		return fmt.Errorf("failed to create temporary edit file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.Write(originalContent); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to prepare temporary edit file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to prepare temporary edit file: %w", err)
	}

	if err := openEditor(cmd, tmpPath); err != nil {
		return err
	}

	newContent, err := os.ReadFile(tmpPath)
	if err != nil {
		return fmt.Errorf("failed to read entry after edit: %w", err)
	}

	if bytes.Equal(originalContent, newContent) {
		fmt.Fprintln(cmd.OutOrStdout(), "no changes")
		return nil
	}

	if len(bytes.TrimSpace(newContent)) == 0 {
		return fmt.Errorf("edit aborted: empty content")
	}

	if err := os.WriteFile(path, newContent, 0o644); err != nil {
		return fmt.Errorf("failed to save edited entry: %w", err)
	}
	_ = os.Remove(tmpPath)

	commitMsg := "feat: edit " + name + ext
	app.GitAddAndCommit(store, []string{name + ext}, commitMsg, cmd.ErrOrStderr())

	fmt.Fprintf(cmd.OutOrStdout(), "%s\n", name)

	return nil
}
