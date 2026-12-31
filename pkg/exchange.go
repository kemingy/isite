package pkg

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"io"

	"github.com/cockroachdb/errors"
	"github.com/kemingy/isite/pkg/models"
)

// issueJSON is the local JSON interchange format shared by `isite fetch` and
// `isite generate --input`. Embedding models.Issue keeps every field in sync
// without duplicating field lists (Issue.Comments is tagged json:"-" there).
// Unlike GitHub's REST issue object (where "comments" is an integer count),
// "comments" written here is an array; raw jsontext.Value on read accepts both
// arrays and integer counts without a custom unmarshal method.
type issueJSON struct {
	models.Issue
	Comments jsontext.Value `json:"comments"`
}

// WriteIssuesToJSON writes issues (including comments) to out in the interchange
// format read by generate --input. Duplicate keys are not emitted and HTML is
// not escaped.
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
		rawComments, err := jsonv2.Marshal(issue.Comments, jsontext.EscapeForHTML(false))
		if err != nil {
			return errors.Wrap(err, "failed to encode comments for JSON interchange")
		}
		items = append(items, issueJSON{Issue: issue, Comments: jsontext.Value(rawComments)})
	}
	return errors.Wrap(
		jsonv2.MarshalWrite(out, items, jsontext.WithIndent("  "), jsontext.EscapeForHTML(false)),
		"failed to encode issues to JSON",
	)
}

// LoadIssuesFromJSON decodes issues from r in a single JSON value (trailing data
// and duplicate object member names are rejected by encoding/json/v2). Local
// input is not filtered by state/creator/label.
func (w *Website) LoadIssuesFromJSON(r io.Reader) error {
	items := []issueJSON{}
	if err := jsonv2.UnmarshalRead(r, &items); err != nil {
		return errors.Wrap(err, "failed to decode issues from input JSON")
	}
	issues := make([]models.Issue, len(items))
	for i, item := range items {
		issue := item.Issue
		issue.Comments = []models.Comment{}
		if item.Comments.Kind() == jsontext.KindBeginArray {
			if err := jsonv2.Unmarshal(item.Comments, &issue.Comments); err != nil {
				return errors.Wrapf(err, "failed to decode comments for issue #%d", issue.Number)
			}
		}
		if issue.Labels == nil {
			issue.Labels = []models.Label{}
		}
		issues[i] = issue
	}
	w.Issues = issues
	return nil
}
