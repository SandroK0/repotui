// repotui is a terminal UI for keeping an eye on a folder full of git repos.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/SandroK0/repotui/internal/tui"
	"github.com/SandroK0/repotui/internal/workspace"
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	if err := run(root); err != nil {
		fmt.Fprintln(os.Stderr, "repotui:", err)
		os.Exit(1)
	}
}

func run(root string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	repos, err := workspace.Load(root)
	if err != nil {
		return err
	}
	return tui.Run(root, repos)
}
