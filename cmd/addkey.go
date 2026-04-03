package cmd

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"github.com/spf13/cobra"
)

var addKeyCmd = &cobra.Command{
	Use:   "add-key <github:username | /path/to/key.pub>",
	Short: "Add a key slot for a developer",
	Long: `Encrypts the master key for a developer's SSH public keys and stores the
encrypted slot in .git-enc/keys/.

Fetch keys from GitHub (encrypts to all of the user's SSH keys):
  git-enc add-key github:alice

Use a local public key file:
  git-enc add-key /path/to/alice.pub

Stage and commit the slot file to give the developer access.`,
	Args:    cobra.ExactArgs(1),
	RunE:    runAddKey,
	Example: "  git-enc add-key github:alice",
}

func init() {
	rootCmd.AddCommand(addKeyCmd)
}

func runAddKey(_ *cobra.Command, args []string) error {
	target := args[0]

	masterKey, err := getMasterKey()
	if err != nil {
		return fmt.Errorf("need master key to add slots: %w", err)
	}

	var name string
	var pubKeyLines []string

	if strings.HasPrefix(target, "github:") {
		username := strings.TrimPrefix(target, "github:")
		name = username
		pubKeyLines, err = fetchGitHubKeys(username)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, cDim("Fetched %d SSH key(s) for github:%s\n"), len(pubKeyLines), username)
	} else {
		data, err := os.ReadFile(target)
		if err != nil {
			return fmt.Errorf("read public key file: %w", err)
		}
		name = strings.TrimSuffix(filepath.Base(target), ".pub")
		pubKeyLines = []string{strings.TrimSpace(string(data))}
	}

	if len(pubKeyLines) == 0 {
		return fmt.Errorf("no SSH public keys found for %s", target)
	}

	var recipients []age.Recipient
	for _, line := range pubKeyLines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r, err := agessh.ParseRecipient(line)
		if err != nil {
			fmt.Fprintf(os.Stderr, cYellow("skipping unsupported key type: %v\n"), err)
			continue
		}
		recipients = append(recipients, r)
	}

	if len(recipients) == 0 {
		return fmt.Errorf("no supported SSH keys (ed25519 or rsa) found for %s", target)
	}

	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, recipients...)
	if err != nil {
		return fmt.Errorf("encrypt slot: %w", err)
	}
	if _, err := w.Write(masterKey); err != nil {
		return fmt.Errorf("write slot: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("finalize slot: %w", err)
	}

	if err := os.MkdirAll(slotDir, 0755); err != nil {
		return fmt.Errorf("create %s: %w", slotDir, err)
	}
	slotPath := filepath.Join(slotDir, name+".age")
	if err := atomicWrite(slotPath, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("write slot file: %w", err)
	}

	fmt.Printf("%s %s (%d recipient key(s))\n", cGreen("Key slot written to"), slotPath, len(recipients))
	fmt.Printf("Stage and commit it:\n  %s\n", cCyan(fmt.Sprintf("git add %s && git commit -m 'add git-enc key slot for %s'", slotPath, name)))
	return nil
}

func fetchGitHubKeys(username string) ([]string, error) {
	resp, err := http.Get("https://github.com/" + username + ".keys") //nolint:noctx
	if err != nil {
		return nil, fmt.Errorf("fetch GitHub keys for %s: %w", username, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return nil, fmt.Errorf("GitHub user %q not found", username)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub returned HTTP %d for user %q", resp.StatusCode, username)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read GitHub keys response: %w", err)
	}
	var keys []string
	scanner := bufio.NewScanner(bytes.NewReader(body))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			keys = append(keys, line)
		}
	}
	return keys, nil
}
