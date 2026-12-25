// Package course holds the courses a voyage can be started on: a text each,
// which goes with the guide of every agent of the voyage and says how they
// work together there.
package course

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/folder"
)

//go:embed defaults/*.md
var defaults embed.FS

var validName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Folder is the folder with the user's courses, relative to the main
// checkout. Armada writes nothing there.
var Folder = filepath.Join(folder.Name, "courses")

// file returns where the user's course of that name is.
func file(root, name string) string {
	return filepath.Join(root, Folder, name+".md")
}

// Find reads a course: the user's file, or without one the course Armada
// comes with under that name.
func Find(root, name string) (string, error) {
	if !validName.MatchString(name) {
		return "", fmt.Errorf("invalid course name %q: use lower-case letters, digits and \"-\"", name)
	}
	data, err := os.ReadFile(file(root, name))
	if os.IsNotExist(err) {
		if data, err = defaults.ReadFile("defaults/" + name + ".md"); err != nil {
			return "", fmt.Errorf("no course %q: %s does not exist, and the courses are %s", name, folder.Rel(root, file(root, name)), strings.Join(names(root), ", "))
		}
	}
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return "", fmt.Errorf("course %q: %s is empty", name, folder.Rel(root, file(root, name)))
	}
	return text + "\n", nil
}

// names lists the courses there are, the user's and Armada's, by name. A file
// that is not named as a course is none.
func names(root string) []string {
	files, _ := filepath.Glob(file(root, "*")) // fails only for a bad pattern
	builtIn, _ := defaults.ReadDir("defaults")
	for _, entry := range builtIn {
		files = append(files, entry.Name())
	}
	var names []string
	for _, f := range files {
		if name := strings.TrimSuffix(filepath.Base(f), ".md"); validName.MatchString(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}
