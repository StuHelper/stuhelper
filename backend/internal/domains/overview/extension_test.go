package overview

import "testing"

func TestClosureCard(t *testing.T) {
	card := closureCard(3)
	if card.Key != "closures.actionable" || card.RoutePath != "/closures" || card.Count != 3 || card.Danger {
		t.Fatalf("unexpected closure card: %+v", card)
	}
}
