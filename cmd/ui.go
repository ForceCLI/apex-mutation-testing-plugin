package cmd

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

// The spinner frames are those of the sf CLI: "dots2" of cli-spinners, and
// "line" on Windows.
var (
	spinnerFrames        = []string{"⣾", "⣽", "⣻", "⢿", "⡿", "⣟", "⣯", "⣷"}
	windowsSpinnerFrames = []string{"-", "\\", "|", "/"}
)

const (
	progressBarSize = 40
	// A progress line is written to output that is not a terminal at most
	// once in this interval.
	progressLineInterval = 2 * time.Second
)

// ui writes the output of a run: lines, warnings, the spinner and the
// progress bar.  With --json it writes nothing; the caller prints the
// envelope.
type ui struct {
	mutex  sync.Mutex
	out    io.Writer
	errOut io.Writer
	json   bool
	// animated is true when the spinner is redrawn in place: stderr is a
	// terminal, CI is not set and TERM is neither dumb nor emacs-color.
	animated bool
	// progressInPlace is true when the progress bar is redrawn in place:
	// stderr is a terminal.
	progressInPlace bool
	// progressLines is true when, on output that is not a terminal, the
	// progress is written as lines: stdin is not a terminal or TERM is
	// dumb.  Otherwise no progress is written there.
	progressLines bool
	color         bool
	width         func() int
	now           func() time.Time
	frames        []string

	// Spinner state.
	action       string
	status       string
	spinning     bool
	active       bool
	drawn        string
	frameIndex   int
	stopAnimator chan struct{}

	// Progress state.
	progressStarted bool
	progressActive  bool
	total           int
	value           int
	info            string
	lastProgress    string
	lastProgressAt  time.Time
}

// stdinIsTerminal reports whether stdin is a terminal.  Tests replace it.
var stdinIsTerminal = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

func isTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

func newUI(out, errOut io.Writer, jsonOutput bool) *ui {
	termName := os.Getenv("TERM")
	errIsTerminal := isTerminal(errOut)
	u := &ui{
		out:             out,
		errOut:          errOut,
		json:            jsonOutput,
		animated:        errIsTerminal && os.Getenv("CI") == "" && termName != "dumb" && termName != "emacs-color",
		progressInPlace: errIsTerminal,
		progressLines:   termName == "dumb" || !stdinIsTerminal(),
		color:           isTerminal(out) && os.Getenv("NO_COLOR") == "" && termName != "dumb",
		now:             time.Now,
		frames:          spinnerFrames,
	}
	if runtime.GOOS == "windows" {
		u.frames = windowsSpinnerFrames
	}
	u.width = func() int {
		if file, ok := errOut.(*os.File); ok {
			if width, _, err := term.GetSize(int(file.Fd())); err == nil && width > 0 {
				return width
			}
		}
		return 80
	}
	return u
}

func (u *ui) styled(code, text string) string {
	if !u.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// log writes a line to stdout.
func (u *ui) log(message string) {
	if u.json {
		return
	}
	u.interrupt(func() { fmt.Fprintln(u.out, message) })
}

// info writes a line to stdout in the dim style.
func (u *ui) infoLine(message string) {
	u.log(u.styled("2", message))
}

// warn writes a warning to stderr.
func (u *ui) warn(message string) {
	if u.json {
		return
	}
	u.interrupt(func() { fmt.Fprintf(u.errOut, "%s %s\n", u.styled("1;33", "Warning:"), message) })
}

// interrupt runs a function that writes output.  An animated spinner line
// is erased before and drawn again after.
func (u *ui) interrupt(write func()) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if u.spinning && u.animated {
		u.eraseSpinner()
		write()
		u.drawSpinner(true)
		return
	}
	write()
}

// Start begins an action.  The spinner writes to stdout.
func (u *ui) Start(action string) {
	if u.json {
		return
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()
	wasActive := u.spinning && u.active
	u.action, u.status, u.spinning = action, "", true
	if u.animated {
		u.stopAnimation()
		u.eraseSpinner()
		u.drawSpinner(false)
		u.startAnimation()
	} else {
		if wasActive {
			io.WriteString(u.out, "\n")
		}
		io.WriteString(u.out, action+"...")
	}
	u.active = true
}

// Stop ends the action with a message, "done" when none is given.
func (u *ui) Stop(message ...string) {
	if u.json {
		return
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if !u.spinning {
		return
	}
	status := "done"
	if len(message) > 0 {
		status = message[0]
	}
	if u.animated {
		u.stopAnimation()
		u.eraseSpinner()
		u.status = status
		u.drawSpinner(false)
		u.drawn = ""
	} else if u.active {
		io.WriteString(u.out, " "+status+"\n")
	} else {
		// The action was paused: its line has ended, so it is written
		// again with the status.
		io.WriteString(u.out, u.action+"... "+status+"\n")
	}
	u.spinning, u.active = false, false
}

// stopWithError ends an action in progress with the status "Error", as
// the sf CLI does when a command fails.
func (u *ui) stopWithError() {
	u.Stop(u.styled("1;31", "Error"))
}

// pause runs a function that writes output while an action is in
// progress.
func (u *ui) pause(write func()) {
	if u.json {
		return
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if !u.spinning || !u.active {
		write()
		return
	}
	if u.animated {
		u.eraseSpinner()
		write()
		u.drawSpinner(true)
		return
	}
	io.WriteString(u.out, "\n")
	u.active = false
	write()
}

func (u *ui) startAnimation() {
	stop := make(chan struct{})
	u.stopAnimator = stop
	interval := 100 * time.Millisecond
	if runtime.GOOS == "windows" {
		interval = 500 * time.Millisecond
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				u.mutex.Lock()
				if u.stopAnimator == stop {
					u.eraseSpinner()
					u.drawSpinner(true)
				}
				u.mutex.Unlock()
			case <-stop:
				return
			}
		}
	}()
}

func (u *ui) stopAnimation() {
	if u.stopAnimator != nil {
		close(u.stopAnimator)
		u.stopAnimator = nil
	}
}

func (u *ui) drawSpinner(withFrame bool) {
	frame := ""
	if withFrame {
		frame = " " + u.styled("35", u.frames[u.frameIndex])
		u.frameIndex = (u.frameIndex + 1) % len(u.frames)
	}
	status := ""
	if u.status != "" {
		status = " " + u.status
	}
	plain := u.action + "..."
	if withFrame {
		plain += " x"
	}
	u.drawn = plain + status + "\n"
	io.WriteString(u.out, u.action+"..."+frame+status+"\n")
}

// eraseSpinner moves the cursor to the start of the spinner line and
// erases from there to the end of the screen.
func (u *ui) eraseSpinner() {
	if u.drawn == "" {
		return
	}
	width := u.width()
	lines := 0
	for _, line := range strings.Split(u.drawn, "\n") {
		lines += (utf8.RuneCountInString(stripStyles(line)) + width - 1) / width
	}
	io.WriteString(u.out, "\x1b[G\x1b["+strconv.Itoa(lines)+"A\x1b[J")
	u.drawn = ""
}

func stripStyles(text string) string {
	for {
		start := strings.Index(text, "\x1b[")
		if start < 0 {
			return text
		}
		end := strings.IndexByte(text[start:], 'm')
		if end < 0 {
			return text
		}
		text = text[:start] + text[start+end+1:]
	}
}

func (u *ui) progressText() string {
	completed := 0
	if u.total > 0 {
		completed = int(float64(u.value)/float64(u.total)*progressBarSize + 0.5)
	}
	completed = max(0, min(completed, progressBarSize))
	return fmt.Sprintf("MUTATION TESTING PROGRESS | %s%s | %d/%d %s", strings.Repeat("█", completed), strings.Repeat("░", progressBarSize-completed), u.value, u.total, u.info)
}

// renderProgress writes the progress to stderr.  final is true for the
// last state.
func (u *ui) renderProgress(final bool) {
	text := u.progressText()
	switch {
	case u.progressInPlace:
		if text != u.lastProgress {
			shown := []rune(text)
			if width := u.width(); len(shown) > width {
				shown = shown[:width]
			}
			io.WriteString(u.errOut, "\x1b[1G"+string(shown)+"\x1b[0K")
			u.lastProgress = text
		}
		if final {
			io.WriteString(u.errOut, "\n")
		}
	case u.progressLines:
		if final || (text != u.lastProgress && u.now().Sub(u.lastProgressAt) >= progressLineInterval) {
			io.WriteString(u.errOut, text+"\n")
			u.lastProgress, u.lastProgressAt = text, u.now()
		}
	}
}

// Start of the progress.  A second start does nothing.
func (u *ui) startProgress(total int, info string) {
	if u.progressStarted {
		return
	}
	u.progressStarted = true
	if u.json {
		return
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.progressActive, u.total, u.value, u.info = true, total, 0, info
	u.lastProgressAt = u.now()
	if u.progressInPlace {
		u.renderProgress(false)
	}
}

func (u *ui) updateProgress(completed int, info string) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if !u.progressActive {
		return
	}
	u.value, u.info = completed, info
	u.renderProgress(false)
}

func (u *ui) finishProgress(info string) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if !u.progressActive {
		return
	}
	u.value, u.info = u.total, info
	u.progressActive = false
	u.renderProgress(true)
}

func (u *ui) stopProgress() {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if !u.progressActive {
		return
	}
	u.progressActive = false
	u.renderProgress(true)
}

// progress adapts the ui to the progress interface of package service.
type progress struct{ ui *ui }

func (p progress) Start(total int, info string)      { p.ui.startProgress(total, info) }
func (p progress) Update(completed int, info string) { p.ui.updateProgress(completed, info) }
func (p progress) Finish(info string)                { p.ui.finishProgress(info) }
func (p progress) Stop()                             { p.ui.stopProgress() }
