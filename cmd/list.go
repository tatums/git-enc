package cmd

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:     "list",
	Short:   "List all secret key names in .secrets",
	Long:    `Prints the names of all keys in .secrets. Values are never printed.`,
	Args:    cobra.NoArgs,
	RunE:    runList,
	Aliases: []string{"ls"},
}

func init() {
	rootCmd.AddCommand(listCmd)
}

func runList(_ *cobra.Command, _ []string) error {
	root, err := getRepoRoot()
	if err != nil {
		return err
	}
	secretsPath := filepath.Join(root, getSecretsFile())

	env, err := LoadEnvFile(secretsPath)
	if err != nil {
		return fmt.Errorf("read %s: %w\n\nRun 'git-enc decrypt' first", getSecretsFile(), err)
	}

	keys := env.Keys()
	if len(keys) == 0 {
		fmt.Println(cDim("(no secrets found)"))
		return nil
	}
	for _, k := range keys {
		fmt.Println(k)
	}
	return nil
}
