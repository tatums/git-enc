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
  2. Writes hook scripts to .git-enc/hooks/
  3. Installs symlinks from .git/hooks/ → .git-enc/hooks/ for:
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

	if err := ensureGitignore(root, secretsIgnore); err != nil {
		return err
	}
	if err := ensureGitignore(root, keyIgnore); err != nil {
		return err
	}

	hooks := []string{"pre-commit", "post-checkout", "post-merge"}
	for _, hook := range hooks {
		if err := installHook(root, hook); err != nil {
			return err
		}
	}

	fmt.Println(cGreen(cBold("git-enc initialized.")))
	fmt.Println()
	fmt.Println(cBold("Next steps:"))
	fmt.Println("  1. Generate and save a master key:")
	fmt.Println("  " + cCyan(`   export GIT_ENC_MASTER_KEY=$(git-enc genkey)`))
	fmt.Println("  " + cCyan(`   git-enc save-key`))
	fmt.Println("  2. Add your first secret:")
	fmt.Println("  " + cCyan(`   git-enc set MY_SECRET "value"`))
	fmt.Println("  3. Encrypt and commit:")
	fmt.Println("  " + cCyan(`   git-enc encrypt && git add .git-enc/encrypted-secrets && git commit -m "add secrets"`))
	return nil
}

func ensureGitignore(root, entry string) error {
	gitignorePath := filepath.Join(root, ".gitignore")

	data, err := os.ReadFile(gitignorePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .gitignore: %w", err)
	}

	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == entry {
			fmt.Printf(cYellow(".gitignore already contains %s — skipping\n"), entry)
			return nil
		}
	}

	f, err := os.OpenFile(gitignorePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open .gitignore: %w", err)
	}
	defer f.Close()

	line := entry + "\n"
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		line = "\n" + line
	}
	if _, err := f.WriteString(line); err != nil {
		return fmt.Errorf("write .gitignore: %w", err)
	}
	fmt.Printf(cGreen("Added %s to .gitignore\n"), entry)
	return nil
}

func installHook(root, hookName string) error {
	srcAbs := filepath.Join(root, ".git-enc", "hooks", hookName)
	dstAbs := filepath.Join(root, ".git", "hooks", hookName)
	// relative symlink target from .git/hooks/<hook> → ../../.git-enc/hooks/<hook>
	symlinkTarget := filepath.Join("..", "..", ".git-enc", "hooks", hookName)

	// Write the embedded hook script to <root>/.git-enc/hooks/<hookName>
	content, err := hookFiles.ReadFile("hookfiles/" + hookName)
	if err != nil {
		return fmt.Errorf("embedded hook %s not found: %w", hookName, err)
	}
	if err := os.MkdirAll(filepath.Dir(srcAbs), 0755); err != nil {
		return fmt.Errorf("create hooks directory: %w", err)
	}
	if err := os.WriteFile(srcAbs, content, 0755); err != nil {
		return fmt.Errorf("write .git-enc/hooks/%s: %w", hookName, err)
	}

	// Check if destination already exists
	if existing, err := os.Lstat(dstAbs); err == nil {
		// If it's already our symlink, skip
		if existing.Mode()&os.ModeSymlink != 0 {
			target, _ := os.Readlink(dstAbs)
			if target == symlinkTarget {
				fmt.Printf(cYellow("  .git/hooks/%s already installed\n"), hookName)
				return nil
			}
		}
		// It exists and is not our symlink: warn and skip
		fmt.Printf("  %s .git/hooks/%s already exists and is not a git-enc symlink.\n", cYellow("WARNING:"), hookName)
		fmt.Printf("           Skipping. To install manually, run:\n")
		fmt.Printf("             %s\n", cCyan(fmt.Sprintf("ln -sf %s %s", symlinkTarget, dstAbs)))
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(dstAbs), 0755); err != nil {
		return fmt.Errorf("create .git/hooks directory: %w", err)
	}
	if err := os.Symlink(symlinkTarget, dstAbs); err != nil {
		return fmt.Errorf("create symlink .git/hooks/%s: %w", hookName, err)
	}
	fmt.Printf("  %s .git/hooks/%s → %s\n", cGreen("Installed"), hookName, symlinkTarget)
	return nil
}
