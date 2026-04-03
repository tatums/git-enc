package cmd

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var removeKeyRotate bool

var removeKeyCmd = &cobra.Command{
	Use:   "remove-key <name>",
	Short: "Remove a developer's key slot",
	Long: `Removes a developer's encrypted key slot from .git-enc/keys/.

WARNING: This alone does not revoke access — the removed developer still knows
the master key. Use --rotate to generate a new master key, re-encrypt .secrets.enc,
and remove all slots (requiring each developer to be re-added).

  git-enc remove-key charlie --rotate`,
	Args:    cobra.ExactArgs(1),
	RunE:    runRemoveKey,
	Example: "  git-enc remove-key charlie --rotate",
}

func init() {
	removeKeyCmd.Flags().BoolVar(&removeKeyRotate, "rotate", false, "generate a new master key and remove all slots")
	rootCmd.AddCommand(removeKeyCmd)
}

func runRemoveKey(_ *cobra.Command, args []string) error {
	name := strings.TrimSuffix(args[0], ".age")
	slotPath := filepath.Join(slotDir, name+".age")

	if _, err := os.Stat(slotPath); os.IsNotExist(err) {
		return fmt.Errorf("no key slot found for %q (looked at %s)", name, slotPath)
	}

	if !removeKeyRotate {
		if err := os.Remove(slotPath); err != nil {
			return fmt.Errorf("remove slot: %w", err)
		}
		fmt.Printf("%s %s\n", cGreen("Removed slot:"), slotPath)
		fmt.Println()
		fmt.Printf("%s Key rotation is required to fully revoke access.\n", cYellow("WARNING:"))
		fmt.Println("  The removed developer still knows the old master key.")
		fmt.Printf("  Run: %s\n", cCyan(fmt.Sprintf("git-enc remove-key %s --rotate", name)))
		return nil
	}

	// --rotate: generate new key, re-encrypt .secrets.enc, remove all slots
	root, err := getRepoRoot()
	if err != nil {
		return err
	}

	// Decrypt .secrets with old key first (ensures .secrets is up to date)
	oldKey, err := getMasterKey()
	if err != nil {
		return fmt.Errorf("need current master key to rotate: %w", err)
	}

	encPath := filepath.Join(root, secretsEncFile)
	secretsPath := filepath.Join(root, secretsFile)

	encData, err := os.ReadFile(encPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", secretsEncFile, err)
	}
	plaintext, err := decryptAES256GCM(oldKey, encData)
	if err != nil {
		return fmt.Errorf("decrypt with current key: %w", err)
	}

	// Generate new master key
	newKey, err := generateRawKey()
	if err != nil {
		return err
	}

	// Re-encrypt with new key
	encrypted, err := encryptAES256GCM(newKey, plaintext)
	if err != nil {
		return fmt.Errorf("re-encrypt with new key: %w", err)
	}
	if err := atomicWrite(encPath, encrypted, 0644); err != nil {
		return fmt.Errorf("write %s: %w", secretsEncFile, err)
	}

	// Also re-write .secrets if it exists
	if _, err := os.Stat(secretsPath); err == nil {
		if err := atomicWrite(secretsPath, plaintext, 0600); err != nil {
			return fmt.Errorf("write %s: %w", secretsFile, err)
		}
	}

	// Save new key to key file
	encoded := base64.StdEncoding.EncodeToString(newKey)
	home, err := userHomeDirFn()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}
	dir := filepath.Join(home, ".config", "git-enc")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	keyFile := filepath.Join(dir, "master.key")
	if err := atomicWrite(keyFile, []byte(encoded+"\n"), 0600); err != nil {
		return fmt.Errorf("save new key file: %w", err)
	}

	// Remove all slot files (they all encrypt the old key)
	slots, _ := findSlotFiles()
	for _, sp := range slots {
		os.Remove(sp)
	}

	fmt.Printf("%s %s\n", cGreen("Removed slot:"), slotPath)
	fmt.Printf("%s Rotated master key — removed %d slot(s) (all encrypted the old key).\n", cGreen("Rotated:"), len(slots))
	fmt.Println()
	fmt.Println(cBold("Next steps:"))
	fmt.Println("  1. Re-add each developer (except the removed one):")
	fmt.Println("  " + cCyan("   git-enc add-key github:<username>"))
	fmt.Println("  2. Update CI/CD secrets with the new master key:")
	fmt.Printf("  "+cCyan("   GIT_ENC_MASTER_KEY=%s\n"), encoded)
	fmt.Println("  3. Stage and commit:")
	fmt.Println("  " + cCyan("   git add .git-enc/ && git commit -m 'revoke access and rotate key'"))
	return nil
}
