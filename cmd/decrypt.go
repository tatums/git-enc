package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var decryptCmd = &cobra.Command{
	Use:   "decrypt",
	Short: "Decrypt .secrets.enc → .secrets",
	Long: `Reads the encrypted .secrets.enc file, decrypts it with AES-256-GCM using
the master key, and writes the plaintext to .secrets (mode 0600).

The decrypted file is gitignored. If decryption fails, check that
GIT_ENC_MASTER_KEY matches the key used during encryption.`,
	Args: cobra.NoArgs,
	RunE: runDecrypt,
}

func init() {
	rootCmd.AddCommand(decryptCmd)
}

func runDecrypt(_ *cobra.Command, _ []string) error {
	root, err := getRepoRoot()
	if err != nil {
		return err
	}
	secretsPath := filepath.Join(root, getSecretsFile())
	encPath := filepath.Join(root, getSecretsEncFile())

	fileData, err := os.ReadFile(encPath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s not found — nothing to decrypt", getSecretsEncFile())
		}
		return fmt.Errorf("read %s: %w", getSecretsEncFile(), err)
	}

	key, err := getMasterKey()
	if err != nil {
		return err
	}

	plaintext, err := decryptAES256GCM(key, fileData)
	if err != nil {
		return err
	}

	// Write with restrictive permissions — this file contains secrets
	if err := atomicWrite(secretsPath, plaintext, 0600); err != nil {
		return fmt.Errorf("write %s: %w", getSecretsFile(), err)
	}

	fmt.Printf("%s %s → %s\n", cGreen("Decrypted"), getSecretsEncFile(), getSecretsFile())
	return nil
}
