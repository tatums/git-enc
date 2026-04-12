package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"
)

var editCmd = &cobra.Command{
	Use:   "edit",
	Short: "Open .secrets in $EDITOR",
	Long: `Opens the .secrets file in your preferred editor ($EDITOR or $VISUAL).
Falls back to vi if neither is set. Creates the file (mode 0600) if it does not exist.
Re-encrypts .secrets.enc automatically when the editor closes.`,
	Args: cobra.NoArgs,
	RunE: runEdit,
}

func init() {
	rootCmd.AddCommand(editCmd)
}

func runEdit(_ *cobra.Command, _ []string) error {
	root, err := getRepoRoot()
	if err != nil {
		return err
	}
	secretsPath := filepath.Join(root, getSecretsFile())

	if _, err := os.Stat(secretsPath); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(secretsPath), 0755); err != nil {
			return fmt.Errorf("create %s: %w", getSecretsFile(), err)
		}
		if err := os.WriteFile(secretsPath, nil, 0600); err != nil {
			return fmt.Errorf("create %s: %w", getSecretsFile(), err)
		}
		fmt.Printf("%s %s\n", cGreen("Created"), getSecretsFile())
	}

	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = os.Getenv("VISUAL")
	}
	if editor == "" {
		editor = "vi"
	}

	cmd := exec.Command(editor, secretsPath)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("editor exited with error: %w", err)
	}

	if err := runEncrypt(nil, nil); err != nil {
		fmt.Fprintf(os.Stderr, "%s could not encrypt: %v\n", cYellow("Warning:"), err)
		fmt.Fprintf(os.Stderr, "Run 'git-enc encrypt' once GIT_ENC_MASTER_KEY is set.\n")
	}
	return nil
}
