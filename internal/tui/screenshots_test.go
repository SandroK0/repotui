//go:build screenshots

// Regenerates the README screenshots against a folder of fake repos:
//
//	go test -tags screenshots -run TestScreenshots ./internal/tui
//
// Needs freeze (https://github.com/charmbracelet/freeze) on PATH.
package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/SandroK0/repotui/internal/git/gittest"
	"github.com/SandroK0/repotui/internal/workspace"
)

type showcaseRepo struct {
	name     string
	branches []string
	checkout string
	ahead    int
	behind   int
	changes  int
	local    bool
	readme   string
}

var showcase = []showcaseRepo{
	{name: "auth-service", branches: []string{"feat/oauth-scopes", "fix/token-refresh", "chore/bump-deps"}, checkout: "feat/oauth-scopes", ahead: 2},
	{name: "billing-service", checkout: "main", behind: 3},
	{name: "design-system", branches: []string{"fix/button-focus-ring"}, checkout: "fix/button-focus-ring", changes: 3,
		readme: "# design-system\n\nShared UI components for every Acme app.\n\n## Focus rings\n\nButtons now show a 2px focus ring in the accent colour\nwhen reached with the keyboard, and none on mouse click.\n"},
	{name: "docs", checkout: "main"},
	{name: "mobile-app", branches: []string{"release/2.4.0"}, checkout: "release/2.4.0", ahead: 1, behind: 2},
	{name: "notification-service", checkout: "main", changes: 1},
	{name: "web-dashboard", checkout: "spike/new-charts", local: true},
}

// button is a source file in the showcase repo with changes; wipButton is its uncommitted version.
const button = `import { forwardRef } from "react";

type ButtonProps = {
  label: string;
  onClick: () => void;
};

// The default button for every Acme app.
export const Button = forwardRef(function Button(props: ButtonProps) {
  const classes = "px-4 py-2 rounded outline-none";

  return (
    <button className={classes} onClick={props.onClick}>
      {props.label}
    </button>
  );
});
`

var wipButton = strings.NewReplacer(
	"  onClick: () => void;\n", "  onClick: () => void;\n  disabled?: boolean;\n",
	"rounded outline-none", "rounded focus-visible:ring-2",
	"onClick={props.onClick}", "disabled={props.disabled} onClick={props.onClick}",
).Replace(button)

func buildShowcase(t *testing.T) string {
	gittest.Isolate(t)
	dir := t.TempDir()
	root := filepath.Join(dir, "acme")
	os.Mkdir(root, 0o755)

	for _, s := range showcase {
		origin := filepath.Join(dir, "origins", s.name+".git")
		upstream := filepath.Join(dir, "upstreams", s.name)
		clone := filepath.Join(root, s.name)

		run(t, dir, "init", "-q", "--bare", "-b", "main", origin)
		run(t, dir, "clone", "-q", origin, upstream)
		gittest.Commit(t, upstream, "README.md")
		if s.readme != "" {
			os.MkdirAll(filepath.Join(upstream, "src", "components"), 0o755)
			os.WriteFile(filepath.Join(upstream, "src", "components", "Button.tsx"), []byte(button), 0o644)
			run(t, upstream, "add", ".")
			run(t, upstream, "commit", "-q", "-m", "Add button")
		}
		run(t, upstream, "push", "-q", "origin", "main")
		for _, b := range s.branches {
			run(t, upstream, "checkout", "-q", "-b", b, "main")
			gittest.Commit(t, upstream, strings.ReplaceAll(b, "/", "-"))
			run(t, upstream, "push", "-q", "origin", b)
		}
		run(t, dir, "clone", "-q", origin, clone)

		if s.local {
			run(t, clone, "checkout", "-q", "-b", s.checkout)
		} else {
			run(t, clone, "checkout", "-q", s.checkout)
		}
		for i := range s.behind {
			run(t, upstream, "checkout", "-q", s.checkout)
			gittest.Commit(t, upstream, "upstream-"+string(rune('a'+i)))
			run(t, upstream, "push", "-q", "origin", s.checkout)
		}
		for i := range s.ahead {
			gittest.Commit(t, clone, "local-"+string(rune('a'+i)))
		}
		run(t, clone, "fetch", "-q")
		for i := range s.changes {
			os.WriteFile(filepath.Join(clone, "wip-"+string(rune('a'+i))), []byte("wip"), 0o644)
		}
		if s.readme != "" {
			os.WriteFile(filepath.Join(clone, "README.md"), []byte(s.readme), 0o644)
			os.WriteFile(filepath.Join(clone, "src", "components", "Button.tsx"), []byte(wipButton), 0o644)
		}
	}
	return root
}

func newShowcaseModel(t *testing.T, root string) tea.Model {
	t.Helper()
	repos, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var m tea.Model = newModel(filepath.Join(os.Getenv("HOME"), "code", "acme"), repos)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 110, Height: 30})
	mm := m.(model)
	cmd := mm.refresh()
	return drive(mm, cmd)
}

func TestScreenshots(t *testing.T) {
	if _, err := exec.LookPath("freeze"); err != nil {
		t.Skip("freeze is not installed")
	}
	old := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)
	root := buildShowcase(t)

	shots := map[string]tea.Model{
		"overview":     press(newShowcaseModel(t, root), "F", "j", "j", "j", "j", "p", "k", "k", "k", "k"),
		"branches":     press(newShowcaseModel(t, root), "enter", "down"),
		"search":       press(newShowcaseModel(t, root), "/", "s", "e", "r", "v", "i", "c", "e"),
		"diff":         press(newShowcaseModel(t, root), "j", "j", "d", "j", "j", "j", "j"),
		"diff-light":   press(newShowcaseModel(t, root), "j", "j", "d", "j", "j", "j", "j", "t"),
		"diff-unified": press(newShowcaseModel(t, root), "j", "j", "d", "j", "j", "j", "j", "s"),
	}

	out := filepath.Join("..", "..", "docs", "screenshots")
	os.MkdirAll(out, 0o755)
	for name, m := range shots {
		ansi := filepath.Join(t.TempDir(), name+".ansi")
		// freeze's bundled font has no ⎇ glyph and draws an empty box instead.
		os.WriteFile(ansi, []byte(strings.Replace(m.View(), " ⎇ repotui ", " repotui ", 1)), 0o644)

		cmd := exec.Command("freeze", ansi, "--language", "ansi", "--window",
			"--background", "#171717", "--padding", "20,24", "--border.radius", "8",
			"--font.size", "14", "--output", filepath.Join(out, name+".png"))
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("freeze %s: %v\n%s", name, err, b)
		}
	}
}
