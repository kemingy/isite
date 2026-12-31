package pkg

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/kemingy/isite/pkg/models"
)

func sampleExchangeIssue() models.Issue {
	return models.Issue{
		ID:        5550123,
		Number:    4,
		Title:     "Post <with> & symbols",
		URL:       "https://github.com/kemingy/blog/issues/4",
		Body:      "body text",
		User:      models.User{Login: "kemingy", ID: 12974685, URL: "https://github.com/kemingy", AvatarURL: "https://avatars.example/u.png"},
		State:     "closed",
		Locked:    true,
		Labels:    []models.Label{{ID: 9, Name: "Go", Description: "lang", Color: "00ff00", Default: true}},
		CreatedAt: "2025-01-02T03:04:05Z",
		UpdatedAt: "2025-02-03T04:05:06Z",
		ClosedAt:  "2025-03-04T05:06:07Z",
		Comments: []models.Comment{
			{
				ID: 11, IssueURL: "https://api.example/issues/4", HTMLURL: "https://github.com/kemingy/blog/issues/4#issuecomment-11",
				User: models.User{Login: "reader"}, CreatedAt: "2025-01-03T00:00:00Z", UpdatedAt: "2025-01-04T00:00:00Z",
				Body: "Nice!", Reactions: models.Reactions{ThumbUp: 2},
			},
		},
		Reactions:   models.Reactions{URL: "https://api.example/reactions", TotalCount: 4, ThumbUp: 3, Laugh: 1},
		PullRequest: &models.PullRequest{HTMLURL: "https://github.com/x", MergedAt: "2025-03-05T00:00:00Z"},
	}
}

func TestWebsiteWriteAndLoadIssuesJSONRoundTrip(t *testing.T) {
	t.Parallel()
	src := &Website{Issues: []models.Issue{sampleExchangeIssue()}}

	var buf bytes.Buffer
	if err := src.WriteIssuesToJSON(&buf); err != nil {
		t.Fatalf("WriteIssuesToJSON failed: %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte(`<with>`)) {
		t.Errorf("expected SetEscapeHTML(false) to keep < and > readable")
	}

	dst := &Website{}
	if err := dst.LoadIssuesFromJSON(bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatalf("LoadIssuesFromJSON failed: %v", err)
	}
	if !reflect.DeepEqual(dst.Issues, src.Issues) {
		t.Fatalf("round-trip mismatch:\ngot  %+v\nwant %+v", dst.Issues, src.Issues)
	}
	// Guard against adding fields to models.Issue without populating them in this fixture.
	wantVal := reflect.ValueOf(sampleExchangeIssue())
	for i := 0; i < wantVal.NumField(); i++ {
		if wantVal.Field(i).IsZero() {
			t.Errorf("test fixture leaves models.Issue field %q zero-valued", wantVal.Type().Field(i).Name)
		}
	}
}

func TestWebsiteLoadIssuesFromJSONEdgeCases(t *testing.T) {
	t.Parallel()

	// Raw GitHub REST payloads use integer "comments" counts; tolerate them.
	w := &Website{}
	if err := w.LoadIssuesFromJSON(strings.NewReader(`[{"id": 5, "number": 2, "comments": 5}]`)); err != nil {
		t.Fatalf("integer comments failed: %v", err)
	}
	if len(w.Issues) != 1 || w.Issues[0].ID != 5 || len(w.Issues[0].Comments) != 0 {
		t.Fatalf("unexpected issues from integer comments: %+v", w.Issues)
	}

	// nil labels/comments are normalized to [] on write.
	src := &Website{Issues: []models.Issue{{Number: 1}}}
	var buf bytes.Buffer
	if err := src.WriteIssuesToJSON(&buf); err != nil {
		t.Fatal(err)
	}
	loaded := &Website{}
	if err := loaded.LoadIssuesFromJSON(&buf); err != nil {
		t.Fatal(err)
	}
	if loaded.Issues[0].Labels == nil || loaded.Issues[0].Comments == nil {
		t.Fatalf("expected non-nil empty slices after round-trip, got %+v", loaded.Issues[0])
	}

	for name, input := range map[string]string{
		"non-array":        `{"not":"an array"}`,
		"empty input":      ``,
		"trailing value":   `[{"number": 1}] [2]`,
		"duplicate keys":   `[{"number": 1, "number": 2}]`,
		"bad comment elem": `[{"number": 1, "comments": [123]}]`,
	} {
		prev := &Website{Issues: []models.Issue{{Number: 99}}}
		if err := prev.LoadIssuesFromJSON(strings.NewReader(input)); err == nil {
			t.Errorf("%s: expected error", name)
		}
		if len(prev.Issues) != 1 || prev.Issues[0].Number != 99 {
			t.Errorf("%s: w.Issues mutated on failed decode: %+v", name, prev.Issues)
		}
	}
}
