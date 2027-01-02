package academic

import "testing"

func TestRecommendation(t *testing.T) {
	for score, want := range map[float64]string{0: "unrated", 2.49: "not_recommended", 2.5: "average", 3.5: "recommended", 4.5: "strongly_recommended"} {
		if got := (Recommendation{3, 2.5, 3.5, 4.5}).Band(score); got != want {
			t.Fatal(score, got)
		}
	}
}
