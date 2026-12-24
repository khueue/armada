package claude

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

// sent is what Claude Code says once a session that runs has been handed a
// prompt.
const sent = "Sent your prompt"

// otherBuild is what it says when it hands a session no prompt because the
// session runs another build of Claude Code, as one that was left up over an
// update does.
const otherBuild = "it runs a different Claude Code build"

// ErrOtherBuild is Knock's error then. Respawn gets the session onto the
// build that is installed.
var ErrOtherBuild = errors.New("the prompt was not sent, as the session runs another build of Claude Code")

var (
	// KnockWait is how long Knock waits for Claude Code to say it.
	KnockWait = 20 * time.Second
	// hangUpWait is how long Claude Code gets to end once its terminal has
	// hung up.
	hangUpWait = time.Second
)

// Knock hands a session that runs a prompt, without stopping it: one in a
// turn reads it after the tool call it is in, and an idle one starts a
// turn. dir is the session's folder. Only call it for a session that runs:
// for one without a process the command would become the session.
//
// Claude Code does this only in a terminal, where it shows the session
// after the prompt is sent. So it gets a terminal of its own, which hangs up
// as soon as it says that the prompt was sent. An error means that it did not
// say so, and is ErrOtherBuild when that is why.
func Knock(dir, sessionID, prompt string) error {
	cmd := exec.Command("claude", "--resume", sessionID, prompt)
	cmd.Dir = dir
	// An agent's shell may have no terminal, and so no name for one.
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	terminal, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 100})
	if err != nil {
		return fmt.Errorf("claude --resume: %w", err)
	}
	defer terminal.Close()

	said := make(chan error, 1)
	go func() { said <- listen(terminal, sent) }()
	select {
	case err = <-said:
	case <-time.After(KnockWait):
		err = errors.New("it did not say that the prompt was sent")
	}

	// Claude Code leads its own process group in its terminal, and a
	// terminal that hangs up tells the whole group.
	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(ended)
	}()
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP)
	select {
	case <-ended:
	case <-time.After(hangUpWait):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-ended
	}
	if err != nil {
		return fmt.Errorf("claude --resume %s: %w", ShortID(sessionID), err)
	}
	return nil
}

// listen reads the terminal until it has shown the words. It goes on
// reading after that, as a program that nobody reads stands still.
func listen(terminal io.Reader, words string) error {
	want, shown := letters(words), ""
	buf := make([]byte, 4096)
	for {
		n, err := terminal.Read(buf)
		shown += string(buf[:n])
		if strings.Contains(letters(shown), want) {
			go func() { _, _ = io.Copy(io.Discard, terminal) }()
			return nil
		}
		if err != nil {
			said := strings.Join(strings.Fields(ansi.Strip(shown)), " ")
			if strings.Contains(letters(shown), letters(otherBuild)) {
				return fmt.Errorf("%w: %s", ErrOtherBuild, said)
			}
			return fmt.Errorf("the prompt was not sent: %s", said)
		}
	}
}

// letters is a screen's text without colours and spaces: a program may move
// the cursor where a line has a space.
func letters(shown string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, ansi.Strip(shown))
}
