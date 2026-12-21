package community

import (
	"reflect"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
)

func communitySchema(a *appcore.API) {
	registry := a.Huma().OpenAPI().Components.Schemas
	for _, typ := range []reflect.Type{reflect.TypeFor[CommunityComment](), reflect.TypeFor[CommunityPost]()} {
		schema := registry.Schema(typ, false, "")
		schema.Properties["author"] = &huma.Schema{OneOf: []*huma.Schema{schema.Properties["author"], {Type: "null"}}}
		if typ == reflect.TypeFor[CommunityPost]() {
			// Redacted posts expose only stable identifiers and the unavailable reason.
			full := *schema
			*schema = huma.Schema{OneOf: []*huma.Schema{&full, registry.Schema(reflect.TypeFor[UnavailablePost](), true, "")}}
		}
		schema.PrecomputeMessages()
	}
}
