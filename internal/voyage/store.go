package voyage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var validName = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)

// CheckName says what is wrong with a voyage's name, if anything.
func CheckName(name string) error {
	if !validName.MatchString(name) || strings.Contains(name, "..") {
		return fmt.Errorf("invalid voyage name %q: use letters, digits, \".\", \"_\" and \"-\", with \"/\" to group", name)
	}
	return nil
}

// FolderOf returns the folder of the voyage with the given id.
func FolderOf(root, id string) string {
	return filepath.Join(root, Dir, "voyages", id)
}

// Worktrees is the folder of Armada's worktrees, relative to the main
// checkout. Every worktree in it is Armada's.
var Worktrees = filepath.Join(Dir, "worktrees")

// WorktreeOf returns a voyage's worktree, relative to the main checkout.
func WorktreeOf(id string) string {
	return filepath.Join(Worktrees, id)
}

// NewID returns an id for a voyage that starts now: the date and time to
// the second, with a letter added when that is taken.
func NewID(root string, now time.Time) string {
	id := now.Format("060102-150405")
	for _, suffix := range " abcdefghijklmnopqrstuvwxyz" {
		try := strings.TrimSpace(id + string(suffix))
		_, folder := os.Stat(FolderOf(root, try))
		_, worktree := os.Stat(filepath.Join(root, WorktreeOf(try)))
		if folder != nil && worktree != nil {
			return try
		}
	}
	return id + "-" + strconv.FormatInt(now.UnixNano(), 36)
}

// PlaceholderBranch is the branch of a voyage that has no name yet.
func PlaceholderBranch(id string) string {
	return "armada/" + id
}

// Unnamed says whether the voyage still goes by its id.
func (m Voyage) Unnamed() bool {
	return m.Name == m.ID
}

// Find loads the voyage with the given name.
func Find(root, name string) (Voyage, error) {
	voyages, err := Load(root)
	if err != nil {
		return Voyage{}, err
	}
	for _, m := range voyages {
		if m.Name == name {
			return m, nil
		}
	}
	return Voyage{}, fmt.Errorf("no voyage %q", name)
}

// ForWorktree loads the voyage whose worktree is the given folder.
func ForWorktree(root, worktree string) (Voyage, error) {
	voyages, err := Load(root)
	if err != nil {
		return Voyage{}, err
	}
	want := resolve(worktree)
	for _, m := range voyages {
		if resolve(filepath.Join(root, m.Worktree)) == want {
			return m, nil
		}
	}
	return Voyage{}, fmt.Errorf("%s is not a voyage's worktree", worktree)
}

func resolve(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return filepath.Clean(path)
}

// Save writes voyage.json, replacing it in one step.
func (m Voyage) Save() error {
	if err := os.MkdirAll(filepath.Join(m.Folder, "tasks"), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(m.Folder, "voyage.json.tmp")
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(m.Folder, "voyage.json"))
}

// AddTask records a new task for the role and returns it.
func (m *Voyage) AddTask(role string, now time.Time) Task {
	n := 1
	for _, t := range m.Tasks {
		if t.Role == role {
			n++
		}
	}
	task := Task{ID: fmt.Sprintf("%s-%d", role, n), Role: role, Status: TaskWorking, StartedAt: now.UTC().Truncate(time.Second)}
	m.Tasks = append(m.Tasks, task)
	return task
}

// SetStatus sets the status of the task with the given id.
func (m *Voyage) SetStatus(id, status string) {
	for i := range m.Tasks {
		if m.Tasks[i].ID == id {
			m.Tasks[i].Status = status
		}
	}
}

// LastTask returns the role's newest task.
func (m Voyage) LastTask(role string) (Task, bool) {
	for _, v := range slices.Backward(m.Tasks) {
		if v.Role == role {
			return v, true
		}
	}
	return Task{}, false
}

// TaskFile is where a task's text is.
func (m Voyage) TaskFile(id string) string {
	return filepath.Join(m.Folder, "tasks", id+".task.md")
}

// ReportFile is where the agent writes a task's report.
func (m Voyage) ReportFile(id string) string {
	return filepath.Join(m.Folder, "tasks", id+".report.md")
}
