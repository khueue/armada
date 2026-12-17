package main

import (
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
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	return 1
}
