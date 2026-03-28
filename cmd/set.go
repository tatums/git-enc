package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var setCmd = &cobra.Command{
	Use:   "set KEY VALUE",
	Short: "Add or update a secret in .secrets",
	Long: `Sets KEY=VALUE in the .secrets file. Creates .secrets (mode 0600) if needed.
Existing keys are updated in-place, preserving file ordering and comments.

After setting secrets, run 'dsecrets encrypt' to update .secrets.enc.`,
	Args:    cobra.ExactArgs(2),
	RunE:    runSet,
	Example: `  dsecrets set DB_PASSWORD "hunter2"
  dsecrets set API_KEY "sk-abc123"`,
}

func init() {
	rootCmd.AddCommand(setCmd)
}

func runSet(_ *cobra.Command, args []string) error {
	key, value := args[0], args[1]

	if !validKeyRe.MatchString(key) {
		return fmt.Errorf("invalid key %q — keys must match [A-Za-z_][A-Za-z0-9_]*", key)
	}

	root, err := getRepoRoot()
	if err != nil {
		return err
	}
	secretsPath := filepath.Join(root, secretsFile)

	// Create the file with restrictive permissions if it doesn't exist
	if _, err := os.Stat(secretsPath); os.IsNotExist(err) {
		if err := os.WriteFile(secretsPath, nil, 0600); err != nil {
			return fmt.Errorf("create %s: %w", secretsFile, err)
		}
	}

	env, err := LoadEnvFile(secretsPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", secretsFile, err)
	}

	_, existed := env.Get(key)
	env.Set(key, value)

	if err := atomicWrite(secretsPath, env.Marshal(), 0600); err != nil {
		return fmt.Errorf("write %s: %w", secretsFile, err)
	}

	if existed {
		fmt.Printf("Updated %s in %s\n", key, secretsFile)
	} else {
		fmt.Printf("Added %s to %s\n", key, secretsFile)
	}
	fmt.Printf("Run 'dsecrets encrypt' to update %s\n", secretsEncFile)
	return nil
}
