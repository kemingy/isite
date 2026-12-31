package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kemingy/isite/pkg"
)

func TestNewFetchCmdHasIndependentOptions(t *testing.T) {
	prevState := cmd.State
	prevCreator := cmd.Creator
	defer func() {
		cmd.State = prevState
		cmd.Creator = prevCreator
	}()

	c1 := newFetchCmd()
	c2 := newFetchCmd()

	if err := c1.Flags().Set("state", "all"); err != nil {
		t.Fatal(err)
	}
	if err := c1.Flags().Set("creator", "someone"); err != nil {
		t.Fatal(err)
	}
	if err := c1.Flags().Set("output", "out.json"); err != nil {
		t.Fatal(err)
	}

	s2, _ := c2.Flags().GetString("state")
	creator2, _ := c2.Flags().GetString("creator")
	out2, _ := c2.Flags().GetString("output")
	if s2 != "open" || creator2 != "" || out2 != "-" {
		t.Fatalf("fetch command flags leaked between instances: state=%q creator=%q out=%q", s2, creator2, out2)
	}
	if cmd.State != prevState || cmd.Creator != prevCreator {
		t.Fatal("fetch command flags mutated shared generate cmd state")
	}
}

func TestLoadInputIssuesFromFileAndStdin(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "issues.json")
	if err := os.WriteFile(path, []byte(`[{"number": 3, "title": "from file"}]`), 0644); err != nil {
		t.Fatal(err)
	}
	website := pkg.NewWebsite("kemingy", "repo")
	if err := loadInputIssues(website, path); err != nil {
		t.Fatalf("loadInputIssues file failed: %v", err)
	}
	if len(website.Issues) != 1 || website.Issues[0].Title != "from file" {
		t.Fatalf("unexpected file issues: %+v", website.Issues)
	}

	oldStdin := os.Stdin
	defer func() { os.Stdin = oldStdin }()
	r, wPipe, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wPipe.WriteString(`[{"number": 4, "title": "from stdin"}]`); err != nil {
		t.Fatal(err)
	}
	if err := wPipe.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdin = r
	defer func() { _ = r.Close() }()

	if err := loadInputIssues(website, "-"); err != nil {
		t.Fatalf("loadInputIssues stdin failed: %v", err)
	}
	if len(website.Issues) != 1 || website.Issues[0].Title != "from stdin" {
		t.Fatalf("unexpected stdin issues: %+v", website.Issues)
	}

	if err := loadInputIssues(website, filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("expected error for missing input file")
	}
}
