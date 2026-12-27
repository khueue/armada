package fleet

import (
	"errors"

	"github.com/khueue/armada/internal/voyage"
)

// The questions put before a step. The ones before an archive and a delete
// name what is lost, and come from Actions.
const (
	AskPauseGovernor = "Pause the governor? Its session stops, and Enter brings it back with its conversation."
	AskEndGovernor   = "End the governor's session? The next one starts anew."
)

// AskPause is the question put before the voyage is paused.
func AskPause(name string) string {
	return "Pause " + name + "? Its agents stop."
}

// AskForget is the question put before the voyage is forgotten. Forgetting
// loses nothing, but the voyage leaves the tree: a slip of the key would be
// hard to see.
func AskForget(name string) string {
	return "Forget " + name + "? It leaves the tree, and nothing is deleted: armada forget --undo brings it back."
}

// GovernorCan says whether a governor in the state can take the step: a pause
// when its session runs, and an end, the governor's delete, when it is paused.
// The error says why not. A governor that never started can take neither, and
// there is nothing to say.
func GovernorCan(state, step string) (bool, error) {
	switch {
	case state == voyage.NotStarted:
		return false, nil
	case step == voyage.Pause && state == voyage.Stopped:
		return false, errors.New("the governor is paused already: Enter brings it back")
	case step == voyage.Delete && state != voyage.Stopped:
		return false, errors.New("the governor runs: pause it first")
	}
	return true, nil
}
