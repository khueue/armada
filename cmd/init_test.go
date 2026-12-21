package cmd

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fakeclaude"
	"github.com/khueue/armada/internal/fakerex"
	"github.com/khueue/armada/internal/folder"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/version"
)

func TestOutsideARepoAndWithoutInit(t *testing.T) {
	commands := [][]string{
		{},
		{"status"},
		{"new", "x"},
		{"open", "x"},
		{"pause", "x"},
		{"resume", "x"},
		{"archive", "x"},
		{"delete", "x"},
		{"send", "surveyor", "-"},
		{"inbox"},
		{"stop", "surveyor"},
		{"wait"},
		{"rename", "x"},
		{"pr", "1"},
		{"record"},
		{"role", "edit"},
	}
	fakeclaude.Install(t)
	fakerex.Install(t) // "open" asks for Rex before anything else

	// Outside a git repository nothing runs, init and guide included.
	outside := t.TempDir()
	for _, args := range slices.Concat(commands, [][]string{{"init"}, {"guide"}, {"role", "ls"}}) {
		refused(t, "not in a git repository", outside, args...)
	}

	// In a repo without .armada every command says to run init, but for
	// the screen, which offers to set one up: see TestFirstRun.
	dir := testkit.Repo(t)
	for _, args := range append(commands[1:], []string{"guide"}) {
		refused(t, "armada init", dir, args...)
	}
	if out, err := armada(t, dir, "role", "ls"); err != nil || !strings.HasPrefix(out, "No roles: `armada init`") {
		t.Errorf("role ls without init: %q, %v", out, err)
	}
	if testkit.Exists(filepath.Join(dir, folder.Name)) {
		t.Error("a command other than init made .armada")
	}
}

func TestInit(t *testing.T) {
	dir := testkit.Repo(t)
	testkit.Write(t, filepath.Join(dir, ".gitignore"), "bin/")
	for range 2 {
		must(t, dir, "init")
	}
	data := testkit.Read(t, filepath.Join(dir, ".gitignore"))
	if data != "bin/\n.armada/\n" {
		t.Errorf(".gitignore: %q", data)
	}
	fakeclaude.Install(t)
	says(t, "No voyages.\n", dir, "status")

	// A repo that ignores the folder elsewhere keeps its .gitignore.
	other := testkit.Repo(t)
	testkit.Write(t, filepath.Join(other, ".git", "info", "exclude"), ".armada/\n")
	must(t, other, "init")
	if testkit.Exists(filepath.Join(other, ".gitignore")) {
		t.Error("init wrote a .gitignore the repo did not need")
	}

	// --no-ignore leaves .gitignore to the user, and init without it adds
	// the folder as before.
	third := testkit.Repo(t)
	if out, err := armada(t, third, "init", "--no-ignore"); err != nil || !strings.Contains(out, "Roles written to") {
		t.Errorf("init --no-ignore: %q, %v", out, err)
	}
	if testkit.Exists(filepath.Join(third, ".gitignore")) {
		t.Error("init --no-ignore wrote a .gitignore")
	}
	must(t, third, "init")
	if data := testkit.Read(t, filepath.Join(third, ".gitignore")); data != ".armada/\n" {
		t.Errorf(".gitignore after a plain init: %q", data)
	}
}

func TestIgnore(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".gitignore")
	// A missing file is written; one that has the entry, with or without
	// its slash, is left as it is.
	if err := ignore(file, ".armada/"); err != nil {
		t.Fatal(err)
	}
	if got := testkit.Read(t, file); got != ".armada/\n" {
		t.Errorf("a new file: %q", got)
	}
	for before, after := range map[string]string{
		"bin/":              "bin/\n.armada/\n",
		"bin/\n":            "bin/\n.armada/\n",
		"bin/\n.armada/\n":  "bin/\n.armada/\n",
		".armada\nbin/\n":   ".armada\nbin/\n",
		"# .armada/\nbin\n": "# .armada/\nbin\n.armada/\n",
	} {
		testkit.Write(t, file, before)
		if err := ignore(file, ".armada/"); err != nil {
			t.Fatal(err)
		}
		if got := testkit.Read(t, file); got != after {
			t.Errorf("%q: got %q, want %q", before, got, after)
		}
	}
	if err := ignore(t.TempDir(), ".armada/"); err == nil {
		t.Error("want an error for a file that cannot be read")
	}
}

func TestVersion(t *testing.T) {
	// The command and the flag say the same: the build's version, which a
	// test's build does not carry.
	for _, args := range [][]string{{"version"}, {"--version"}} {
		if out, err := armada(t, t.TempDir(), args...); err != nil || out != version.String()+"\n" || out == "\n" {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
}
