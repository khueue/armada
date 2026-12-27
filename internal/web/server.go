// Package web serves the tree of voyages and agents as a page for the browser.
// The server works out all that the page shows, and the page draws it.
package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/khueue/armada/internal/fleet"
)

//go:embed assets
var assets embed.FS

// policy is what the page may load and run: the style and the script that the
// binary holds, and nothing else. No other page can show it in a frame.
const policy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Server serves the page for one repo.
type Server struct {
	// Version is the build's version, shown beside the name.
	Version string

	root   string
	load   fleet.Loader
	act    fleet.Actions
	listen net.Listener
	secret string // the first part of every path

	mu     sync.Mutex // held while the fleet is loaded, so that tabs share a load
	loaded time.Time
	last   fleet.Fleet
	err    error

	acting sync.Mutex             // held by the one action that may run
	busy   atomic.Pointer[string] // what that action does, for who has to wait
}

// New returns a server for the repo with the given main checkout. It listens
// already, on a free port that only this machine can reach.
func New(root string, load fleet.Loader, act fleet.Actions) (*Server, error) {
	listen, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	return &Server{root: root, load: load, act: act, listen: listen, secret: rand.Text()}, nil
}

// URL is the page's address. Whoever has it can use the page.
func (s *Server) URL() string {
	return "http://" + s.host() + "/" + s.secret + "/"
}

// host is the only host the server answers for.
func (s *Server) host() string {
	return s.listen.Addr().String()
}

// Serve serves the page until the context ends, and then lets the requests and
// the action under way finish.
func (s *Server) Serve(ctx context.Context) error {
	server := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	ended := make(chan error, 1)
	go func() { ended <- server.Serve(s.listen) }()
	select {
	case err := <-ended:
		return err
	case <-ctx.Done():
	}
	err := server.Shutdown(context.Background())
	if served := <-ended; !errors.Is(served, http.ErrServerClosed) {
		err = errors.Join(err, served)
	}
	// An action goes on when the page that asked for it is gone.
	s.acting.Lock()
	defer s.acting.Unlock()
	return err
}

// handler answers the page's requests, behind the guards.
func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page)
	mux.HandleFunc("GET /tree", s.tree)
	mux.HandleFunc("GET /letters", s.letters)
	mux.HandleFunc("POST /do", s.do)
	mux.HandleFunc("GET /style.css", asset)
	mux.HandleFunc("GET /page.js", asset)
	return s.guard(http.NewCrossOriginProtection().Handler(mux))
}

// guard keeps other websites and the machine's other users out. A site that
// points a name of its own at this machine is refused by the host it asks
// for, which http.CrossOriginProtection does not look at. Who does not know
// the secret finds nothing. All answers carry the headers that keep the page
// from being framed, stored or named to other sites.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if r.Host != s.host() {
			http.Error(w, "not this server's host", http.StatusForbidden)
			return
		}
		secret, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if subtle.ConstantTimeCompare([]byte(secret), []byte(s.secret)) != 1 {
			http.NotFound(w, r)
			return
		}
		http.StripPrefix("/"+s.secret, next).ServeHTTP(w, r)
	})
}

// asset serves a file that the binary holds.
func asset(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, assets, "assets"+r.URL.Path)
}

// fleet returns the fleet, loaded anew when the last load is as old as a
// refresh. So all tabs share one load, and none is made while no page asks.
func (s *Server) fleet() (fleet.Fleet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded.IsZero() || time.Since(s.loaded) >= fleet.RefreshEvery {
		s.last, s.err = s.load()
		s.loaded = time.Now()
	}
	return s.last, s.err
}

// outdate has the next page that asks get a new load.
func (s *Server) outdate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loaded = time.Time{}
}
