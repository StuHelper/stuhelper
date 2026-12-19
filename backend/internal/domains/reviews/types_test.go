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
	if !c.valid(false) || c.valid(true) {
		t.Fatal(c)
	}
	c.Ratings.Quality = 0
	if c.valid(false) {
		t.Fatal(c)
	}
	c.Ratings = nil
	if !c.valid(true) || c.valid(false) {
		t.Fatal(c)
	}
}

func TestRecommendation(t *testing.T) {
	for score, want := range map[float64]string{0: "unrated", 2.49: "not_recommended", 2.5: "average", 3.5: "recommended", 4.5: "strongly_recommended"} {
		if got := Band(score); got != want {
			t.Fatal(score, got)
		}
	}
}
