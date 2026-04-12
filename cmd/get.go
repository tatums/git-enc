package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
)

var getCmd = &cobra.Command{
	Use:   "get KEY",
	Short: "Print the value of a secret from .secrets",
	Long: `Prints the value of KEY to stdout. Suitable for shell capture:

  MY_VAR=$(git-enc get MY_KEY)

Returns a non-zero exit code if the key is not found.`,
	Args:    cobra.ExactArgs(1),
	RunE:    runGet,
	Example: "  git-enc get DB_PASSWORD",
}

func init() {
	rootCmd.AddCommand(getCmd)
}

func runGet(_ *cobra.Command, args []string) error {
	key := args[0]
	if !validKeyRe.MatchString(key) {
		return fmt.Errorf("invalid key %q — keys must match [A-Za-z_][A-Za-z0-9_]*", key)
	}

	root, err := getRepoRoot()
	if err != nil {
		return err
	}
	secretsPath := filepath.Join(root, getSecretsFile())

	env, err := LoadEnvFile(secretsPath)
	if err != nil {
		return fmt.Errorf("read %s: %w\n\nRun 'git-enc decrypt' first", getSecretsFile(), err)
	}

	value, ok := env.Get(key)
	if !ok {
		return fmt.Errorf("key %q not found in %s", key, getSecretsFile())
	}

	fmt.Println(value)
	return nil
}
