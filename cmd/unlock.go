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
	"golang.org/x/term"

	"github.com/spf13/cobra"
)

var unlockCmd = &cobra.Command{
	Use:   "unlock",
	Short: "Decrypt a key slot using your local SSH key",
	Long: `Scans .git-enc/keys/ for encrypted key slots and tries to decrypt one
using your local SSH private keys (~/.ssh/id_ed25519, id_rsa, id_ecdsa).

On success, writes the master key to .git-enc/master.key (gitignored) so all
git-enc commands work without setting GIT_ENC_MASTER_KEY.

If your key is passphrase-protected, you will be prompted to enter it.`,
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
		return fmt.Errorf("no usable SSH private keys found\n\nEnsure ~/.ssh/id_ed25519 or ~/.ssh/id_rsa exists")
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
		root, err := getRepoRoot()
		if err != nil {
			return fmt.Errorf("resolve repo root: %w", err)
		}
		kf := filepath.Join(root, keyFile)
		if err := atomicWrite(kf, []byte(encoded+"\n"), 0600); err != nil {
			return fmt.Errorf("write key file: %w", err)
		}

		slotName := strings.TrimSuffix(filepath.Base(slotPath), ".age")
		fmt.Printf("%s %s\n", cGreen("Unlocked using slot:"), slotName)
		fmt.Printf("%s %s\n", cGreen("Master key saved to"), kf)
		return nil
	}

	return fmt.Errorf("could not decrypt any key slot\n\nYour SSH key may not have a slot yet.\nAsk a repo owner: git-enc add-key github:<your-username>")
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
		if err == nil {
			identities = append(identities, id)
			continue
		}
		var passphraseErr *ssh.PassphraseMissingError
		if !errors.As(err, &passphraseErr) {
			continue
		}
		// Key is passphrase-protected: load the public key and prompt at decrypt time.
		pubData, pubErr := os.ReadFile(path + ".pub")
		if pubErr != nil {
			fmt.Fprintf(os.Stderr, cDim("[git-enc] skipping %s (passphrase-protected; no matching .pub file found)\n"), path)
			continue
		}
		pubKey, _, _, _, pubErr := ssh.ParseAuthorizedKey(pubData)
		if pubErr != nil {
			continue
		}
		encID, encErr := agessh.NewEncryptedSSHIdentity(pubKey, data, func() ([]byte, error) {
			return readPassphrase(path)
		})
		if encErr != nil {
			continue
		}
		identities = append(identities, encID)
	}
	return identities
}

func readPassphrase(keyPath string) ([]byte, error) {
	fmt.Fprintf(os.Stderr, "Enter passphrase for %s: ", keyPath)
	passphrase, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return passphrase, err
}

func tryDecryptSlot(data []byte, identities []age.Identity) ([]byte, error) {
	r, err := age.Decrypt(bytes.NewReader(data), identities...)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}
