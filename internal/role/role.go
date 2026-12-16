// Package role holds the roles of a repo: one file each in .armada/roles,
// with a few settings on top and the role's guide below.
package role

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Admiral is the role every voyage starts with.
const Admiral = "admiral"

// Governor is the role of the one agent that is no part of a voyage: it
// stays in the main checkout and starts voyages on the user's word. It gets
// no tasks, so it is not among the roles an admiral picks from.
const Governor = "governor"

//go:embed defaults/*.md
var defaults embed.FS

var validName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Role is one role file.
type Role struct {
	Name        string
	Description string   // what the admiral reads to decide when to use the role
	Model       string   // empty for Claude Code's default
	Tools       []string // empty for every tool
	Stage       string   // what the tree says of a voyage whose newest task is the role's
	Guide       string
}

// CheckName says what is wrong with a role's name, if anything.
func CheckName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid role name %q: use lower-case letters, digits and \"-\"", name)
	}
	return nil
}

// Dir returns the folder with the repo's role files.
func Dir(root string) string {
	return filepath.Join(root, ".armada", "roles")
}

// File returns where the role's file is.
func File(root, name string) string {
	return filepath.Join(Dir(root), name+".md")
}

// WriteDefaults writes the role files Armada comes with, leaving the ones
// that exist alone, and returns the names it wrote.
func WriteDefaults(root string) ([]string, error) {
	if err := os.MkdirAll(Dir(root), 0o755); err != nil {
		return nil, err
	}
	entries, err := defaults.ReadDir("defaults")
	if err != nil {
		return nil, err
	}
	var written []string
	for _, e := range entries {
		file := filepath.Join(Dir(root), e.Name())
		if _, err := os.Stat(file); err == nil {
			continue
		}
		data, err := defaults.ReadFile("defaults/" + e.Name())
		if err != nil {
			return written, err
		}
		if err := os.WriteFile(file, data, 0o644); err != nil {
			return written, err
		}
		written = append(written, strings.TrimSuffix(e.Name(), ".md"))
	}
	return written, nil
}

// Load reads the repo's roles: the admiral first, the others by name.
func Load(root string) ([]Role, error) {
	files, err := filepath.Glob(filepath.Join(Dir(root), "*.md"))
	if err != nil {
		return nil, err
	}
	var roles []Role
	for _, file := range files {
		r, err := read(file)
		if err != nil {
			return nil, err
		}
		roles = append(roles, r)
	}
	slices.SortStableFunc(roles, func(a, b Role) int {
		switch {
		case a.Name == Admiral:
			return -1
		case b.Name == Admiral:
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return roles, nil
}

// Stages returns the stage each role's file names, by role. A file that
// does not read names none: the tree is drawn all the same.
func Stages(root string) map[string]string {
	stages := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(Dir(root), "*.md"))
	for _, file := range files {
		if r, err := read(file); err == nil && r.Stage != "" {
			stages[r.Name] = r.Stage
		}
	}
	return stages
}

// Find reads one role.
func Find(root, name string) (Role, error) {
	if err := CheckName(name); err != nil {
		return Role{}, err
	}
	r, err := read(File(root, name))
	if os.IsNotExist(err) {
		return Role{}, fmt.Errorf("no role %q: %s does not exist (`armada init` writes the roles Armada comes with)", name, relative(root, File(root, name)))
	}
	return r, err
}

func relative(root, file string) string {
	if rel, err := filepath.Rel(root, file); err == nil {
		return rel
	}
	return file
}

func read(file string) (Role, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Role{}, err
	}
	r, err := Parse(string(data))
	if err != nil {
		return Role{}, fmt.Errorf("%s:%w", file, err)
	}
	r.Name = strings.TrimSuffix(filepath.Base(file), ".md")
	return r, nil
}

// Parse reads a role file's text. The settings are optional: lines of
// "name: value" between two lines of "---" at the top. Its errors start
// with the line's number.
func Parse(text string) (Role, error) {
	var r Role
	lines := strings.Split(text, "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		r.Guide = strings.TrimLeft(text, "\n")
		return r, nil
	}
	for i, line := range lines[1:] {
		n := i + 2
		line = strings.TrimSpace(line)
		if line == "---" {
			r.Guide = strings.TrimLeft(strings.Join(lines[n:], "\n"), "\n")
			return r, nil
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return r, fmt.Errorf("%d: want \"name: value\", got %q", n, line)
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "description":
			r.Description = value
		case "model":
			r.Model = value
		case "tools":
			for tool := range strings.SplitSeq(value, ",") {
				if tool = strings.TrimSpace(tool); tool != "" {
					r.Tools = append(r.Tools, tool)
				}
			}
		case "stage":
			r.Stage = value
		default:
			return r, fmt.Errorf("%d: unknown setting %q: the settings are description, model, tools and stage", n, strings.TrimSpace(key))
		}
	}
	return r, fmt.Errorf("1: the settings start with \"---\" and have no closing \"---\"")
}
