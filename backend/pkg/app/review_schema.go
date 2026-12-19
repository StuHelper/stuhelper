package app

import (
	"reflect"

	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/danielgtaylor/huma/v2"
)

// The accepted value depends on the grading scale. Keep the union in Huma
// so validation and both generated clients see the same four shapes.
func (a *API) gradeSchema() {
	registry := a.huma.OpenAPI().Components.Schemas
	grade := registry.Schema(reflect.TypeFor[reviews.Grade](), false, "")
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
	for _, typ := range []reflect.Type{reflect.TypeFor[reviews.NewReview](), reflect.TypeFor[reviews.DraftPayload](), reflect.TypeOf(patchReviewInput{}.Body)} {
		schema := registry.Schema(typ, false, "")
		schema.Properties["disclosures"].Items.MaxLength = new(reviews.DisclosureLimit)
		schema.PrecomputeMessages()
	}
}
