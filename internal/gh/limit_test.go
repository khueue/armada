package gh

import (
	"testing"
	"time"

	"github.com/khueue/armada/internal/fakegh"
)

// gh that takes too long is given up.
func TestStatusLimit(t *testing.T) {
	fakegh.Install(t, `{"state":"OPEN"}`)
	statusLimit = time.Nanosecond
	t.Cleanup(func() { statusLimit = 20 * time.Second })
	if _, err := StatusOf(t.TempDir(), 8); err == nil {
		t.Error("no time limit")
	}
}
