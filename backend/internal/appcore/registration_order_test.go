package appcore

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type valueChannels struct {
	CommunityExtensionHook
	specs []CommunityChannelSpec
}

func (v valueChannels) Channels() []CommunityChannelSpec { return v.specs }

func TestCommunityValueRegistrationIsAtomic(t *testing.T) {
	a := NewAPI(Config{})
	v := valueChannels{specs: []CommunityChannelSpec{
		{Zone: "square", Channel: "seminar", LinkedKinds: []string{"campus_event"}},
		{Zone: "mutual_aid", Channel: "outing", LinkedKinds: []string{"campus_event"}},
	}}
	if err := a.RegisterCommunityExtension(v); err != nil {
		t.Fatal(err)
	}
	if len(a.CommunityChannels()) != 2 || a.CommunityExtensionForKind("campus_event") == nil {
		t.Fatal("missing registration")
	}
	v.specs = []CommunityChannelSpec{{Zone: "square", Channel: "conflict", LinkedKinds: []string{"unused_kind", "campus_event"}}}
	if err := a.RegisterCommunityExtension(v); err == nil || a.ValidateCommunityChannel("square", "conflict") || a.CommunityExtensionForKind("unused_kind") != nil {
		t.Fatal("partial registration")
	}
}

type lockObserver struct {
	ModerationHandler
	name  string
	calls *[]string
}

func (h *lockObserver) Register(*API)          {}
func (h *lockObserver) Capability() string     { return h.name }
func (h *lockObserver) Module() string         { return h.name }
func (h *lockObserver) ContentKinds() []string { return []string{h.name} }
func (h *lockObserver) KindSpecs() []ModerationKindSpec {
	return []ModerationKindSpec{{Kind: h.name, Module: h.name, Actions: []string{"approve"}}}
}
func (h *lockObserver) CloseAccount(context.Context, pgx.Tx, string) error {
	*h.calls = append(*h.calls, h.name)
	return nil
}
func (h *lockObserver) LockTargets(_ context.Context, _ pgx.Tx, ids []string) error {
	*h.calls = append(*h.calls, h.name)
	if !slices.IsSorted(ids) || len(slices.Compact(slices.Clone(ids))) != len(ids) {
		panic("unsorted or duplicate target IDs")
	}
	return nil
}
func TestMixedModerationUsesClosureOrder(t *testing.T) {
	var calls []string
	c, b := &lockObserver{name: "community_post", calls: &calls}, &lockObserver{name: "addon_material", calls: &calls}
	a, err := New(func(Config) []Extension { return []Extension{c} }, b).Build(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := runContentHooks(nil, a.extensions, func(h ClosureCleaner, tx pgx.Tx) error { return h.CloseAccount(t.Context(), tx, "") }); err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(calls)
	for _, first := range []bool{true, false} {
		tasks := []ModerationTask{{ContentKind: b.name, TargetID: "2"}, {ContentKind: c.name, TargetID: "2"}, {ContentKind: b.name, TargetID: "1"}, {ContentKind: c.name, TargetID: "2"}}
		if first {
			slices.Reverse(tasks)
		}
		calls = nil
		if err := a.LockTargets(t.Context(), nil, tasks); err != nil || len(want) != 2 || !slices.Equal(calls, want) {
			t.Fatalf("locks=%v cleanup=%v err=%v", calls, want, err)
		}
	}
}

func TestModerationSummaryEmptyBatchActions(t *testing.T) {
	a := NewAPI(Config{})
	h := &lockObserver{name: "note"}
	if err := a.RegisterModeration(h); err != nil {
		t.Fatal(err)
	}
	summary := ModerationSummary{Kinds: []ModerationKindSpec{a.specs[h.name]}}
	data, err := json.Marshal(summary)
	if err != nil || !strings.Contains(string(data), `"batch_actions":[]`) {
		t.Fatalf("empty batch actions: %s, %v", data, err)
	}
}
