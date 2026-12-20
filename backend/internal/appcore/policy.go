package appcore

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sort"
)

type Descriptor struct {
	Key         string   `json:"key"`
	Kind        string   `json:"kind"`
	School      bool     `json:"school"`
	Default     any      `json:"default"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Choices     []string `json:"choices,omitempty"`
	Min         *int     `json:"min,omitempty"`
	Max         *int     `json:"max,omitempty"`
}

type Definition interface {
	Describe() Descriptor
	decode([]byte) (any, error)
}

type Spec[T any] struct {
	d     Descriptor
	check func(T) bool
}

func (s Spec[T]) Describe() Descriptor {
	d := s.d
	d.Choices = slices.Clone(d.Choices)
	if list, ok := d.Default.([]string); ok {
		d.Default = slices.Clone(list)
	}
	return d
}

func (s Spec[T]) decode(b []byte) (any, error) {
	var v *T
	if json.Unmarshal(b, &v) != nil || v == nil || !s.check(*v) {
		return nil, Invalid()
	}
	return *v, nil
}

func spec[T any](key, kind string, school bool, def T, check func(T) bool) Spec[T] {
	if key == "" || !check(def) {
		panic("Invalid policy default")
	}
	return Spec[T]{Descriptor{Key: key, Kind: kind, School: school, Default: def, Title: "policy." + key + ".title", Description: "policy." + key + ".description"}, check}
}

func BoolSpec(key string, school, def bool) Spec[bool] {
	return spec(key, "bool", school, def, func(bool) bool { return true })
}

func IntSpec(key string, school bool, def, min, max int) Spec[int] {
	s := spec(key, "int", school, def, func(i int) bool { return i >= min && i <= max })
	minVal, maxVal := min, max
	s.d.Min, s.d.Max = &minVal, &maxVal
	return s
}

func StringSpec(key string, school bool, def string, choices ...string) Spec[string] {
	choices = slices.Clone(choices)
	s := spec(key, "enum", school, def, func(v string) bool { return slices.Contains(choices, v) })
	s.d.Choices = choices
	return s
}

func StringListSpec(key string, school bool, def []string, choices ...string) Spec[[]string] {
	choices = slices.Clone(choices)
	s := spec(key, "list", school, slices.Clone(def), func(v []string) bool {
		for _, item := range v {
			if !slices.Contains(choices, item) {
				return false
			}
		}
		return true
	})
	s.d.Choices = choices
	return s
}

type Registry struct {
	defs   map[string]Definition
	frozen bool
}

var (
	ReviewMode   = StringSpec("reviews.default_moderation_mode", true, "published", "published", "pending", "flagged")
	MinReviews   = IntSpec("reviews.min_reviews_for_rating", true, 3, 1, 50)
	EditMinutes  = IntSpec("reviews.edit_window_minutes", true, 30, 0, 1440)
	Registration = BoolSpec("site.registration_enabled", false, true)
	ClosureDays  = IntSpec("account.closure_cooling_days", false, 15, 1, 90)
	TermsVersion = spec("legal.current_terms_version", "text", false, "2026-01", regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,39}$`).MatchString)
	RenameDays   = IntSpec("profile.username_change_cooldown_days", false, 30, 0, 365)
)

func NewRegistry() *Registry {
	r := &Registry{defs: map[string]Definition{}}
	r.Add(Registration)
	r.Add(TermsVersion)
	r.Add(RenameDays)
	r.Add(ReviewMode)
	r.Add(MinReviews)
	r.Add(EditMinutes)
	r.Add(ClosureDays)
	return r
}

func (r *Registry) Add(s Definition) {
	k := s.Describe().Key
	if r.frozen || r.defs[k] != nil {
		panic("frozen or duplicate policy: " + k)
	}
	r.defs[k] = s
}

func (r *Registry) Freeze() { r.frozen = true }

func (r *Registry) all() []Definition {
	defs := make([]Definition, 0, len(r.defs))
	for _, s := range r.defs {
		defs = append(defs, s)
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].Describe().Key < defs[j].Describe().Key })
	return defs
}

func GlobalPolicy[T any](ctx context.Context, store *Store, spec Spec[T]) (T, error) {
	snapshot, err := store.Snapshot(ctx, "", spec)
	if err != nil {
		var zero T
		return zero, err
	}
	value, ok := PolicyValue(snapshot, spec)
	if !ok {
		return value, errors.New("Invalid policy type")
	}
	return value, nil
}

// PolicyValue returns false for a missing key or a mismatched definition.
func PolicyValue[T any](snapshot []Policy, spec Spec[T]) (T, bool) {
	for _, p := range snapshot {
		if p.Key == spec.d.Key {
			v, ok := p.Effective.(T)
			return v, ok
		}
	}
	var zero T
	return zero, false
}
