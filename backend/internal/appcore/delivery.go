package appcore

import "github.com/danielgtaylor/huma/v2"

type DeliveryPurpose string

const (
	DeliveryPublicCacheable DeliveryPurpose = "public_cacheable"
	DeliveryExplicitExport  DeliveryPurpose = "explicit_export"
	DeliveryMemoryOnly      DeliveryPurpose = "memory_only"

	DeliveryHeader     = "X-StuHelper-Delivery-Purpose"
	StreamStatusHeader = "X-StuHelper-Stream-Status"
	deliveryExtension  = "x-delivery-purpose"
)

// FullStreamHeader lets hosts without an early HTTP status verify that
// the server selected the complete 200 stream before consuming its chunks.
func FullStreamHeader() *huma.Param {
	return &huma.Param{
		Description: "Full, successful stream. Never set on errors, redirects or range responses.",
		Schema:      &huma.Schema{Type: "string", Enum: []any{"200"}},
	}
}

func (DeliveryPurpose) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Ref: "#/components/schemas/DeliveryPurpose"}
}

// Tighten combines independently authorized members. Unknown policies fail closed.
func (p DeliveryPurpose) Tighten(other DeliveryPurpose) DeliveryPurpose {
	switch p {
	case DeliveryPublicCacheable, DeliveryExplicitExport:
		switch other {
		case DeliveryPublicCacheable:
			return p
		case DeliveryExplicitExport:
			return DeliveryExplicitExport
		}
	}
	return DeliveryMemoryOnly
}

// MediaOperation declares the most permissive purpose this route can issue.
// The final response can be stricter, including on ranges and signed redirects.
func MediaOperation(op huma.Operation, purpose DeliveryPurpose) huma.Operation {
	if op.Extensions == nil {
		op.Extensions = map[string]any{}
	}
	op.Extensions[deliveryExtension] = purpose
	for code, r := range op.Responses {
		if code != "200" && code != "206" && code != "307" {
			continue
		}
		if r.Headers == nil {
			r.Headers = map[string]*huma.Param{}
		}
		r.Headers[DeliveryHeader] = &huma.Param{Required: true, Description: "Final delivery purpose. Cache-Control: no-store always prohibits reuse.", Schema: &huma.Schema{Ref: "#/components/schemas/DeliveryPurpose"}}
	}
	return op
}

func SetDeliveryPurpose(ctx huma.Context, limits ...DeliveryPurpose) DeliveryPurpose {
	purpose, _ := ctx.Operation().Extensions[deliveryExtension].(DeliveryPurpose)
	purpose = DeliveryPublicCacheable.Tighten(purpose)
	for _, limit := range limits {
		purpose = purpose.Tighten(limit)
	}
	ctx.SetHeader(DeliveryHeader, string(purpose))
	return purpose
}

// MediaOperation exposes the contract helper through the public DeliveryPurpose alias.
func (p DeliveryPurpose) MediaOperation(op huma.Operation) huma.Operation {
	return MediaOperation(op, p)
}

// SetDeliveryPurpose caps the runtime response at this purpose and the route declaration.
func (p DeliveryPurpose) SetDeliveryPurpose(ctx huma.Context) DeliveryPurpose {
	return SetDeliveryPurpose(ctx, p)
}
