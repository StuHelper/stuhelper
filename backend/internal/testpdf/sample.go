// Package testpdf supplies synthetic documents for upload and rendering tests.
package testpdf

import (
	"bytes"
	"fmt"
)

// TwoPages constructs a red square with a green stamp and a blue landscape.
// Build a real cross-reference table so the test does not rely on PDF repair.
func TwoPages(extra string) []byte {
	stream := func(attrs, body string) string {
		return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", attrs, len(body), body)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources <<>> /Contents 5 0 R /Annots [7 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources <<>> /Contents 6 0 R >>",
		stream("", "1 0 0 rg 0 0 100 100 re f"),
		stream("", "0 0 1 rg 0 0 200 100 re f\n"+extra),
		"<< /Type /Annot /Subtype /Stamp /Rect [25 25 75 75] /AP << /N 8 0 R >> >>",
		stream("/Type /XObject /Subtype /Form /BBox [0 0 50 50] /Resources <<>>", "0 1 0 rg 0 0 50 50 re f"),
	}
	var pdf, xref bytes.Buffer
	pdf.WriteString("%PDF-1.7\n")
	fmt.Fprintf(&xref, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i, obj := range objects {
		fmt.Fprintf(&xref, "%010d 00000 n \n", pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := pdf.Len()
	pdf.Write(xref.Bytes())
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return pdf.Bytes()
}
