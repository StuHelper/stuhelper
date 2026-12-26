package moderation

import (
	"context"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
)

// PolicyModule is the allowlist of publication points. Reports, appeals and
// moderation actions cannot be suppressed by content screening.
func PolicyModule(kind string) string {
	switch kind {
	case "review", "mentor", "review_reply", "review_append":
		return "reviews"
	case "community_post", "community_comment":
		return "community"
	case "group_submit":
		return "groups"
	case "resource":
		return "resources"
	case "profile_nickname":
		return "profiles"
	}
	return ""
}

type ContentPolicyEntry struct {
	ID          string `json:"id" format:"uuid"`
	School      string `json:"school"`
	ContentKind string `json:"content_kind"`
	Action      string `json:"action" enum:"allow,refer,reject"`
	Revision    int32  `json:"revision"`
	Term        string `json:"term,omitempty"`
	MatchMode   string `json:"match_mode,omitempty" enum:"contains,exact"`
}

type ContentPolicyDecision struct {
	Action  string               `json:"action" enum:"allow,refer,reject"`
	Reason  string               `json:"reason" enum:"default,rule,term"`
	Rule    *ContentPolicyEntry  `json:"rule,omitempty"`
	Matches []ContentPolicyEntry `json:"matches" nullable:"false"`
}

func NormalizeTerm(term string) string { return strings.ToLower(strings.TrimSpace(term)) }

// EvaluateContentPolicy uses one snapshot. Rules run most-specific first.
// Terms are cumulative and reject always wins. Exact matches apply to each
// field separately so e.g. a title is checked independently of the body.
func EvaluateContentPolicy(ctx context.Context, q *sqlc.Queries, school, kind, mode string, fields ...string) (ContentPolicyDecision, error) {
	result := ContentPolicyDecision{Action: "allow", Reason: "default", Matches: []ContentPolicyEntry{}}
	if mode == "pending" || mode == "flagged" {
		result.Action = "refer"
	}
	if mode == "reject" {
		result.Action = "reject"
	}
	rows, err := q.ContentPolicy(ctx, sqlc.ContentPolicyParams{School: school, Kind: kind})
	if err != nil {
		return ContentPolicyDecision{}, err
	}
	if len(rows) == 0 {
		return result, nil
	}
	normalized := make([]string, len(fields))
	for i, field := range fields {
		normalized[i] = NormalizeTerm(field)
	}
	for _, row := range rows {
		item := ContentPolicyEntry{ID: row.ID, School: row.School, ContentKind: row.ContentKind, Action: row.Action, Revision: row.Revision, Term: row.Term, MatchMode: row.MatchMode}
		if row.MatchMode == "" {
			if result.Rule == nil {
				result.Rule = &item
				result.Action, result.Reason = row.Action, "rule"
			}
			continue
		}
		for _, s := range normalized {
			if (row.MatchMode == "exact" && s == row.Term) || (row.MatchMode == "contains" && strings.Contains(s, row.Term)) {
				result.Matches = append(result.Matches, item)
				break
			}
		}
	}
	for _, hit := range result.Matches {
		if result.Action != "reject" || hit.Action == "reject" {
			result.Action, result.Reason = hit.Action, "term"
		}
	}
	return result, nil
}

// PreviewPolicy shares the read-only decision path with publication.
func PreviewPolicy(ctx context.Context, q *sqlc.Queries, school, kind, mode, title, body string) (ContentPolicyDecision, error) {
	return EvaluateContentPolicy(ctx, q, school, kind, mode, title, body)
}
