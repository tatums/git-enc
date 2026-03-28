package cmd

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var genKeyCmd = &cobra.Command{
	Use:   "genkey",
	Short: "Generate a new random master key",
	Long: `Generates a cryptographically secure 256-bit (32-byte) key encoded as base64.

The key is printed to stdout so it can be captured:
  export SECRETS_MASTER_KEY=$(dsecrets genkey)

Store this key securely — anyone with it can decrypt your secrets.
Add it to your shell profile, CI/CD secrets, or a Docker Swarm secret.`,
	Args:    cobra.NoArgs,
	RunE:    runGenKey,
	Example: "  export SECRETS_MASTER_KEY=$(dsecrets genkey)",
}

func init() {
	rootCmd.AddCommand(genKeyCmd)
}

func runGenKey(_ *cobra.Command, _ []string) error {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return fmt.Errorf("generate random key: %w", err)
	}
	fmt.Println(base64.StdEncoding.EncodeToString(key))
	fmt.Fprintln(os.Stderr, "Store this key securely. Example:")
	fmt.Fprintln(os.Stderr, `  export SECRETS_MASTER_KEY="<above key>"`)
	return nil
}
