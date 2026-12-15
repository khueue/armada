package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/khueue/armada/cmd"
)

func main() {
	os.Exit(run())
}

// run executes Armada and returns its exit code.
func run() int {
	err := cmd.Execute()
	if err == nil {
		return 0
	}
	if exit, ok := errors.AsType[*cmd.ExitError](err); ok {
		if exit.Message != "" {
			fmt.Fprintln(os.Stderr, exit.Message)
		}
		return exit.Code
	}
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	return 1
}
