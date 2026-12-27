package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"slices"
	"testing"
)

func TestDeliveryPurposeContract(t *testing.T) {
	var out bytes.Buffer
	if err := New().ExportOpenAPI(&out); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct{ Enum []string }
		}
		Paths map[string]struct {
			Get struct {
				ID        string `json:"operationId"`
				Purpose   string `json:"x-delivery-purpose"`
				Responses map[string]struct {
					Headers map[string]struct {
						Required bool
						Schema   struct {
							Ref string `json:"$ref"`
						}
					}
				}
			}
		}
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(doc.Components.Schemas["DeliveryPurpose"].Enum, []string{"public_cacheable", "explicit_export", "memory_only"}) {
		t.Fatal("missing delivery purpose schema")
	}
	n := 0
	for _, path := range doc.Paths {
		op := path.Get
		if op.Purpose == "" {
			continue
		}
		n++
		want := "memory_only"
		switch op.ID {
		case "getUserAvatar":
			want = "public_cacheable"
		case "downloadResourceFile", "downloadResourcePackage", "exportMyScheduleIcs", "downloadAdminFeedbackAttachment":
			want = "explicit_export"
		}
		if op.Purpose != want {
			t.Errorf("%s purpose %s", op.ID, op.Purpose)
		}
		for status, response := range op.Responses {
			if status != "200" && status != "206" && status != "307" {
				continue
			}
			header := response.Headers["X-StuHelper-Delivery-Purpose"]
			if !header.Required || header.Schema.Ref != "#/components/schemas/DeliveryPurpose" {
				t.Errorf("%s %s missing purpose", op.ID, status)
			}
		}
	}
	if n != 19 {
		t.Fatalf("expected 19 binary deliveries, got %d", n)
	}
}

type purposeHook DeliveryPurpose

func (h purposeHook) TransformFile(context.Context, FileTransferInput, func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	return &FileTransferResult{Body: bytesReadSeekCloser{bytes.NewReader(nil)}, DeliveryPurpose: DeliveryPurpose(h)}, true, nil
}

func TestDeliveryPurposeCannotLoosen(t *testing.T) {
	for _, c := range []struct {
		first, second, want DeliveryPurpose
		inline              bool
	}{
		{DeliveryMemoryOnly, DeliveryPublicCacheable, DeliveryMemoryOnly, false},
		{DeliveryExplicitExport, DeliveryPublicCacheable, DeliveryMemoryOnly, true},
		{DeliveryPublicCacheable, "", DeliveryExplicitExport, false},
		{"unknown", DeliveryExplicitExport, DeliveryMemoryOnly, false},
	} {
		a := &API{}
		a.RegisterFileTransferHook(purposeHook(c.first))
		a.RegisterFileTransferHook(purposeHook(c.second))
		res, _, err := a.TransformFile(t.Context(), FileTransferInput{Inline: c.inline}, nil)
		if err != nil || res.DeliveryPurpose != c.want {
			t.Fatalf("chain %+v = %+v, %v", c, res, err)
		}
	}
}
