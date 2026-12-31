package pkg

import (
	"bytes"
	"encoding/json"
	"io"
	"os"

	"github.com/cockroachdb/errors"
	"github.com/kemingy/isite/pkg/models"
)

// IssueJSON is the local JSON interchange format shared by `isite fetch` and
// `isite generate --input`. Unlike GitHub's REST issue object (where "comments"
// is an integer count), "comments" here is an array of comment objects so files
// round-trip losslessly. Integer "comments" counts are still accepted on input.
type IssueJSON struct {
	Number      int                 `json:"number"`
	Title       string              `json:"title"`
	Body        string              `json:"body"`
	URL         string              `json:"html_url"`
	User        models.User         `json:"user"`
	State       string              `json:"state"`
	Locked      bool                `json:"locked"`
	Labels      []models.Label      `json:"labels"`
	CreatedAt   string              `json:"created_at"`
	UpdatedAt   string              `json:"updated_at"`
	ClosedAt    string              `json:"closed_at"`
	Comments    []models.Comment    `json:"comments"`
	Reactions   models.Reactions    `json:"reactions"`
	PullRequest *models.PullRequest `json:"pull_request,omitempty"`
}

func (j *IssueJSON) UnmarshalJSON(data []byte) error {
	type alias IssueJSON
	var raw struct {
		*alias
		Comments json.RawMessage `json:"comments"`
	}
	raw.alias = (*alias)(j)
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	j.Comments = nil
	trimmed := bytes.TrimSpace(raw.Comments)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &j.Comments); err != nil {
			return err
		}
	}
	return nil
}

func (j IssueJSON) toModel() models.Issue {
	return models.Issue{
		Number:      j.Number,
		Title:       j.Title,
		Body:        j.Body,
		URL:         j.URL,
		User:        j.User,
		State:       j.State,
		Locked:      j.Locked,
		Labels:      j.Labels,
		CreatedAt:   j.CreatedAt,
		UpdatedAt:   j.UpdatedAt,
		ClosedAt:    j.ClosedAt,
		Comments:    j.Comments,
		Reactions:   j.Reactions,
		PullRequest: j.PullRequest,
	}
}

func issueJSONFromModel(i *models.Issue) IssueJSON {
	comments := i.Comments
	if comments == nil {
		comments = []models.Comment{}
	}
	labels := i.Labels
	if labels == nil {
		labels = []models.Label{}
	}
	return IssueJSON{
		Number:      i.Number,
		Title:       i.Title,
		Body:        i.Body,
		URL:         i.URL,
		User:        i.User,
		State:       i.State,
		Locked:      i.Locked,
		Labels:      labels,
		CreatedAt:   i.CreatedAt,
		UpdatedAt:   i.UpdatedAt,
		ClosedAt:    i.ClosedAt,
		Comments:    comments,
		Reactions:   i.Reactions,
		PullRequest: i.PullRequest,
	}
}

// WriteIssuesToJSON writes issues (including comments) to out in the interchange
// format used by `isite fetch` and `generate --input`.
func (w *Website) WriteIssuesToJSON(out io.Writer) error {
	items := make([]IssueJSON, 0, len(w.Issues))
	for i := range w.Issues {
		items = append(items, issueJSONFromModel(&w.Issues[i]))
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return errors.Wrap(enc.Encode(items), "failed to encode issues to JSON")
}

// LoadIssuesFromJSON reads issues from path (or stdin when path == "-"). Local
// input is not filtered by state/creator/label.
func (w *Website) LoadIssuesFromJSON(path string) error {
	var (
		data []byte
		err  error
	)
	if path == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return errors.Wrap(err, "failed to read input JSON")
	}
	items := []IssueJSON{}
	if err := json.Unmarshal(data, &items); err != nil {
		return errors.Wrap(err, "failed to decode issues from input JSON")
	}
	issues := make([]models.Issue, len(items))
	for i, item := range items {
		issues[i] = item.toModel()
	}
	w.Issues = issues
	return nil
}
