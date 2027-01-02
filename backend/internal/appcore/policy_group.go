package appcore

import (
	"encoding/json"
	"maps"
)

// PolicyField describes one editor control. The enclosing policy owns the revision.
type PolicyField struct {
	Key     string   `json:"key"`
	Title   string   `json:"title"`
	Kind    string   `json:"kind"`
	Min     *int     `json:"min,omitempty"`
	Max     *int     `json:"max,omitempty"`
	Choices []string `json:"choices,omitempty"`
}

func Field[T any](group, name string, s Spec[T]) Spec[T] {
	s.d.group, s.d.field = group, name
	return s
}

type recordSpec struct {
	d        Descriptor
	fields   map[string]Definition
	validate func(map[string]any) bool
}

func (s recordSpec) Describe() Descriptor {
	d := s.d
	d.Default = maps.Clone(d.Default.(map[string]any))
	return d
}

func (s recordSpec) decode(b []byte) (any, error) {
	var raw map[string]json.RawMessage
	if json.Unmarshal(b, &raw) != nil || raw == nil || (s.validate != nil && len(raw) != len(s.fields)) {
		return nil, Invalid()
	}
	values := map[string]any{}
	for name, data := range raw {
		field, ok := s.fields[name]
		if !ok {
			return nil, Invalid()
		}
		v, err := field.decode(data)
		if err != nil {
			return nil, err
		}
		values[name] = v
	}
	if s.validate != nil && !s.validate(values) {
		return nil, Invalid()
	}
	return values, nil
}

// AddGroup groups independently typed settings. A sparse school override inherits
// absent fields from the global row. Atomic groups supply a cross-field validator.
func (r *Registry) AddGroup(validate func(map[string]any) bool, fields ...Definition) {
	first := fields[0].Describe()
	key := first.group
	defaults := map[string]any{}
	s := recordSpec{d: Descriptor{Key: key, Kind: "record", School: first.School, Title: "policy." + key + ".title", Description: "policy." + key + ".description", Default: defaults}, fields: map[string]Definition{}, validate: validate}
	for _, field := range fields {
		d := field.Describe()
		if key == "" || d.group != key || d.School != first.School || d.field == "" || s.fields[d.field] != nil {
			panic("invalid policy group")
		}
		s.fields[d.field] = field
		defaults[d.field] = d.Default
		s.d.Fields = append(s.d.Fields, PolicyField{Key: d.field, Kind: d.Kind, Title: d.Title, Min: d.Min, Max: d.Max, Choices: d.Choices})
	}
	if validate != nil && !validate(defaults) {
		panic("invalid policy group defaults")
	}
	r.Add(s)
}
