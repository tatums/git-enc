package cmd

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

var listKeysCmd = &cobra.Command{
	Use:   "list-keys",
	Short: "List developers with key slots",
	Long:  `Lists all key slots in .git-enc/keys/ — each slot represents a developer who can unlock the repo.`,
	Args:  cobra.NoArgs,
	RunE:  runListKeys,
}

func init() {
	rootCmd.AddCommand(listKeysCmd)
}

func runListKeys(_ *cobra.Command, _ []string) error {
	slots, err := findSlotFiles()
	if err != nil {
		return err
	}
	if len(slots) == 0 {
		fmt.Println(cYellow("No key slots found in .git-enc/keys/"))
		fmt.Println(cDim("Add one with: git-enc add-key github:<username>"))
		return nil
	}
	fmt.Printf("%d key slot(s):\n", len(slots))
	for _, s := range slots {
		name := strings.TrimSuffix(filepath.Base(s), ".age")
		fmt.Printf("  %s\n", cCyan(name))
	}
	return nil
}
