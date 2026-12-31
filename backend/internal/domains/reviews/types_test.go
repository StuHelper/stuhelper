package reviews

import (
	"encoding/json"
	"testing"
)

func TestReviewValidation(t *testing.T) {
	for _, tc := range []struct {
		data string
		ok   bool
	}{
		{`{"scale":"percent","value":0}`, true}, {`{"scale":"percent","value":100}`, true},
		{`{"scale":"percent","value":100.1}`, false}, {`{"scale":"percent","value":1.2}`, false},
		{`{"scale":"percent","value":"A"}`, false}, {`{"scale":"percent","value":null}`, false},
		{`{"scale":"five_level","value":"excellent"}`, true}, {`{"scale":"five_level","value":"wrong"}`, false},
		{`{"scale":"two_level","value":"pass"}`, true}, {`{"scale":"two_level","value":"excellent"}`, false},
		{`{"scale":"withdrawn"}`, true}, {`{"scale":"withdrawn","value":0}`, false}, {`{"scale":"other"}`, false},
	} {
		var g Grade
		if err := json.Unmarshal([]byte(tc.data), &g); err != nil || g.valid() != tc.ok {
			t.Fatal(tc, err)
		}
	}
	c := ReviewContent{Body: "ok", Ratings: &Ratings{1, 2, 3, 4, 5}}
	if !c.valid("course") || c.valid("reply") {
		t.Fatal(c)
	}
	c.Ratings.Quality = 0
	if c.valid("course") {
		t.Fatal(c)
	}
	c.Ratings = nil
	if !c.valid("reply") || c.valid("course") {
		t.Fatal(c)
	}
}

func TestExplicitGradeAndAssessmentClear(t *testing.T) {
	r := Review{Grade: &Grade{Scale: "percent", Value: float64(87)}, AssessmentMethod: "mixed"}
	if err := r.apply(EditReview{}); err != nil || r.Grade == nil || r.AssessmentMethod == "" {
		t.Fatal("omission should preserve values", err)
	}
	if err := r.apply(EditReview{Grade: r.Grade, ClearGrade: true}); err != ErrInvalid {
		t.Fatal(err)
	}
	if err := r.apply(EditReview{AssessmentMethod: &r.AssessmentMethod, ClearAssessment: true}); err != ErrInvalid {
		t.Fatal(err)
	}
	if err := r.apply(EditReview{ClearGrade: true, ClearAssessment: true}); err != nil || r.Grade != nil || r.AssessmentMethod != "" {
		t.Fatal(r, err)
	}
}
