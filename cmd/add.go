package cmd

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"pea/internal/app"

	"github.com/spf13/cobra"
)

func addAddCommand(root *cobra.Command) {
	cmd := &cobra.Command{
		Use:   "add [name] [file]",
		Short: "add a new entry by name, from editor, stdin, or a file",
		Args:  cobra.RangeArgs(0, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return runAddInteractive(cmd)
			}
			return runAddNamed(cmd, args)
		},
	}
	root.AddCommand(cmd)
}

func runAddInteractive(cmd *cobra.Command) error {
	store, err := app.EnsureStore()
	if err != nil {
		return err
	}

	data, err := editTemporaryContent(cmd, store, app.DefaultExt, nil)
	if err != nil {
		return err
	}

	// Ask for name
	fmt.Fprintf(cmd.OutOrStdout(), "Enter name: ")

	reader := bufio.NewReader(cmd.InOrStdin())
	nameInput, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed to read name: %w", err)
	}

	name := strings.TrimSpace(nameInput)
	if name == "" {
		return fmt.Errorf("add aborted: empty name")
	}

	return saveEntry(cmd, store, name, bytes.NewReader(data))
}

func runAddNamed(cmd *cobra.Command, args []string) error {
	store, err := app.EnsureStore()
	if err != nil {
		return err
	}

	name, err := app.NormalizeName(args[0])
	if err != nil {
		return err
	}

	path, _, err := app.TargetEntryPath(store, name)
	if err != nil {
		return err
	}

	var src io.Reader

	if len(args) > 1 {
		f, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		src = f
	} else {
		if isInputFromPipe() {
			src = bufio.NewReader(cmd.InOrStdin())
		} else {
			existedBefore := app.FileExists(path)
			var original []byte
			if existedBefore {
				original, err = os.ReadFile(path)
				if err != nil {
					return err
				}
			}

			data, err := editTemporaryContent(cmd, store, filepath.Ext(path), original)
			if err != nil {
				return err
			}

			if existedBefore && bytes.Equal(data, original) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\n", name)
				return nil
			}

			src = bytes.NewReader(data)
		}
	}

	return saveEntry(cmd, store, name, src)
}

func editTemporaryContent(cmd *cobra.Command, store, ext string, seed []byte) ([]byte, error) {
	tmpFile, err := os.CreateTemp(store, ".pea-add-*"+ext)
	if err != nil {
		return nil, fmt.Errorf("failed to create temporary entry: %w", err)
	}

	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if len(seed) > 0 {
		if _, err := tmpFile.Write(seed); err != nil {
			_ = tmpFile.Close()
			return nil, fmt.Errorf("failed to seed temporary entry: %w", err)
		}
	}
	if err := tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("failed to close temporary entry: %w", err)
	}

	if err := openEditor(cmd, tmpPath); err != nil {
		return nil, err
	}

	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read temporary entry: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("add failed: empty content")
	}

	return data, nil
}

func saveEntry(cmd *cobra.Command, store, name string, src io.Reader) error {
	path, ext, err := app.TargetEntryPath(store, name)
	if err != nil {
		return err
	}

	existedBefore := app.FileExists(path)
	data, err := io.ReadAll(src)
	if err != nil {
		return err
	}

	if len(bytes.TrimSpace(data)) == 0 {
		if !existedBefore {
			_ = os.Remove(path)
		}
		return fmt.Errorf("add failed: empty content")
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}

	// git add + commit (best-effort)
	commitMsg := "feat: add " + name + ext
	app.GitAddAndCommit(store, []string{name + ext}, commitMsg, cmd.ErrOrStderr())

	fmt.Fprintf(cmd.OutOrStdout(), "%s\n", name)

	return nil
}
