package web

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/khueue/armada/internal/fleet"
	"github.com/khueue/armada/internal/testkit"
	"github.com/khueue/armada/internal/voyage"
)

// nasty is a letter with all that a letter should not bring into the page.
const nasty = `# Result <script>alert(1)</script>

<div onclick="alert(1)">html</div>

[script](javascript:alert(1)) [data](data:text/html,x) [path](/etc/passwd) [plan](plan.md)
[site](https://example.com/a?b=1&c=2) https://example.com/bare <https://example.com/auto>

![a chart](https://example.com/chart.png) ![](https://example.com/bare.png) ![local](chart.png)
[![badge](https://example.com/badge.svg)](https://example.com/build)

| Left | Right |
| --- | ---: |
| ` + "`a|b`" + ` | 1 |

` + "```go\nif a < b {}\n```\n"

func TestLetterIsSafe(t *testing.T) {
	file := filepath.Join(t.TempDir(), "001-scribe.md")
	testkit.Write(t, file, nasty)
	got := string(letterOf(voyage.Letter{Path: file}).Body)
	for _, bad := range []string{"<script", "onclick", "javascript:", "data:", "<img", "style=", "/etc/passwd", `href="plan.md"`, " id="} {
		if strings.Contains(got, bad) {
			t.Errorf("%q reaches the page: %s", bad, got)
		}
	}
	for _, want := range []string{
		"<h1>Result ", "script data path plan",
		`<a href="https://example.com/a?b=1&amp;c=2" target="_blank" rel="noopener noreferrer">site</a>`,
		`<a href="https://example.com/bare" target="_blank" rel="noopener noreferrer">https://example.com/bare</a>`,
		`<a href="https://example.com/auto" target="_blank" rel="noopener noreferrer">https://example.com/auto</a>`,
		// An image is a link to it, or its text alone.
		`<a href="https://example.com/chart.png" target="_blank" rel="noopener noreferrer">a chart</a>`,
		`rel="noopener noreferrer">https://example.com/bare.png</a> local`,
		`<a href="https://example.com/build" target="_blank" rel="noopener noreferrer">badge</a>`,
		`<th align="right">Right</th>`, "if a &lt; b {}",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	if d := letterOf(voyage.Letter{Path: file + "x"}); d.Err == nil {
		t.Error("a letter that is gone: no error")
	}
	if d := letterOf(voyage.Letter{Path: filepath.Dir(file)}); d.Err == nil {
		t.Error("a letter that cannot be read: no error")
	}
}

func TestLetters(t *testing.T) {
	root := t.TempDir()
	v := voyage.Voyage{ID: "1", Name: "one", Folder: voyage.FolderOf(root, "1")}
	if err := v.Save(); err != nil {
		t.Fatal(err)
	}
	for _, l := range [][3]string{{"scribe", "admiral", "*Write* it."}, {"admiral", "scribe", "Done."}, {"surveyor", "admiral", "Look."}, {"scribe", "surveyor", "A question."}} {
		if _, err := v.Post(l[0], l[1], []byte(l[2])); err != nil {
			t.Fatal(err)
		}
	}
	other := voyage.Voyage{ID: "2", Name: "two", Folder: voyage.FolderOf(root, "2"), Forgotten: true}
	if err := other.Save(); err != nil {
		t.Fatal(err)
	}
	s := serve(t, steady(fleet.Fleet{}))
	s.root = root
	for query, want := range map[string]string{
		"id=1":                      "1 2 3 4",
		"id=1&role=scribe":          "1 2 4",
		"id=1&role=surveyor":        "3 4",
		"id=1&after=2":              "3 4",
		"id=1&role=scribe&after=2":  "4",
		"id=1&after=4":              "",
		"id=1&role=watch":           "",
		"id=1&after=../../etc":      "1 2 3 4",
		"id=1&role=../../../../etc": "",
	} {
		w := ask(s, "GET", "letters?"+query, nil)
		var numbers []string
		for _, m := range regexp.MustCompile(`data-number="([0-9]+)"`).FindAllStringSubmatch(w.Body.String(), -1) {
			numbers = append(numbers, m[1])
		}
		if got := strings.Join(numbers, " "); w.Code != http.StatusOK || got != want {
			t.Errorf("%s: %d, letters %q, want %q", query, w.Code, got, want)
		}
	}
	page := ask(s, "GET", "letters?id=1", nil).Body.String()
	if !strings.Contains(page, "<b>admiral</b> to <b>scribe</b>") || !strings.Contains(page, "<p><em>Write</em> it.</p>") {
		t.Errorf("the letters: %s", page)
	}
	// Reading them here leaves them unread for their agents.
	if now, err := voyage.Find(root, "one"); err != nil || len(now.Unread("scribe")) != 2 || len(now.Unread("admiral")) != 1 {
		t.Errorf("unread after reading: %+v, %v", now.Agents, err)
	}
	// Only a voyage of the tree has letters here: the id is no path.
	for _, id := range []string{"", "2", "3", "one", "../voyages/1", "1/", "../../../../etc"} {
		if w := ask(s, "GET", "letters?id="+id, nil); w.Code != http.StatusGone {
			t.Errorf("id %q: %d, %s", id, w.Code, w.Body)
		}
	}
	// A letter that cannot be read says so in its place.
	if err := os.Chmod(v.Letters[1].Path, 0); err != nil {
		t.Fatal(err)
	}
	if got := ask(s, "GET", "letters?id=1", nil).Body.String(); strings.Count(got, "<article") != 4 || !strings.Contains(got, `<p class="problem">Error: `) {
		t.Errorf("one that cannot be read: %s", got)
	}
	s.root = t.TempDir()
	if w := ask(s, "GET", "letters?id=1", nil); w.Code != http.StatusInternalServerError {
		t.Errorf("no fleet: %d", w.Code)
	}
}
