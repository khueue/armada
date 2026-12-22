// Package role holds the roles of a repo: one file each in .armada/roles,
// with a few settings on top and the role's guide below.
package role

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/khueue/armada/internal/folder"
)

// Admiral is the role every voyage starts with.
const Admiral = "admiral"

// Governor is the role of the one agent that is no part of a voyage: it
// stays in the main checkout, and on the user's word starts, pauses,
// archives, resumes and forgets voyages, makes the quick ones itself and
// answers questions. It gets no work from an admiral, so it is not among the roles
// one picks from.
const Governor = "governor"

// Shell is no role: it stands in a role's place in the label of the pane
// with a voyage's shell, so no role may have the name.
const Shell = "shell"

//go:embed defaults/*.md
var defaults embed.FS

// Letters is what every role that an admiral directs is told of letters:
// how it reads and writes them. It ends the guide of each, also of a role the
// user wrote. The admiral's and the governor's guides have their own.
//
//go:embed letters.md
var Letters string

var validName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Role is one role file.
type Role struct {
	Name        string
	Description string   // what the admiral reads to decide when to use the role
	Model       string   // empty for Claude Code's default
	Tools       []string // empty for every tool
	Default     string   // the mark of the default the file started from, if it has one
	// Off is set by "enabled: false": Armada then treats the role as if
	// its file were missing, for whatever starts or continues its agent.
	Off   bool
	Guide string
	Note  string // the section "## For the admiral", which is not in Guide: what the admiral is told of the role

	enabledLine int // the line of the "enabled" setting, or 0 without one
}

// NoteHeading is the heading of the section of a role file that is for the
// admiral, and not for the role's own agent.
const NoteHeading = "## For the admiral"

// CheckName says what is wrong with a role's name, if anything.
func CheckName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid role name %q: use lower-case letters, digits and \"-\"", name)
	}
	if name == Shell {
		return fmt.Errorf("invalid role name %q: it is what the pane with a voyage's shell is called", name)
	}
	return nil
}

// Folder is the folder with the role files, relative to the main checkout.
var Folder = filepath.Join(folder.Name, "roles")

// Dir returns the folder with the repo's role files.
func Dir(root string) string {
	return filepath.Join(root, Folder)
}

// File returns where the role's file is.
func File(root, name string) string {
	return filepath.Join(Dir(root), name+".md")
}

// Defaults returns the names of the roles Armada comes with a file for.
func Defaults() []string {
	entries, _ := defaults.ReadDir("defaults")
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".md"))
	}
	return names
}

// Default returns the file Armada comes with for the role, as it is
// before it is marked.
func Default(name string) (string, bool) {
	data, err := defaults.ReadFile("defaults/" + name + ".md")
	return string(data), err == nil
}

// markKey is the setting that holds a file's mark.
const markKey = "default"

// Hash returns the mark of a default: the start of its SHA-256, which is
// enough to tell the defaults of one role apart.
func Hash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:12]
}

// Mark returns the default's text with its mark as the last of its
// settings: a line "default: <hash>". The mark says which default a file
// started from, wherever the file goes, and Unmark gives the text back as
// it was. A text without settings is returned as it is.
func Mark(text string) string {
	return MarkAs(text, Hash(text))
}

// MarkAs gives a text the mark of a default it is not itself, as one that
// follows the default with changes of the user's.
func MarkAs(text, mark string) string {
	lines := strings.SplitAfter(text, "\n")
	if end := settingsEnd(lines); end > 0 {
		lines = slices.Insert(lines, end, markKey+": "+mark+"\n")
	}
	return strings.Join(lines, "")
}

// Unmark splits a role file into its text without the mark, and the mark.
// A file without one, which is the user's own from the start or by their
// choice, comes back whole with "".
func Unmark(text string) (rest, mark string) {
	lines := strings.SplitAfter(text, "\n")
	for i := 1; i < settingsEnd(lines); i++ {
		key, value, ok := strings.Cut(strings.TrimSpace(lines[i]), ":")
		if ok && strings.TrimSpace(key) == markKey {
			return strings.Join(slices.Delete(lines, i, i+1), ""), strings.TrimSpace(value)
		}
	}
	return text, ""
}

// Unchanged says whether a marked file is still the default it started
// from.
func Unchanged(text string) bool {
	rest, mark := Unmark(text)
	return Hash(rest) == mark
}

// settingsEnd returns the index of the line that closes the settings, or 0
// for a text without settings.
func settingsEnd(lines []string) int {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return i
		}
	}
	return 0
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

// Find reads one role.
func Find(root, name string) (Role, error) {
	if err := CheckName(name); err != nil {
		return Role{}, err
	}
	r, err := read(File(root, name))
	if os.IsNotExist(err) {
		missing := fmt.Sprintf("no role %q: %s does not exist", name, folder.Rel(root, File(root, name)))
		// init writes again a role Armada comes with, and no other: for
		// another name, such as one a role had before, the roles that are
		// there say what to use instead.
		if slices.Contains(Defaults(), name) {
			return Role{}, fmt.Errorf("%s (`armada init` writes the roles Armada comes with)", missing)
		}
		names, err := names(root)
		if err != nil || len(names) == 0 {
			return Role{}, fmt.Errorf("%s, and %s has no roles", missing, Folder)
		}
		return Role{}, fmt.Errorf("%s: the roles are %s", missing, strings.Join(names, ", "))
	}
	return r, err
}

// FindEnabled reads one role that may start or continue an agent: a role
// that is turned off is refused, as one without a file is.
func FindEnabled(root, name string) (Role, error) {
	r, err := Find(root, name)
	if err == nil && r.Off {
		return r, fmt.Errorf("role %q is turned off: \"enabled: true\" in %s turns it on", name, folder.Rel(root, File(root, name)))
	}
	return r, err
}

// names returns the names of the repo's role files, by name.
func names(root string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(Dir(root), "*.md"))
	var names []string
	for _, file := range files {
		names = append(names, strings.TrimSuffix(filepath.Base(file), ".md"))
	}
	return names, err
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
	// Without them nothing starts: they cannot be turned off.
	if r.enabledLine > 0 && (r.Name == Admiral || r.Name == Governor) {
		return Role{}, fmt.Errorf("%s:%d: the %s cannot be turned off: leave out the \"enabled\" setting", file, r.enabledLine, r.Name)
	}
	return r, nil
}

// Parse reads a role file's text. The settings are optional: lines of
// "name: value" between two lines of "---" at the top. Its errors start
// with the line's number.
func Parse(text string) (Role, error) {
	var r Role
	lines := strings.Split(text, "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		r.Guide, r.Note = splitNote(strings.TrimLeft(text, "\n"))
		return r, nil
	}
	for i, line := range lines[1:] {
		n := i + 2
		line = strings.TrimSpace(line)
		if line == "---" {
			r.Guide, r.Note = splitNote(strings.TrimLeft(strings.Join(lines[n:], "\n"), "\n"))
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
		case "enabled":
			if value != "true" && value != "false" {
				return r, fmt.Errorf("%d: \"enabled\" is true or false, not %q", n, value)
			}
			r.Off, r.enabledLine = value == "false", n
		case markKey:
			// Armada's own line: see Mark.
			r.Default = value
		default:
			return r, fmt.Errorf("%d: unknown setting %q: the settings are description, model, tools and enabled", n, strings.TrimSpace(key))
		}
	}
	return r, fmt.Errorf("1: the settings start with \"---\" and have no closing \"---\"")
}

// splitNote takes the section headed NoteHeading out of a guide, and returns
// the guide without it and the section's text without its heading. The
// section ends at the next heading of its level or above, or at the end. A
// guide without one comes back as it is.
func splitNote(guide string) (rest, note string) {
	lines := strings.Split(guide, "\n")
	start, end, fence := -1, len(lines), false
	for i, line := range lines {
		if strings.HasPrefix(line, "```") {
			fence = !fence
		}
		if fence {
			continue
		}
		heading := strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ")
		switch {
		case start < 0 && strings.TrimRight(line, " \t") == NoteHeading:
			start = i
		case start >= 0 && heading:
			end = i
		}
		if end < len(lines) {
			break
		}
	}
	if start < 0 {
		return guide, ""
	}
	note = strings.Trim(strings.Join(lines[start+1:end], "\n"), "\n")
	before := strings.TrimRight(strings.Join(lines[:start], "\n"), "\n")
	after := strings.Join(lines[end:], "\n")
	switch {
	case before == "":
		rest = after
	case after == "":
		rest = before + "\n"
	default:
		rest = before + "\n\n" + after
	}
	return rest, note
}
