package fleet

import (
	"strings"

	"github.com/khueue/armada/internal/voyage"
)

// Matches says whether a voyage passes the filter. Each of the filter's
// words must be found, in either case: its letters in the voyage's name, in
// their order though not side by side, or the word as it stands in the pull
// request, which is too short to be guessed at.
func Matches(v voyage.View, filter string) bool {
	name := strings.ToLower(v.Name)
	pr := strings.ToLower(PRText(v.PR))
	for word := range strings.FieldsSeq(strings.ToLower(filter)) {
		if !spelled(name, word) && !strings.Contains(pr, word) {
			return false
		}
	}
	return true
}

// spelled says whether the text holds the word's letters in their order.
func spelled(text, word string) bool {
	letters := []rune(word)
	for _, r := range text {
		if len(letters) > 0 && r == letters[0] {
			letters = letters[1:]
		}
	}
	return len(letters) == 0
}
