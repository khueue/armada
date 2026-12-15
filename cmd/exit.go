package cmd

// ExitError ends Armada with the given exit code. Message, if any, is
// printed first.
type ExitError struct {
	Code    int
	Message string
}

func (e *ExitError) Error() string { return e.Message }
