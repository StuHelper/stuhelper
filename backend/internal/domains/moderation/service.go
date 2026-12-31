package moderation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
)

var ErrConflict = errors.New("stale moderation task")

type Task struct {
	SchoolID         string     `json:"-"`
	OriginalActor    string     `json:"-"`
	AppealDecisionID string     `json:"appeal_decision_id,omitempty" format:"uuid"`
	DecisionID       string     `json:"decision_id,omitempty" format:"uuid"`
	Direct           bool       `json:"-"`
	ID               string     `json:"id" format:"uuid"`
	TicketNo         string     `json:"ticket_no" pattern:"^RV[0-9]{12}$"`
	School           string     `json:"school"`
	Campus           string     `json:"campus"`
	Module           string     `json:"module"`
	GroupID          string     `json:"group_id"`
	ContentKind      string     `json:"content_kind"`
	TargetID         string     `json:"target_id" format:"uuid"`
	TargetRevision   int32      `json:"target_revision"`
	State            string     `json:"state" enum:"waiting,decided,failed"`
	Category         string     `json:"category"`
	Reason           string     `json:"reason"`
	DecisionAction   string     `json:"decision_action"`
	DecisionReason   string     `json:"decision_reason"`
	DecidedAt        *time.Time `json:"decided_at,omitempty"`
	Revision         int32      `json:"revision"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	Payload          []byte     `json:"-"`
}

type ModerationSection struct {
	ID    string            `json:"id" format:"uuid"`
	Slug  string            `json:"slug"`
	Names map[string]string `json:"names"`
}

type Preview struct {
	Section                *ModerationSection `json:"section,omitempty"`
	AuthorRevealPath       string             `json:"author_reveal_path,omitempty"`
	AuthorRevealPermission string             `json:"author_reveal_permission,omitempty"`
	OriginalBody           string             `json:"original_body,omitempty"`
	Fields                 []Field            `json:"fields,omitempty"`
	Attachments            []Attachment       `json:"attachments,omitempty"`
	Title                  string             `json:"title"`
	Body                   string             `json:"body"`
	State                  string             `json:"state"`
	ShortCode              string             `json:"short_code"`
	ProposedBody           string             `json:"proposed_body,omitempty"`
}

type Decision struct {
	Action   string `json:"action" enum:"approve,reject,hide,remove,restore,feature,unfeature"`
	Category string `json:"category,omitempty" maxLength:"80"`
	Reason   string `json:"reason,omitempty" maxLength:"500"`
}

type ModerationAppealMessage struct {
	ID        string    `json:"id" format:"uuid"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type TaskDetail struct {
	Task
	Messages []ModerationAppealMessage `json:"messages,omitempty"`
	Preview  Preview                   `json:"preview"`
}

func Enqueue(ctx context.Context, tx pgx.Tx, args sqlc.QueueTaskParams) (string, error) {
	id, _, err := EnqueueWithTicket(ctx, tx, args)
	return id, err
}

// EnqueueParams describes a moderation task enqueued inside a caller's transaction.
type EnqueueParams struct {
	Ticket           string
	SchoolID         string
	Campus           string
	Module           string
	GroupID          string
	Kind             string
	TargetID         string
	Revision         int32
	ReporterID       string
	Category         string
	Reason           string
	Payload          []byte
	SearchText       string
	AppealDecisionID string
}

// EnqueueInput converts a public SDK input and delegates to EnqueueWithTicket.
func EnqueueInput(ctx context.Context, tx pgx.Tx, in EnqueueParams) (string, string, error) {
	return EnqueueWithTicket(ctx, tx, sqlc.QueueTaskParams{
		Ticket:           in.Ticket,
		Sid:              in.SchoolID,
		Campus:           in.Campus,
		Module:           in.Module,
		GroupID:          in.GroupID,
		Kind:             in.Kind,
		Target:           in.TargetID,
		Revision:         in.Revision,
		Reporter:         in.ReporterID,
		Category:         in.Category,
		Reason:           in.Reason,
		Payload:          in.Payload,
		SearchText:       in.SearchText,
		AppealDecisionID: in.AppealDecisionID,
	})
}

// EnqueueWithTicket returns the final ticket even when a collision required
// retrying the insert. The caller owns the transaction.
func EnqueueWithTicket(ctx context.Context, tx pgx.Tx, args sqlc.QueueTaskParams) (string, string, error) {
	if args.GroupID == "" {
		args.GroupID = "*"
	}
	if strings.HasSuffix(args.Kind, "_appeal") {
		id, err := sqlc.New(tx).AppealDecision(ctx, sqlc.AppealDecisionParams{
			Module: args.Module, Target: args.Target, Sid: args.Sid, Revision: args.Revision,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrConflict
		}
		if err != nil {
			return "", "", err
		}
		args.AppealDecisionID = id
	}
	if args.Payload == nil {
		args.Payload = []byte("{}")
	}
	id, err := number.Insert(ctx, tx, "moderation_tasks_ticket_no_key", number.Ticket, func(sp pgx.Tx, ticket string) (string, error) {
		args.Ticket = ticket
		return sqlc.New(sp).QueueTask(ctx, args)
	})
	if err != nil {
		return "", "", err
	}
	return id, args.Ticket, nil
}

func Get(ctx context.Context, tx pgx.Tx, id string) (Task, error) {
	row, err := sqlc.New(tx).ModerationTask(ctx, id)
	var task Task
	if err == nil {
		err = json.Unmarshal(row.Task, &task)
		task.Payload = row.Payload
		task.SchoolID, task.OriginalActor, task.DecisionID = row.SchoolID, row.OriginalActor, row.DecisionID
	}
	return task, err
}

func List(ctx context.Context, q *sqlc.Queries, args sqlc.ModerationTasksParams) ([]Task, error) {
	rows, err := q.ModerationTasks(ctx, args)
	if err != nil {
		return nil, err
	}
	tasks := make([]Task, len(rows))
	for i, b := range rows {
		if err = json.Unmarshal(b, &tasks[i]); err != nil {
			return nil, err
		}
	}
	return tasks, nil
}

// A dismissal never creates another appeal right. Only a decision that
// actually sanctioned the target can be the subject of an appeal.
func adverse(t Task, d Decision, revision int32, state string) bool {
	// Append decisions affect only the append. The returned state belongs
	// to its parent, which may have changed while the append was waiting.
	if t.ContentKind == "review_append" || d.Action == "reject" &&
		(strings.HasSuffix(t.ContentKind, "_report") || t.ContentKind == "wiki_submit") {
		return false
	}
	return t.AppealDecisionID == "" && revision > t.TargetRevision && (state == "hidden" || state == "removed")
}

func Complete(ctx context.Context, tx pgx.Tx, t Task, d Decision, actor string, revision int32, state string) (string, error) {
	id, err := sqlc.New(tx).CompleteTask(ctx, sqlc.CompleteTaskParams{ID: t.ID, Expected: t.Revision, Action: d.Action, Reason: d.Reason, Category: d.Category, Actor: actor, AppliedRevision: revision, Adverse: adverse(t, d, revision, state)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrConflict
	}
	return id, err
}

func RecordDirect(ctx context.Context, tx pgx.Tx, t Task, d Decision, actor string, revision int32, state string) (string, error) {
	return sqlc.New(tx).DirectModerationDecision(ctx, sqlc.DirectModerationDecisionParams{
		Sid: t.SchoolID, Module: t.Module, Kind: t.ContentKind, Target: t.TargetID, Revision: t.TargetRevision,
		Action: d.Action, Category: d.Category, Reason: d.Reason, Actor: actor, AppliedRevision: revision, Adverse: adverse(t, d, revision, state),
	})
}

// Favorable describes the effect on the content owner, not the reporter.
func Favorable(kind, action string) bool {
	switch action {
	case "restore", "feature", "pin", "unlock":
		return true
	case "approve":
		return !strings.HasSuffix(kind, "_report") && !strings.HasSuffix(kind, "_complaint")
	case "reject":
		return strings.HasSuffix(kind, "_report")
	}
	return false
}

type KindSpec struct {
	Kind         string   `json:"kind"`
	Module       string   `json:"module"`
	Actions      []string `json:"actions" nullable:"false"`
	BatchActions []string `json:"batch_actions" nullable:"false"`
	QuickApprove string   `json:"quick_approve"`
	QuickReject  string   `json:"quick_reject"`
	QuickHide    string   `json:"quick_hide"`
	ProposalMode string   `json:"proposal_mode" enum:"none,append,replace"`
}
type Field struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type Attachment struct {
	Width    int32  `json:"width,omitempty"`
	Height   int32  `json:"height,omitempty"`
	Filename string `json:"filename"`
	MIME     string `json:"mime_type"`
	Size     int64  `json:"size_bytes"`
	URL      string `json:"preview_url,omitempty"`
}

// ViolationCategories defines the public contract order.
var ViolationCategories = []string{
	"illegal_content", "pornography", "gambling_drugs", "fraud", "violence_threat", "minors_harm",
	"personal_attack", "harassment_discrimination", "defamation_rumor", "privacy_leak", "impersonation",
	"copyright", "other_ip", "academic_integrity", "leaked_exam", "fake_review", "wrong_teacher",
	"wrong_info", "spam", "malware", "duplicate", "low_quality", "author_update", "other",
}

var categoryCodes = func() map[string]string {
	codes := make(map[string]string, len(ViolationCategories))
	for _, code := range ViolationCategories {
		codes[code] = code
	}
	return codes
}()

// CategoryCode excludes free text from report categories and decision notices.
func CategoryCode(v string) string { return categoryCodes[v] }
