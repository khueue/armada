package web

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/khueue/armada/internal/voyage"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// markdown turns a letter into HTML. A letter is text that an agent wrote, and
// may quote anything: HTML in it is left out, which is goldmark's default and
// has to stay so. The alignment of a table's column is an attribute, as the
// page takes no style of its own.
var markdown = goldmark.New(
	goldmark.WithExtensions(
		extension.NewTable(extension.WithTableCellAlignMethod(extension.TableCellAlignAttribute)),
		extension.Strikethrough,
		extension.Linkify,
	),
	goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(links{}, 1000))),
)

// links has a letter's links open beside the page, and leaves only those that
// lead to the web or to an address: the text of any other, such as a path in
// the repo or a script, stands by itself. An image is not loaded, and becomes a
// link to it.
type links struct{}

func (links) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	var found []ast.Node
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n.(type) {
		case *ast.Link, *ast.Image, *ast.AutoLink:
			if entering {
				found = append(found, n)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, n := range found {
		var to []byte
		switch n := n.(type) {
		case *ast.AutoLink:
			beside(n)
			continue
		case *ast.Link:
			to = n.Destination
		case *ast.Image:
			to = n.Destination
			if !n.HasChildren() {
				n.AppendChild(n, ast.NewString(to))
			}
		}
		// What it holds takes its place, in a link where there is to be one.
		put := func(child ast.Node) { n.Parent().InsertBefore(n.Parent(), n, child) }
		if _, within := n.Parent().(*ast.Link); leadsOut(to) && !within {
			link := ast.NewLink()
			link.Destination = to
			beside(link)
			put(link)
			put = func(child ast.Node) { link.AppendChild(link, child) }
		}
		for child := n.FirstChild(); child != nil; child = n.FirstChild() {
			put(child)
		}
		n.Parent().RemoveChild(n.Parent(), n)
	}
}

func beside(link ast.Node) {
	link.SetAttributeString("target", []byte("_blank"))
	link.SetAttributeString("rel", []byte("noopener noreferrer"))
}

// leadsOut says whether a link leads to the web or to a mail address.
func leadsOut(to []byte) bool {
	u, err := url.Parse(string(to))
	return err == nil && slices.Contains([]string{"http", "https", "mailto"}, u.Scheme)
}

// letterData is a letter as the page shows it.
type letterData struct {
	Number   int
	From, To string
	When     string
	Err      error
	Body     template.HTML
}

// letters answers with the letters of the voyage that has the id, the oldest
// first, or with a role only those to and from it. after leaves out those up to
// that number, which the page has already: a letter never changes. It marks
// none read, as they are not the user's.
func (s *Server) letters(w http.ResponseWriter, r *http.Request) {
	id, role := r.FormValue("id"), r.FormValue("role")
	after, _ := strconv.Atoi(r.FormValue("after")) // 0 for none
	voyages, err := voyage.Load(s.root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	i := slices.IndexFunc(voyages, func(v voyage.Voyage) bool { return v.ID == id && !v.Forgotten })
	if i < 0 {
		http.Error(w, "the voyage is not in the tree any more", http.StatusGone)
		return
	}
	var shown []letterData
	for _, l := range voyages[i].Letters {
		if l.Number > after && (role == "" || l.From == role || l.To == role) {
			shown = append(shown, letterOf(l))
		}
	}
	render(w, "letters.html", shown)
}

func letterOf(l voyage.Letter) letterData {
	d := letterData{Number: l.Number, From: l.From, To: l.To}
	info, err := os.Stat(l.Path)
	if err != nil {
		d.Err = err
		return d
	}
	d.When = info.ModTime().Format(time.DateOnly + " 15:04") // when it was written, as it never changes
	source, err := os.ReadFile(l.Path)
	if err != nil {
		d.Err = err
		return d
	}
	var body bytes.Buffer
	if d.Err = markdown.Convert(source, &body); d.Err == nil {
		d.Body = template.HTML(body.String()) //nolint:gosec // goldmark leaves out the HTML of the letter itself
	}
	return d
}
