package reviews

import "testing"

func TestTreehole(t *testing.T) {
	for n, want := range map[int]string{0: "", 1: "Alice", 26: "Zach", 27: "Angry Alice", 52: "Angry Zach", 53: "Baby Alice", 365: "Naïve Alice", 521: "Thu Alice", 702: "Zombie Zach", 703: "Angry Alice 2", 704: "Angry Bob 2", 1379: "Angry Alice 3"} {
		if got := FormatAnonymousHandle(n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	seen := map[string]bool{}
	for i := 1; i <= 1379; i++ {
		name := FormatAnonymousHandle(i)
		if name == "" || seen[name] {
			t.Fatal(i, name)
		}
		seen[name] = true
	}
}
func TestEqualCourseMean(t *testing.T) {
	m := courseMeans{}
	m.add("a", Ratings{5, 5, 5, 5, 5}, 100)
	m.add("b", Ratings{3, 3, 3, 3, 3}, 1)
	if m.mean().Recommendation != 4 {
		t.Fatal(m.mean())
	}
	h := [5]int64{0, 1, 3, 4, 8}
	scaleBuckets(&h)
	if h != [5]int64{0, 3, 8, 10, 20} {
		t.Fatal(h)
	}
}
