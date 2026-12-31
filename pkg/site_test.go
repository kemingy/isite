package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kemingy/isite/pkg/models"
)

func TestWebsiteGenerateRejectsEmptyOutput(t *testing.T) {
	t.Parallel()
	website := &Website{}
	for _, output := range []string{"", "  \t\n"} {
		err := website.Generate(&models.Command{Engine: "zola", Output: output})
		if err == nil || !strings.Contains(err.Error(), "output directory must not be empty") {
			t.Fatalf("Generate with output %q returned %v", output, err)
		}
	}
}

func TestWebsiteLoadIssuesFromJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "issues.json")
	data := `[{"number": 1, "title": "Legacy post", "created_at": "2020-01-02T03:04:05Z", "user": {"login": "kemingy"}, "labels": [{"name": "Go"}], "reactions": {"+1": 3}, "comments": [{"id": 99}]}]`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}

	w := NewWebsite("kemingy", "repo")
	if err := w.LoadIssuesFromJSON(path); err != nil {
		t.Fatalf("LoadIssuesFromJSON returned %v", err)
	}
	if len(w.Issues) != 1 {
		t.Fatalf("loaded %d issues, want 1", len(w.Issues))
	}
	got := w.Issues[0]
	if got.Number != 1 || got.Title != "Legacy post" || got.User.Login != "kemingy" || got.CreatedAt != "2020-01-02T03:04:05Z" {
		t.Fatalf("unexpected issue fields: %+v", got)
	}
	if len(got.Labels) != 1 || got.Labels[0].Name != "Go" || got.Reactions.ThumbUp != 3 {
		t.Fatalf("labels or reactions not decoded: %+v", got)
	}
	if len(got.Comments) != 0 {
		t.Fatalf("comments are tagged json:\"-\" and should stay empty, got %d", len(got.Comments))
	}

	emptyPath := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(emptyPath, []byte(`[]`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := w.LoadIssuesFromJSON(emptyPath); err != nil {
		t.Fatalf("LoadIssuesFromJSON on [] returned %v", err)
	}
	if len(w.Issues) != 0 {
		t.Fatalf("expected 0 issues after loading [], got %d", len(w.Issues))
	}
}

func TestWebsiteLoadIssuesFromJSONErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	badPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badPath, []byte(`{"not":"an array"}`), 0644); err != nil {
		t.Fatal(err)
	}
	w := NewWebsite("kemingy", "repo")
	if err := w.LoadIssuesFromJSON(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("expected error for missing input file")
	}
	if err := w.LoadIssuesFromJSON(badPath); err == nil {
		t.Fatal("expected error for non-array JSON input")
	}
	if len(w.Issues) != 0 {
		t.Fatalf("issues should remain empty after failed loads, got %d", len(w.Issues))
	}
}
