package pkg

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/cockroachdb/errors"
	"github.com/kemingy/isite/pkg/models"
)

// issueJSON is the local JSON interchange format shared by `isite fetch` and
// `isite generate --input`. Embedding models.Issue keeps every field in sync
// without duplicating field lists (Issue.Comments is tagged json:"-" there).
// Unlike GitHub's REST issue object (where "comments" is an integer count),
// "comments" here is an array of comment objects; integer counts are still
// accepted on input and treated as zero loaded comments.
type issueJSON struct {
	models.Issue
	Comments []models.Comment `json:"comments"`
}

func (j *issueJSON) UnmarshalJSON(data []byte) error {
	var issue models.Issue
	if err := json.Unmarshal(data, &issue); err != nil {
		return err
	}
	var raw struct {
		Comments json.RawMessage `json:"comments"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	issue.Comments = nil
	trimmed := bytes.TrimSpace(raw.Comments)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &issue.Comments); err != nil {
			return err
		}
	}
	j.Issue = issue
	j.Comments = issue.Comments
	return nil
}

// WriteIssuesToJSON writes issues (including comments) to out in the interchange
// format read by generate --input.
func (w *Website) WriteIssuesToJSON(out io.Writer) error {
	items := make([]issueJSON, 0, len(w.Issues))
	for i := range w.Issues {
		issue := w.Issues[i]
		if issue.Labels == nil {
			issue.Labels = []models.Label{}
		}
		if issue.Comments == nil {
			issue.Comments = []models.Comment{}
		}
		items = append(items, issueJSON{Issue: issue, Comments: issue.Comments})
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return errors.Wrap(enc.Encode(items), "failed to encode issues to JSON")
}

// LoadIssuesFromJSON decodes issues from r. Local input is not filtered by
// state/creator/label.
func (w *Website) LoadIssuesFromJSON(r io.Reader) error {
	items := []issueJSON{}
	dec := json.NewDecoder(r)
	if err := dec.Decode(&items); err != nil {
		return errors.Wrap(err, "failed to decode issues from input JSON")
	}
	if dec.More() {
		return errors.New("unexpected trailing data after issues JSON array")
	}
	issues := make([]models.Issue, len(items))
	for i, item := range items {
		issue := item.Issue
		issue.Comments = item.Comments
		issues[i] = issue
	}
	w.Issues = issues
	return nil
}
