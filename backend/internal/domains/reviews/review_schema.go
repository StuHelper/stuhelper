package reviews

import (
	"reflect"

	"github.com/danielgtaylor/huma/v2"
)

// Keep nullable signed authors and the four grading scales in both generated clients.
func (a *routes) reviewSchema() {
	registry := a.Huma().OpenAPI().Components.Schemas
	for _, typ := range []reflect.Type{reflect.TypeFor[Review](), reflect.TypeFor[ReviewDetail]()} {
		schema := registry.Schema(typ, false, "")
		schema.Properties["author"] = &huma.Schema{OneOf: []*huma.Schema{schema.Properties["author"], {Type: "null"}}}
		schema.PrecomputeMessages()
	}
	grade := registry.Schema(reflect.TypeFor[Grade](), false, "")
	variant := func(scale string, value *huma.Schema) *huma.Schema {
		s := &huma.Schema{Type: "object", AdditionalProperties: false, Required: []string{"scale"},
			Properties: map[string]*huma.Schema{"scale": {Type: "string", Enum: []any{scale}}}}
		if value != nil {
			s.Properties["value"] = value
			s.Required = append(s.Required, "value")
		}
		return s
	}
	*grade = huma.Schema{OneOf: []*huma.Schema{
		variant("percent", &huma.Schema{Type: "integer", Minimum: new(0.0), Maximum: new(100.0)}),
		variant("five_level", &huma.Schema{Type: "string", Enum: []any{"excellent", "good", "medium", "pass", "fail"}}),
		variant("two_level", &huma.Schema{Type: "string", Enum: []any{"pass", "fail"}}),
		variant("withdrawn", nil),
	}}
	grade.PrecomputeMessages()
	for _, typ := range []reflect.Type{reflect.TypeFor[NewReview](), reflect.TypeFor[DraftPayload](), reflect.TypeOf(patchReviewInput{}.Body), reflect.TypeFor[EditReview](), reflect.TypeFor[Review](), reflect.TypeFor[ReviewDetail]()} {
		schema := registry.Schema(typ, false, "")
		items := schema.Properties["disclosures"].Items
		for _, key := range disclosureKeys {
			items.Enum = append(items.Enum, string(key))
		}
		items.PrecomputeMessages()
		schema.PrecomputeMessages()
	}
}
