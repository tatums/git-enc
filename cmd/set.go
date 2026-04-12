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
	Long: `Sets KEY=VALUE in the .secrets file and immediately re-encrypts .secrets.enc.
Creates .secrets (mode 0600) if needed. Existing keys are updated in-place,
preserving file ordering and comments.`,
	Args:    cobra.ExactArgs(2),
	RunE:    runSet,
	Example: `  git-enc set DB_PASSWORD "hunter2"
  git-enc set API_KEY "sk-abc123"`,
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
	secretsPath := filepath.Join(root, getSecretsFile())

	// Create the file with restrictive permissions if it doesn't exist
	if _, err := os.Stat(secretsPath); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(secretsPath), 0755); err != nil {
			return fmt.Errorf("create %s: %w", getSecretsFile(), err)
		}
		if err := os.WriteFile(secretsPath, nil, 0600); err != nil {
			return fmt.Errorf("create %s: %w", getSecretsFile(), err)
		}
	}

	env, err := LoadEnvFile(secretsPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", getSecretsFile(), err)
	}

	_, existed := env.Get(key)
	env.Set(key, value)

	if err := atomicWrite(secretsPath, env.Marshal(), 0600); err != nil {
		return fmt.Errorf("write %s: %w", getSecretsFile(), err)
	}

	if existed {
		fmt.Printf("%s %s\n", cYellow("Updated"), key)
	} else {
		fmt.Printf("%s %s\n", cGreen("Added"), key)
	}

	if err := runEncrypt(nil, nil); err != nil {
		// Master key not set yet — that's okay, warn and move on
		fmt.Fprintf(os.Stderr, "%s could not encrypt: %v\n", cYellow("Warning:"), err)
		fmt.Fprintf(os.Stderr, "Run 'git-enc encrypt' once GIT_ENC_MASTER_KEY is set.\n")
		return nil
	}
	fmt.Printf("%s %s\n", cDim("Remember to commit"), cDim(getSecretsEncFile()))
	return nil
}
