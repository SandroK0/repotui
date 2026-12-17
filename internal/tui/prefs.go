package tui

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/SandroK0/repotui/internal/diff"
)

// prefs are the choices kept from one run to the next.
type prefs struct {
	Theme   string `json:"theme,omitempty"`
	Unified bool   `json:"unified,omitempty"`
	Sidebar int    `json:"sidebar,omitempty"`
	Split   int    `json:"split,omitempty"`
	Recent  bool   `json:"sort_recent,omitempty"`
	// Selected is the repo last selected, by the folder repotui was run on.
	Selected map[string]string `json:"selected,omitempty"`
}

// prefsPath is where prefs are kept, or empty if there is nowhere to keep them.
func prefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "repotui", "state.json")
}

// loadPrefs reads saved prefs. Missing or unreadable ones count as none.
func loadPrefs(path string) prefs {
	var p prefs
	if raw, err := os.ReadFile(path); err == nil {
		json.Unmarshal(raw, &p)
	}
	return p
}

// save writes prefs in one step, so a crash never leaves half a file.
func (p prefs) save(path string) error {
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// withPrefs applies saved prefs to a new model. It reports whether a theme was saved.
func (m model) withPrefs(p prefs) (model, bool) {
	themed := false
	for i, t := range diff.Themes {
		if t.Name == p.Theme {
			m.review.theme, themed = i, true
		}
	}
	if p.Unified {
		m.review.layout = diff.Unified
	}
	m.review.sideW = max(0, p.Sidebar)
	if p.Split >= diff.MinSplit && p.Split <= diff.MaxSplit {
		m.review.split = p.Split
	}
	m.recent = p.Recent
	for i, v := range m.repos {
		if v.repo.Name == p.Selected[m.root] {
			m.cursor = i
		}
	}
	return m, themed
}

// prefs is old updated with the choices in the model.
func (m model) prefs(old prefs) prefs {
	p := old
	p.Theme = diff.Themes[m.review.theme].Name
	p.Unified = m.review.layout == diff.Unified
	p.Sidebar = m.review.sideW
	p.Split = m.review.split
	p.Recent = m.recent
	if len(m.repos) > 0 {
		sel := map[string]string{}
		for k, v := range old.Selected {
			sel[k] = v
		}
		sel[m.root] = m.selected().Name
		p.Selected = sel
	}
	return p
}
