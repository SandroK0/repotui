package workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/SandroK0/repotui/internal/git"
	"github.com/SandroK0/repotui/internal/git/gittest"
)

var (
	run        = gittest.Run
	isolateGit = gittest.Isolate
)

func setup(t *testing.T) (upstream string, repo git.Repo) {
	t.Helper()
	upstream, clone := gittest.Clone(t)
	return upstream, git.Repo{Name: "clone", Path: clone}
}

func writeConfig(t *testing.T, root, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, configName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadReposAddsReposListedInConfig(t *testing.T) {
	isolateGit(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, "work")
	run(t, home, "init", "-q", filepath.Join(root, "api"))
	run(t, home, "init", "-q", filepath.Join(home, "elsewhere", "my-sdk"))
	run(t, home, "init", "-q", filepath.Join(home, "tools", "cli"))
	writeConfig(t, root, `
# repos that live outside this folder
sdk = ~/elsewhere/my-sdk
../tools/cli

./api
`)

	repos, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}

	want := []git.Repo{
		{Name: "api", Path: filepath.Join(root, "api")},
		{Name: "cli", Path: filepath.Join(home, "tools", "cli")},
		{Name: "sdk", Path: filepath.Join(home, "elsewhere", "my-sdk")},
	}
	if !reflect.DeepEqual(repos, want) {
		t.Fatalf("got  %+v\nwant %+v", repos, want)
	}
}

func TestLoadReposWithoutConfigOnlyScansTheFolder(t *testing.T) {
	isolateGit(t)
	root := t.TempDir()
	run(t, root, "init", "-q", "api")

	repos, err := Load(root)

	if err != nil || len(repos) != 1 || repos[0].Name != "api" {
		t.Fatalf("repos %+v err %v", repos, err)
	}
}

func TestLoadReposInsideARepoOpensThatRepo(t *testing.T) {
	_, repo := setup(t)
	deep := filepath.Join(repo.Path, "src", "components")
	os.MkdirAll(deep, 0o755)

	for _, dir := range []string{repo.Path, deep} {
		got, err := Load(dir)
		if err != nil || !reflect.DeepEqual(got, []git.Repo{repo}) {
			t.Errorf("%s: repos %+v err %v", dir, got, err)
		}
	}
}

func TestLoadReposFolderOfReposInsideARepo(t *testing.T) {
	_, repo := setup(t)
	packages := filepath.Join(repo.Path, "packages")
	run(t, repo.Path, "init", "-q", filepath.Join(packages, "ui"))
	run(t, repo.Path, "init", "-q", filepath.Join(repo.Path, "vendored"))

	ui := git.Repo{Name: "ui", Path: filepath.Join(packages, "ui")}
	if got, _ := Load(packages); !reflect.DeepEqual(got, []git.Repo{ui}) {
		t.Errorf("folder of repos: %+v", got)
	}
	vendored := git.Repo{Name: "vendored", Path: filepath.Join(repo.Path, "vendored")}
	if got, _ := Load(repo.Path); !reflect.DeepEqual(got, []git.Repo{repo, vendored}) {
		t.Errorf("repo with a repo in it: %+v", got)
	}
}

func TestLoadReposRejectsEntryWithoutPath(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root, "# comment\nsdk =\n")

	_, err := Load(root)

	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("err = %v", err)
	}
}
