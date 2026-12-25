package cmd

import (
	"fmt"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/course"
	"github.com/khueue/armada/internal/voyage"
	"github.com/spf13/cobra"
)

var courseCmd = &cobra.Command{
	Use:   "course <name>",
	Short: "Put the open voyage on a course, when the user asks for it, and say who must read their guide again",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		root, v, err := currentVoyage()
		if err != nil {
			return err
		}
		if err := checkOpen(v); err != nil {
			return err
		}
		if _, err := course.Find(root, args[0]); err != nil {
			return err
		}
		if err := v.Change(func(v *voyage.Voyage) { v.Course = args[0] }); err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "Voyage %s: course %s\nEvery guide ends with it from now on. The admiral is to run `armada guide` again.\n", v.Name, v.Course)
		// One that has not started yet reads its guide with the course in it.
		begun := slices.DeleteFunc(v.Others(), func(name string) bool { return v.Agents[name].SessionID == "" })
		if len(begun) > 0 {
			fmt.Fprintf(out, "These have started, and are to run `armada guide <role>` again, so write to them: %s\n", strings.Join(begun, ", "))
		}
		return nil
	},
}

// checkOpen refuses a voyage that is not open, and says how to open it.
func checkOpen(v voyage.Voyage) error {
	if v.State != voyage.Open {
		return fmt.Errorf("voyage %s is %s: `armada resume %s` opens it again", v.Name, v.State, v.Name)
	}
	return nil
}

func init() {
	rootCmd.AddCommand(courseCmd)
}
