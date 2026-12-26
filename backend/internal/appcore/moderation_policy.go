package appcore

import (
	"context"
	"errors"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

const (
	policyPath          = moderationPath + "/policies/{school_scope}"
	configureModeration = "moderation.configure"
)

// ScreenContent translates the shared decision into a domain publication
// state. Only administrators may see which terms were responsible.
func ScreenContent(ctx context.Context, tx pgx.Tx, school, kind, mode string, fields ...string) (string, error) {
	result, err := moderation.EvaluateContentPolicy(ctx, sqlc.New(tx), school, kind, mode, fields...)
	if err != nil {
		return "", err
	}
	if result.Reason == "default" {
		return mode, nil
	}
	switch result.Action {
	case "reject":
		return "", Invalid()
	case "refer":
		return "pending", nil
	default:
		return "published", nil
	}
}

type ModerationPolicyScope struct {
	School string `path:"school_scope" pattern:"^([a-z0-9][a-z0-9-]{1,47}|[*])$" doc:"School slug or * for global defaults"`
}

func (s ModerationPolicyScope) AuthorizationScope() Scope { return SchoolScope(s.School) }

type ModerationPolicyValue struct {
	ContentKind string `json:"content_kind" minLength:"1" maxLength:"64"`
	Action      string `json:"action" enum:"allow,refer,reject"`
	Term        string `json:"term,omitempty" minLength:"1" maxLength:"100"`
	MatchMode   string `json:"match_mode,omitempty" enum:"exact,contains"`
	ReasonInput
}

type ModerationPolicyKey struct {
	ModerationPolicyScope
	Key string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
}

type policyMutation struct {
	ModerationPolicyKey
	ModerationPolicyValue
	ID        string
	Expected  int32
	TermEntry bool
	Operation string
}

func registerModerationPolicy(a *API) {
	policy := AdminPolicy(configureModeration, ScopeScoped)
	Register(a, op("POST", policyPath+"/preview", "previewModerationPolicy"), policy, func(ctx context.Context, in *struct {
		ModerationPolicyScope
		Body struct {
			ContentKind string `json:"content_kind" minLength:"1" maxLength:"64"`
			Title       string `json:"title,omitempty" maxLength:"500"`
			Body        string `json:"body" maxLength:"20000"`
		}
	}) (*output[moderation.ContentPolicyDecision], error) {
		kind := in.Body.ContentKind
		module := moderation.PolicyModule(kind)
		if module == "" || module == "profiles" && in.School != "*" {
			return nil, Invalid()
		}
		if in.School != "*" {
			ok, err := a.Queries().ActiveSchoolExists(ctx, in.School)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, NotFound()
			}
		}
		mode := "published"
		if spec, ok := a.store.registry.defs[module+".default_moderation_mode"].(Spec[string]); ok {
			snapshot, err := a.store.Snapshot(ctx, in.School, spec)
			if err != nil {
				return nil, err
			}
			mode, _ = PolicyValue(snapshot, spec)
		}
		return moderationOutput(moderation.PreviewPolicy(ctx, a.Queries(), in.School, kind, mode, in.Body.Title, in.Body.Body))
	})
	for _, entry := range []struct {
		path, name string
		term       bool
	}{
		{"/rules", "ModerationRule", false}, {"/terms", "ModerationTerm", true},
	} {
		path := policyPath + entry.path
		Register(a, op("GET", path, "list"+entry.name+"s"), policy, func(ctx context.Context, in *ModerationPolicyScope) (*output[[]moderation.ContentPolicyEntry], error) {
			result := []moderation.ContentPolicyEntry{}
			if entry.term {
				rows, err := a.Queries().ListModerationTerms(ctx, in.School)
				if err != nil {
					return nil, err
				}
				for _, r := range rows {
					result = append(result, moderation.ContentPolicyEntry(r))
				}
			} else {
				rows, err := a.Queries().ListModerationRules(ctx, in.School)
				if err != nil {
					return nil, err
				}
				for _, r := range rows {
					result = append(result, ruleEntry(r))
				}
			}
			return moderationOutput(result, nil)
		})
		Register(a, op("POST", path, "create"+entry.name), policy, func(ctx context.Context, in *struct {
			ModerationPolicyKey
			Body ModerationPolicyValue
		}) (*output[moderation.ContentPolicyEntry], error) {
			return a.changeModerationPolicy(ctx, policyMutation{ModerationPolicyKey: in.ModerationPolicyKey, ModerationPolicyValue: in.Body, TermEntry: entry.term, Operation: "create"})
		})
		Register(a, op("PUT", path+"/{id}", "update"+entry.name), policy, func(ctx context.Context, in *struct {
			ModerationPolicyKey
			ResourceID
			Body struct {
				ModerationPolicyValue
				ExpectedRevision
			}
		}) (*output[moderation.ContentPolicyEntry], error) {
			return a.changeModerationPolicy(ctx, policyMutation{ModerationPolicyKey: in.ModerationPolicyKey, ModerationPolicyValue: in.Body.ModerationPolicyValue, TermEntry: entry.term, Operation: "update", ID: in.ID, Expected: in.Body.Expected})
		})
		Register(a, op("DELETE", path+"/{id}", "delete"+entry.name), policy, func(ctx context.Context, in *struct {
			ModerationPolicyKey
			ResourceID
			Body struct {
				ExpectedRevision
				ReasonInput
			}
		}) (*output[moderation.ContentPolicyEntry], error) {
			return a.changeModerationPolicy(ctx, policyMutation{ModerationPolicyKey: in.ModerationPolicyKey, ModerationPolicyValue: ModerationPolicyValue{ReasonInput: in.Body.ReasonInput}, TermEntry: entry.term, Operation: "delete", ID: in.ID, Expected: in.Body.Expected})
		})
	}
}

func ruleEntry(r sqlc.ListModerationRulesRow) moderation.ContentPolicyEntry {
	return moderation.ContentPolicyEntry{ID: r.ID, School: r.School, ContentKind: r.ContentKind, Action: r.Action, Revision: r.Revision}
}

func (a *API) changeModerationPolicy(ctx context.Context, m policyMutation) (*output[moderation.ContentPolicyEntry], error) {
	m.Reason = strings.TrimSpace(m.Reason)
	if m.Reason == "" && !Current(ctx).IsSuperAdmin {
		return nil, Invalid()
	}
	m.Term = moderation.NormalizeTerm(m.Term)
	if m.Operation != "delete" {
		module := moderation.PolicyModule(m.ContentKind)
		if m.ContentKind != "*" && module == "" || module == "profiles" && m.School != "*" {
			return nil, Invalid()
		}
		if m.TermEntry {
			if m.Term == "" || m.MatchMode == "" || m.Action == "allow" {
				return nil, Invalid()
			}
		} else if m.Term != "" || m.MatchMode != "" {
			return nil, Invalid()
		}
	}
	actor := Current(ctx).ID
	kind := "moderation_rule"
	if m.TermEntry {
		kind = "moderation_term"
	}
	var before *moderation.ContentPolicyEntry
	opts := ReplayOptions{Pool: a.Pool(), Key: m.Key, Scope: configureModeration + ":" + actor, Request: m, Authorize: func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if m.School != "*" {
			if _, err := q.LockSchoolShare(ctx, m.School); err != nil {
				return err
			}
		}
		if m.ID != "" {
			var value moderation.ContentPolicyEntry
			var err error
			if m.TermEntry {
				var r sqlc.LockModerationTermRow
				r, err = q.LockModerationTerm(ctx, sqlc.LockModerationTermParams{School: m.School, ID: m.ID})
				value = moderation.ContentPolicyEntry(r)
			} else {
				var r sqlc.LockModerationRuleRow
				r, err = q.LockModerationRule(ctx, sqlc.LockModerationRuleParams{School: m.School, ID: m.ID})
				value = ruleEntry(sqlc.ListModerationRulesRow(r))
			}
			// A successful delete may be replayed even though the row is gone.
			if err == nil {
				before = &value
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		_, err := AuthorizeInTx(ctx, tx, configureModeration, m.AuthorizationScope(), m.Reason)
		return err
	}}
	return moderationOutput(RunAuthorized(ctx, opts, func(tx pgx.Tx) (moderation.ContentPolicyEntry, error) {
		var value moderation.ContentPolicyEntry
		if m.ID != "" && before == nil {
			return value, NotFound()
		}
		if before != nil && before.Revision != m.Expected {
			return value, Conflict()
		}
		value, err := m.apply(ctx, sqlc.New(tx), before)
		if err != nil {
			return value, err
		}
		event := AuditEvent{Action: kind + "." + m.Operation, Kind: kind, Target: value.ID, Scope: m.AuthorizationScope(), Reason: m.Reason}
		if before != nil {
			event.Before = *before
		}
		if m.Operation != "delete" {
			event.After = value
		}
		return value, InsertAudit(ctx, tx, actor, event)
	}))
}

func (m policyMutation) apply(ctx context.Context, q *sqlc.Queries, before *moderation.ContentPolicyEntry) (moderation.ContentPolicyEntry, error) {
	if m.Operation == "delete" {
		params := sqlc.DeleteModerationRuleParams{ID: m.ID, School: m.School, Expected: m.Expected}
		var n int64
		var err error
		if m.TermEntry {
			n, err = q.DeleteModerationTerm(ctx, sqlc.DeleteModerationTermParams(params))
		} else {
			n, err = q.DeleteModerationRule(ctx, params)
		}
		if err == nil && n != 1 {
			err = Conflict()
		}
		return *before, err
	}
	if m.TermEntry {
		if before == nil {
			r, err := q.CreateModerationTerm(ctx, sqlc.CreateModerationTermParams{School: m.School, Kind: m.ContentKind, Action: m.Action, Term: m.Term, MatchMode: m.MatchMode})
			return moderation.ContentPolicyEntry(r), err
		}
		r, err := q.UpdateModerationTerm(ctx, sqlc.UpdateModerationTermParams{ID: m.ID, Expected: m.Expected, School: m.School, Kind: m.ContentKind, Action: m.Action, Term: m.Term, MatchMode: m.MatchMode})
		return moderation.ContentPolicyEntry(r), err
	}
	if before == nil {
		r, err := q.CreateModerationRule(ctx, sqlc.CreateModerationRuleParams{School: m.School, Kind: m.ContentKind, Action: m.Action})
		return ruleEntry(sqlc.ListModerationRulesRow(r)), err
	}
	r, err := q.UpdateModerationRule(ctx, sqlc.UpdateModerationRuleParams{ID: m.ID, Expected: m.Expected, School: m.School, Kind: m.ContentKind, Action: m.Action})
	return ruleEntry(sqlc.ListModerationRulesRow(r)), err
}

type ModerationMessageReceipt struct {
	ID string `json:"id" format:"uuid"`
}

func registerAppealMessages(a *API) {
	const operation = "appendModerationAppealMessage"
	Register(a, op("POST", "/api/v1/moderation/appeals/{id}/messages", operation), RoutePolicy{Auth: Member, Guard: Protected, Cache: CacheNoStore, Consent: Required}, func(ctx context.Context, in *struct {
		ResourceID
		Key  string `header:"Idempotency-Key" required:"true"`
		Body struct {
			Body string `json:"body" minLength:"1" maxLength:"2000"`
		}
	}) (*output[ModerationMessageReceipt], error) {
		uid := Current(ctx).ID
		body := strings.TrimSpace(in.Body.Body)
		if body == "" {
			return nil, Invalid()
		}
		var appeal sqlc.LockOwnedAppealRow
		opts := UserReplay(ctx, ReplayOptions{Pool: a.Pool(), Scope: operation + ":" + uid, Key: in.Key, Request: in, Authorize: func(tx pgx.Tx) error {
			var err error
			appeal, err = sqlc.New(tx).LockOwnedAppeal(ctx, sqlc.LockOwnedAppealParams{ID: in.ID, Uid: uid})
			if err != nil {
				return err
			}
			if prob := a.CheckGuardScope(ctx, operation, appeal.School); prob != nil {
				return prob
			}
			return nil
		}}, UserActiveOnly)
		return moderationOutput(RunAuthorized(ctx, opts, func(tx pgx.Tx) (ModerationMessageReceipt, error) {
			if appeal.State != "waiting" {
				return ModerationMessageReceipt{}, Conflict()
			}
			id, err := sqlc.New(tx).AddAppealMessage(ctx, sqlc.AddAppealMessageParams{Task: in.ID, Body: body})
			return ModerationMessageReceipt{ID: id}, err
		}))
	})
}
