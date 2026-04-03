package cmd

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

//go:embed hookfiles/*
var hookFiles embed.FS

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize git-enc in the current git repository",
	Long: `Prepares the current git repository for git-enc:

  1. Adds .git-enc/secrets to .gitignore (creates the file if needed)
  2. Makes hook scripts in hooks/ executable
  3. Installs symlinks from .git/hooks/ → hooks/ for:
       pre-commit, post-checkout, post-merge

Run this once per repository after cloning.`,
	Args: cobra.NoArgs,
	RunE: runInit,
}

func init() {
	rootCmd.AddCommand(initCmd)
}

func runInit(_ *cobra.Command, _ []string) error {
	root, err := getRepoRoot()
	if err != nil {
		return err
	}

	if err := ensureGitignore(root); err != nil {
		return err
	}

	hooks := []string{"pre-commit", "post-checkout", "post-merge"}
	for _, hook := range hooks {
		if err := installHook(root, hook); err != nil {
			return err
		}
	}

	fmt.Println("git-enc initialized.")
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Println("  1. Generate and save a master key:")
	fmt.Println(`       export GIT_ENC_MASTER_KEY=$(git-enc genkey)`)
	fmt.Println(`       git-enc save-key`)
	fmt.Println("  2. Add your first secret:")
	fmt.Println(`       git-enc set MY_SECRET "value"`)
	fmt.Println("  3. Encrypt and commit:")
	fmt.Println(`       git-enc encrypt && git add .git-enc/secrets.enc && git commit -m "add secrets"`)
	return nil
}

func ensureGitignore(root string) error {
	gitignorePath := filepath.Join(root, ".gitignore")

	data, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .gitignore: %w", err)
	}

	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == secretsFile {
			fmt.Printf(".gitignore already contains %s — skipping\n", secretsFile)
			return nil
		}
	}

	f, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open .gitignore: %w", err)
	}
	defer f.Close()

	entry := secretsFile + "\n"
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		entry = "\n" + entry
	}
	if _, err := f.WriteString(entry); err != nil {
		return fmt.Errorf("write .gitignore: %w", err)
	}
	fmt.Printf("Added %s to .gitignore\n", secretsFile)
	return nil
}

func installHook(root, hookName string) error {
	srcAbs := filepath.Join(root, "hooks", hookName)
	dstAbs := filepath.Join(root, ".git", "hooks", hookName)
	// relative symlink target from .git/hooks/<hook> → ../../hooks/<hook>
	symlinkTarget := filepath.Join("..", "..", "hooks", hookName)

	// Write the embedded hook script to <root>/hooks/<hookName>
	content, err := hookFiles.ReadFile("hookfiles/" + hookName)
	if err != nil {
		return fmt.Errorf("embedded hook %s not found: %w", hookName, err)
	}
	if err := os.MkdirAll(filepath.Dir(srcAbs), 0755); err != nil {
		return fmt.Errorf("create hooks directory: %w", err)
	}
	if err := os.WriteFile(srcAbs, content, 0755); err != nil {
		return fmt.Errorf("write hooks/%s: %w", hookName, err)
	}

	// Check if destination already exists
	if existing, err := os.Lstat(dstAbs); err == nil {
		// If it's already our symlink, skip
		if existing.Mode()&os.ModeSymlink != 0 {
			target, _ := os.Readlink(dstAbs)
			if target == symlinkTarget {
				fmt.Printf("  .git/hooks/%s already installed\n", hookName)
				return nil
			}
		}
		// It exists and is not our symlink: warn and skip
		fmt.Printf("  WARNING: .git/hooks/%s already exists and is not a git-enc symlink.\n", hookName)
		fmt.Printf("           Skipping. To install manually, run:\n")
		fmt.Printf("             ln -sf %s %s\n", symlinkTarget, dstAbs)
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(dstAbs), 0755); err != nil {
		return fmt.Errorf("create .git/hooks directory: %w", err)
	}
	if err := os.Symlink(symlinkTarget, dstAbs); err != nil {
		return fmt.Errorf("create symlink .git/hooks/%s: %w", hookName, err)
	}
	fmt.Printf("  Installed .git/hooks/%s → %s\n", hookName, symlinkTarget)
	return nil
}
