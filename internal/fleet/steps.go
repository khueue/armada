package fleet

// AskPause is the question put before the voyage is paused. The questions before
// an archive and a delete name what is lost, and come from Actions.
func AskPause(name string) string {
	return "Pause " + name + "? Its agents stop."
}

// AskForget is the question put before the voyage is forgotten. Forgetting
// loses nothing, but the voyage leaves the tree: a slip of the key would be
// hard to see.
func AskForget(name string) string {
	return "Forget " + name + "? It leaves the tree, and nothing is deleted: armada forget --undo brings it back."
}
