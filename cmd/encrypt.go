package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var encryptCmd = &cobra.Command{
	Use:   "encrypt",
	Short: "Encrypt .secrets → .secrets.enc",
	Long: `Reads the plaintext .secrets file, encrypts it with AES-256-GCM using
the master key, and writes the result to .secrets.enc.

The encrypted file is safe to commit to git. The master key is never stored
in the file — you need it to decrypt.`,
	Args: cobra.NoArgs,
	RunE: runEncrypt,
}

func init() {
	rootCmd.AddCommand(encryptCmd)
}

func runEncrypt(_ *cobra.Command, _ []string) error {
	root, err := getRepoRoot()
	if err != nil {
		return err
	}
	secretsPath := filepath.Join(root, getSecretsFile())
	encPath := filepath.Join(root, getSecretsEncFile())

	plaintext, err := os.ReadFile(secretsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s not found\n\nCreate it with:\n  git-enc set KEY value\n  git-enc edit", getSecretsFile())
		}
		return fmt.Errorf("read %s: %w", getSecretsFile(), err)
	}

	key, err := getMasterKey()
	if err != nil {
		return err
	}

	encrypted, err := encryptAES256GCM(key, plaintext)
	if err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}

	if err := atomicWrite(encPath, encrypted, 0644); err != nil {
		return fmt.Errorf("write %s: %w", getSecretsEncFile(), err)
	}

	fmt.Printf("%s %s → %s\n", cGreen("Encrypted"), getSecretsFile(), getSecretsEncFile())
	return nil
}
