package app

import (
	"reflect"

	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/danielgtaylor/huma/v2"
)

// Keep nullable signed authors and the four grading scales in both generated clients.
func (a *routes) reviewSchema() {
	registry := a.Huma().OpenAPI().Components.Schemas
	for _, typ := range []reflect.Type{reflect.TypeFor[reviews.Review](), reflect.TypeFor[reviews.ReviewDetail](), reflect.TypeFor[community.CommunityComment](), reflect.TypeFor[community.CommunityPost]()} {
		schema := registry.Schema(typ, false, "")
		schema.Properties["author"] = &huma.Schema{OneOf: []*huma.Schema{schema.Properties["author"], {Type: "null"}}}
		if typ == reflect.TypeFor[community.CommunityPost]() {
			// Redacted posts expose only stable identifiers and the unavailable reason.
			full := *schema
			delete(full.Properties, "unavailable_reason")
			*schema = huma.Schema{OneOf: []*huma.Schema{&full, registry.Schema(reflect.TypeFor[community.UnavailablePost](), true, "")}}
		}
		schema.PrecomputeMessages()
	}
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
