package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/muesli/termenv"
)

// editorCommand opens a file at a line in the user's editor: $VISUAL, then $EDITOR, then the first of nvim, vim and
// vi that is installed.
func editorCommand(path string, line int) *exec.Cmd {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = defaultEditor()
	}
	fields := strings.Fields(editor)
	args := fields[1:]
	switch filepath.Base(fields[0]) {
	case "code", "code-insiders", "codium", "cursor", "windsurf":
		args = append(args, "--goto", fmt.Sprintf("%s:%d", path, line))
	case "subl", "zed", "hx", "helix":
		args = append(args, fmt.Sprintf("%s:%d", path, line))
	default:
		// vi, vim, nvim, nano, emacs, micro and kak all take +line.
		args = append(args, fmt.Sprintf("+%d", line), path)
	}
	return exec.Command(fields[0], args...)
}

// defaultEditor is the editor used when none is set: Neovim if it is installed, so its config is used, then Vim,
// then vi.
func defaultEditor() string {
	for _, e := range []string{"nvim", "vim"} {
		if _, err := exec.LookPath(e); err == nil {
			return e
		}
	}
	return "vi"
}

// editedMsg says the editor has closed.
type editedMsg struct{ err error }

// copiedMsg says text was put on the clipboard. what names it for the user.
type copiedMsg struct {
	what, text string
	err        error
}

// clipboard puts text on the system clipboard. Tests replace it.
var clipboard = func(text string) error {
	for _, c := range [][]string{{"pbcopy"}, {"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}} {
		if _, err := exec.LookPath(c[0]); err == nil {
			cmd := exec.Command(c[0], c[1:]...)
			cmd.Stdin = strings.NewReader(text)
			return cmd.Run()
		}
	}
	// With no clipboard tool, ask the terminal to do it. Most do, including over ssh.
	termenv.Copy(text)
	return nil
}

func copyText(what, text string) tea.Cmd {
	return func() tea.Msg {
		return copiedMsg{what: what, text: text, err: clipboard(text)}
	}
}
