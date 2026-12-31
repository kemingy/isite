package pkg

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kemingy/isite/pkg/models"
)

func TestWebsiteWriteAndLoadIssuesJSONRoundTrip(t *testing.T) {
	t.Parallel()
	src := &Website{
		Issues: []models.Issue{
			{
				Number:    4,
				Title:     "Post <with> & symbols",
				Body:      "body text",
				URL:       "https://github.com/kemingy/blog/issues/4",
				User:      models.User{Login: "kemingy", ID: 12974685},
				State:     "closed",
				CreatedAt: "2025-01-02T03:04:05Z",
				UpdatedAt: "2025-02-03T04:05:06Z",
				Labels:    []models.Label{{Name: "Go", Color: "00ff00"}},
				Comments: []models.Comment{
					{ID: 11, HTMLURL: "https://github.com/kemingy/blog/issues/4#issuecomment-11", Body: "Nice!", User: models.User{Login: "reader"}},
					{ID: 12, Body: "Thanks", User: models.User{Login: "kemingy"}},
				},
				Reactions: models.Reactions{ThumbUp: 3, Heart: 1},
			},
			{Number: 5, Title: "No comments yet", Labels: []models.Label{}, Comments: []models.Comment{}},
		},
	}

	var buf bytes.Buffer
	if err := src.WriteIssuesToJSON(&buf); err != nil {
		t.Fatalf("WriteIssuesToJSON failed: %v", err)
	}
	if bytes.Contains(buf.Bytes(), []byte(`<with>`)) == false {
		t.Errorf("expected SetEscapeHTML(false) to keep < and > readable")
	}

	dst := &Website{}
	path := filepath.Join(t.TempDir(), "issues.json")
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := dst.LoadIssuesFromJSON(path); err != nil {
		t.Fatalf("LoadIssuesFromJSON failed: %v", err)
	}
	if !reflect.DeepEqual(dst.Issues, src.Issues) {
		t.Fatalf("round-trip mismatch:\ngot  %+v\nwant %+v", dst.Issues, src.Issues)
	}
}

func TestWebsiteLoadIssuesFromJSONAcceptsIntegerCommentsCount(t *testing.T) {
	t.Parallel()
	// Raw GitHub REST issue payloads use an integer "comments" count; tolerate them.
	data := `[{"number": 7, "title": "GitHub raw", "comments": 5}]`
	path := filepath.Join(t.TempDir(), "raw.json")
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	w := &Website{}
	if err := w.LoadIssuesFromJSON(path); err != nil {
		t.Fatalf("LoadIssuesFromJSON failed on integer comments: %v", err)
	}
	if len(w.Issues) != 1 || w.Issues[0].Title != "GitHub raw" || len(w.Issues[0].Comments) != 0 {
		t.Fatalf("unexpected loaded issues: %+v", w.Issues)
	}
}

func TestWebsiteLoadIssuesFromJSONErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	badPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badPath, []byte(`{"not":"an array"}`), 0644); err != nil {
		t.Fatal(err)
	}
	w := &Website{Issues: []models.Issue{{Number: 1}}}
	if err := w.LoadIssuesFromJSON(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("expected error for missing input file")
	}
	if err := w.LoadIssuesFromJSON(badPath); err == nil {
		t.Fatal("expected error for non-array JSON input")
	}
	if len(w.Issues) != 1 {
		t.Fatalf("issues should be unchanged after failed loads, got %+v", w.Issues)
	}
}
