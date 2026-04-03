package cmd

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/ssh"

	"github.com/spf13/cobra"
)

var unlockCmd = &cobra.Command{
	Use:   "unlock",
	Short: "Decrypt a key slot using your local SSH key",
	Long: `Scans .git-enc/keys/ for encrypted key slots and tries to decrypt one
using your local SSH private keys (~/.ssh/id_ed25519, id_rsa, id_ecdsa).

On success, writes the master key to ~/.config/git-enc/master.key so all
git-enc commands work without setting GIT_ENC_MASTER_KEY.

Passphrase-protected keys are skipped. Load them with ssh-add first:
  ssh-add ~/.ssh/id_ed25519`,
	Args: cobra.NoArgs,
	RunE: runUnlock,
}

func init() {
	rootCmd.AddCommand(unlockCmd)
}

func runUnlock(_ *cobra.Command, _ []string) error {
	slots, err := findSlotFiles()
	if err != nil {
		return err
	}
	if len(slots) == 0 {
		return fmt.Errorf("no key slots found in .git-enc/keys/\n\nA repo owner must first run: git-enc add-key github:<your-username>")
	}

	identities := loadSSHIdentities()
	if len(identities) == 0 {
		return fmt.Errorf("no usable SSH private keys found\n\nEnsure ~/.ssh/id_ed25519 or ~/.ssh/id_rsa exists (unencrypted),\nor load your key first: ssh-add ~/.ssh/id_ed25519")
	}

	for _, slotPath := range slots {
		data, err := os.ReadFile(slotPath)
		if err != nil {
			continue
		}
		masterKey, err := tryDecryptSlot(data, identities)
		if err != nil {
			continue
		}

		encoded := base64.StdEncoding.EncodeToString(masterKey)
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
			return fmt.Errorf("write key file: %w", err)
		}

		slotName := strings.TrimSuffix(filepath.Base(slotPath), ".age")
		fmt.Printf("%s %s\n", cGreen("Unlocked using slot:"), slotName)
		fmt.Printf("%s %s\n", cGreen("Master key saved to"), keyFile)
		return nil
	}

	return fmt.Errorf("could not decrypt any key slot\n\nYour SSH key may not have a slot yet, or it may be passphrase-protected.\nLoad your key with: ssh-add ~/.ssh/id_ed25519\nOr ask a repo owner: git-enc add-key github:<your-username>")
}

func findSlotFiles() ([]string, error) {
	entries, err := os.ReadDir(slotDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", slotDir, err)
	}
	var slots []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".age") {
			slots = append(slots, filepath.Join(slotDir, e.Name()))
		}
	}
	return slots, nil
}

func loadSSHIdentities() []age.Identity {
	home, _ := userHomeDirFn()
	var identities []age.Identity
	for _, name := range []string{"id_ed25519", "id_rsa", "id_ecdsa"} {
		path := filepath.Join(home, ".ssh", name)
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		id, err := agessh.ParseIdentity(data)
		if err != nil {
			var passphraseErr *ssh.PassphraseMissingError
			if errors.As(err, &passphraseErr) {
				fmt.Fprintf(os.Stderr, cDim("[git-enc] skipping %s (passphrase-protected; run: ssh-add %s)\n"), path, path)
			}
			continue
		}
		identities = append(identities, id)
	}
	return identities
}

func tryDecryptSlot(data []byte, identities []age.Identity) ([]byte, error) {
	r, err := age.Decrypt(bytes.NewReader(data), identities...)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}
