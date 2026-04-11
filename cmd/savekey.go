package cmd

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var saveKeyCmd = &cobra.Command{
	Use:   "save-key",
	Short: "Save GIT_ENC_MASTER_KEY to .git-enc/master.key",
	Long: `Reads GIT_ENC_MASTER_KEY from the environment and writes it to
.git-enc/master.key (gitignored) with 0600 permissions.

After saving, git-enc will use the key file automatically — no need to set
GIT_ENC_MASTER_KEY in your shell profile.

Usage:
  export GIT_ENC_MASTER_KEY=$(git-enc genkey)
  git-enc save-key`,
	Args: cobra.NoArgs,
	RunE: runSaveKey,
}

func init() {
	rootCmd.AddCommand(saveKeyCmd)
}

func runSaveKey(_ *cobra.Command, _ []string) error {
	raw := os.Getenv("GIT_ENC_MASTER_KEY")
	if raw == "" {
		return fmt.Errorf("GIT_ENC_MASTER_KEY is not set\n\nGenerate and export a key first:\n  export GIT_ENC_MASTER_KEY=$(git-enc genkey)")
	}

	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return fmt.Errorf("GIT_ENC_MASTER_KEY is not valid base64: %w", err)
	}
	if len(key) != 32 {
		return fmt.Errorf("GIT_ENC_MASTER_KEY must decode to exactly 32 bytes (got %d)", len(key))
	}

	root, err := getRepoRoot()
	if err != nil {
		return fmt.Errorf("resolve repo root: %w", err)
	}

	kf := filepath.Join(root, keyFile)
	if err := atomicWrite(kf, []byte(raw+"\n"), 0600); err != nil {
		return fmt.Errorf("write key file: %w", err)
	}

	fmt.Printf("%s %s\n", cGreen("Master key saved to"), kf)
	fmt.Println(cDim("git-enc will now use this key automatically."))
	return nil
}
