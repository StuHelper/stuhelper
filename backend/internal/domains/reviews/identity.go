package reviews

import "strconv"

var names = [...]string{"Alice", "Bob", "Carol", "Dave", "Eve", "Francis", "Grace", "Hans", "Isabella", "Jason", "Kate", "Louis", "Margaret", "Nathan", "Olivia", "Paul", "Queen", "Richard", "Susan", "Thomas", "Uma", "Vivian", "Winnie", "Xander", "Yasmine", "Zach"}
var prefixes = [...]string{"Angry", "Baby", "Crazy", "Diligent", "Excited", "Fat", "Greedy", "Hungry", "Interesting", "Jolly", "Kind", "Little", "Magic", "Naïve", "Old", "Powerful", "Quiet", "Rich", "Superman", "Thu", "Undefined", "Valuable", "Wifeless", "Xiangbuchulai", "Young", "Zombie"}

// FormatAnonymousHandle leaves the root label to the reader's locale.
func FormatAnonymousHandle(seq int) string {
	if seq <= 0 {
		return ""
	}
	if seq <= len(names) {
		return names[seq-1]
	}
	n := seq - len(names) - 1
	label := prefixes[n/len(names)%len(prefixes)] + " " + names[n%len(names)]
	if round := n / (len(names) * len(prefixes)); round > 0 {
		label += " " + strconv.Itoa(round+1)
	}
	return label
}
func (a *ThreadAuthor) format() {
	if a.IsAnonymous && a.AnonymousSeq != nil {
		a.AnonymousLabel = FormatAnonymousHandle(*a.AnonymousSeq)
	}
}
