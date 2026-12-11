package main

// Side-by-side mode: the sandbox shell on the left, the section's questions on the
// right, kept on screen while the student works. It uses tmux, which does the
// terminal splitting; without tmux (or on a narrow terminal, or on Windows) the
// shell opens full width with the questions printed at the top, as before.
//
//   - Outside tmux: a private tmux server (its own socket and config, so the
//     student's ~/.tmux.conf and sessions are untouched) with two panes. When the
//     shell exits, the server is shut down and control comes back here.
//   - Already inside tmux: the questions open as a pane next to the current one,
//     the shell runs where the student is, and the pane is closed afterwards.
//
// The right pane runs `amigos __pane <section key>`: a small scrollable viewer
// that re-renders the questions to the pane's width (see runPane).

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// splitMinWidth: below this many columns two panes are too cramped to be useful.
const splitMinWidth = 100

// splitWanted reports whether the shell should open side by side with the questions.
// AMIGOS_SPLIT=0 turns it off.
func splitWanted(stdout any) bool {
	ok, _ := splitCheck(stdout)
	return ok
}

// splitCheck says whether the side-by-side view can open and, when it can't for a
// reason the student can fix, a tip saying how (printed above the questions).
func splitCheck(stdout any) (ok bool, tip string) {
	if runtime.GOOS == "windows" || os.Getenv("AMIGOS_SPLIT") == "0" {
		return false, ""
	}
	if f, isFile := stdout.(*os.File); !isFile || f != os.Stdout || !interactive() {
		return false, ""
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		how := "brew install tmux"
		if runtime.GOOS == "linux" {
			how = "sudo apt install tmux"
		}
		return false, "Tip: install tmux (" + how + ") and your questions stay beside your terminal while you work."
	}
	if w := termWidth(); w < splitMinWidth {
		return false, fmt.Sprintf("Tip: make this window wider (%d+ columns, it is %d now) and open the section again - your questions then stay beside your terminal.", splitMinWidth, w)
	}
	return true, ""
}

// paneEnv carries the settings that decide which courses and progress file the
// viewer reads, for a tmux server that was started with a different environment.
func paneEnv() []string {
	var out []string
	for _, k := range []string{"ACADEMY_REPO", "AMIGOS_HOME", "ACADEMY_IN_DOCKER", "AMIGOS_SPLIT"} {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func (b *bannerCmd) viewerCmd() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	parts := []string{"exec", "env"}
	for _, kv := range paneEnv() {
		parts = append(parts, shq(kv))
	}
	return strings.Join(append(parts, shq(self), "__pane", shq(b.sec.Key())), " "), nil
}

// splitHeader replaces the full banner in the left pane: the questions are next to
// it, so it lists what can be typed here instead.
func (b *bannerCmd) splitHeader() string {
	return "\x1b[2J\x1b[H\n" + margin + sBold.Render(b.sec.Course.Title+" › "+b.sec.Num+" "+b.sec.Title) +
		sMuted.Render("   ·   your questions are on the right →") + "\n\n" +
		renderCommands(shellCommands(b.sec, true)) + "\n\n"
}

// ---- what can be typed in a section's terminal ----------------------------------

type shellCmd struct{ name, what string }

// shellCommands lists the commands a section's terminal knows (see Ops.Shell, which
// defines them). split leaves out `questions`: they are already on screen.
func shellCommands(s *Section, split bool) []shellCmd {
	c := s.Course
	check, questions := "check", "questions"
	if c.PSQL {
		check, questions = ":check", ":questions"
	}
	out := []shellCmd{{check, "grade your work - as often as you like"}}
	if !split {
		out = append(out, shellCmd{questions, "show the questions again"})
	}
	if c.Kind == KindHost {
		if c.AWS {
			out = append(out,
				shellCmd{"login", "sign the checker in to your AWS account"},
				shellCmd{"whoami", "which AWS account the checker is signed in to"})
		}
		if exists(filepath.Join(s.Dir, "clean.sh")) {
			if c.AWS {
				out = append(out,
					shellCmd{"cleanup", "delete everything this section built in your AWS account (stops the billing)"},
					shellCmd{"reset", "delete it all and set this section up fresh"})
			} else {
				out = append(out,
					shellCmd{"cleanup", "remove this section's containers, images, volumes and networks"},
					shellCmd{"reset", "throw this section away and set it up fresh"})
			}
		}
		if c.AWS {
			out = append(out, shellCmd{"logout", "sign the checker out of your AWS account"})
		}
		out = append(out, shellCmd{"commands", "show this list again"})
	}
	return append(out, shellCmd{"exit", "leave - your work is checked and your progress saved"})
}

func renderCommands(cmds []shellCmd) string {
	var lines []string
	for _, c := range cmds {
		lines = append(lines, margin+sBold.Render(padRight(c.name, 11))+sMuted.Render(c.what))
	}
	return strings.Join(lines, "\n")
}

func cleanupQuestion(s *Section) string {
	if s.Course.AWS {
		return "Delete everything " + s.Num + " " + s.Title + " built in your AWS account?"
	}
	return "Remove everything " + s.Slug + " created (containers, images, volumes, networks) and the files in its sandbox folder?"
}

func resetQuestion(s *Section) string {
	if s.Course.AWS {
		return "Delete everything " + s.Num + " " + s.Title + " built in your AWS account and set the section up fresh?"
	}
	return "Throw away " + s.Slug + "'s containers and the files in its sandbox folder, and set it up fresh?"
}

// runSplit runs the shell side by side with the questions. ok is false when tmux
// could not be set up, and the caller then opens the shell the ordinary way.
func (b *bannerCmd) runSplit() (ok bool, err error) {
	viewer, err := b.viewerCmd()
	if err != nil {
		return false, nil
	}
	cwd, _ := os.Getwd()

	if os.Getenv("TMUX") != "" {
		out, err := exec.Command("tmux", "split-window", "-h", "-d", "-l", "42%", "-c", cwd,
			"-P", "-F", "#{pane_id}", viewer).Output()
		if err != nil {
			return false, nil
		}
		defer exec.Command("tmux", "kill-pane", "-t", strings.TrimSpace(string(out))).Run()
		fmt.Fprint(b.Cmd.Stdout, b.splitHeader())
		return true, b.Cmd.Run()
	}

	dir, err := os.MkdirTemp("", "amigos-split-")
	if err != nil {
		return false, nil
	}
	defer os.RemoveAll(dir)

	// The left pane: same folder, environment and command as the ordinary shell.
	// When it ends, the private server goes with it (TMUX points at it in the pane).
	var sh strings.Builder
	if b.Cmd.Dir != "" {
		sh.WriteString("cd " + shq(b.Cmd.Dir) + " || exit 1\n")
	}
	base := map[string]bool{}
	for _, kv := range os.Environ() {
		base[kv] = true
	}
	for _, kv := range b.Cmd.Env {
		if !base[kv] {
			sh.WriteString("export " + shq(kv) + "\n")
		}
	}
	sh.WriteString("printf '%s' " + shq(b.splitHeader()) + "\n")
	var args []string
	for _, a := range b.Cmd.Args {
		args = append(args, shq(a))
	}
	sh.WriteString(strings.Join(args, " ") + "\n")
	sh.WriteString("tmux kill-server\n")
	launcher := dir + "/shell.sh"
	if err := os.WriteFile(launcher, []byte(sh.String()), 0o600); err != nil {
		return false, nil
	}

	conf := dir + "/tmux.conf"
	if err := os.WriteFile(conf, []byte(splitConf), 0o600); err != nil {
		return false, nil
	}

	sock := fmt.Sprintf("amigos-%d", os.Getpid())
	cmd := exec.Command("tmux", "-L", sock, "-f", conf,
		"new-session", "-s", "amigos", "-c", cwd, "sh "+shq(launcher), ";",
		"split-window", "-h", "-l", "42%", "-c", cwd, viewer, ";",
		"select-pane", "-L")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = b.Cmd.Stdin, b.Cmd.Stdout, b.Cmd.Stderr
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "TMUX=") && !strings.HasPrefix(kv, "TMUX_PANE=") {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	err = cmd.Run()
	// tmux says "[server exited]" as it hands the terminal back; take that line away.
	fmt.Fprint(b.Cmd.Stdout, "\r\x1b[1A\x1b[2K")
	if err != nil {
		// tmux reports an error when its server is shut down under it, which is
		// how every session ends - only treat a failure to start as a failure.
		if ee, isExit := err.(*exec.ExitError); !isExit || ee.ExitCode() == 127 {
			return false, nil
		}
	}
	return true, nil
}

// splitConf is the private tmux server's whole config: the mouse switches panes and
// scrolls, the status line says how it works, and the borders are in the brand colour.
const splitConf = `set -g mouse on
set -g escape-time 0
set -g history-limit 10000
set -g default-terminal "tmux-256color"
set -as terminal-features ",*:RGB"
set -g status-position bottom
set -g status-style "bg=default,fg=#8b84a6"
set -g status-left ""
set -g status-right " click a side to type in it  ·  wheel scrolls  ·  exit (left) ends "
set -g status-right-length 120
set -g window-status-format ""
set -g window-status-current-format ""
set -g pane-border-style "fg=#3b3456"
set -g pane-active-border-style "fg=#a78bfa"
set -g pane-border-lines heavy
`

// ---- the questions pane --------------------------------------------------------

type paneModel struct {
	a        *cli
	sec      *Section
	vp       viewport.Model
	ready    bool
	checking bool
	note     string
}

type paneCheckedMsg struct {
	out string
	err error
}

// runPane is the right-hand pane: the section's questions, scrollable, re-rendered
// to the pane's width. `c` runs the checker and ticks off what passes (the result is
// saved by the Academy when the shell closes, as usual - this pane writes nothing).
func runPane(key string) int {
	a, err := loadCLI()
	if err != nil {
		return fail("%v", err)
	}
	var sec *Section
	for _, c := range a.courses {
		for _, s := range c.Sections {
			if s.Key() == key {
				sec = s
			}
		}
	}
	if sec == nil {
		return fail("no section %s", key)
	}
	p := tea.NewProgram(&paneModel{a: a, sec: sec}, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		return 1
	}
	return 0
}

func (p *paneModel) Init() tea.Cmd { return nil }

func (p *paneModel) content() string {
	m := newModel(p.a.ops, p.a.courses, p.a.prog)
	m.w = p.vp.Width + 2
	text := strings.TrimPrefix(m.shellBanner(p.sec), "\x1b[2J\x1b[H")
	// Drop the banner's closing "type questions / check / exit" line: the left pane
	// says how to check, and this pane has its own footer.
	if i := strings.LastIndex(text, "────"); i >= 0 {
		text = text[:strings.LastIndex(text[:i], "\n")]
	}
	return strings.TrimRight(text, "\n")
}

func (p *paneModel) footer() string {
	left := sMuted.Render(" ↑↓ scroll · ") + sBold.Render("c") + sMuted.Render(" check")
	if p.checking {
		left = sMuted.Render(" Checking your work ...")
	} else if p.note != "" {
		left = " " + p.note
	}
	return lipgloss.NewStyle().MaxWidth(p.vp.Width).Render(left)
}

func (p *paneModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if !p.ready {
			p.vp = viewport.New(msg.Width, msg.Height-1)
			p.ready = true
		} else {
			p.vp.Width, p.vp.Height = msg.Width, msg.Height-1
		}
		p.vp.SetContent(p.content())
		return p, nil
	case paneCheckedMsg:
		p.checking = false
		res := ParseResult(msg.out)
		switch {
		case msg.err == errNotStarted:
			p.note = sRed.Render("Not started yet")
		case msg.err != nil:
			p.note = sRed.Render("✘ " + strings.SplitN(msg.err.Error(), "\n", 2)[0])
		case res.Pass+res.Fail == 0:
			p.note = sMuted.Render("No result - see the check in the left pane")
		default:
			p.a.prog.Get(p.sec.Key()).Apply(res, msg.out)
			mark := sGreen.Render("✔")
			if res.Fail > 0 {
				mark = sBrand.Render("›")
			}
			p.note = fmt.Sprintf("%s %d/%d checks pass", mark, res.Pass, res.Pass+res.Fail)
		}
		off := p.vp.YOffset
		p.vp.SetContent(p.content())
		p.vp.SetYOffset(off)
		return p, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return p, tea.Quit
		case "c":
			if p.checking || (p.sec.Verify == "" && p.sec.SelfCheck == "") {
				return p, nil
			}
			p.checking, p.note = true, ""
			ops, sec := p.a.ops, p.sec
			return p, func() tea.Msg {
				out, err := ops.Verify(sec)
				return paneCheckedMsg{out, err}
			}
		case "g", "home":
			p.vp.GotoTop()
			return p, nil
		case "G", "end":
			p.vp.GotoBottom()
			return p, nil
		}
	}
	var cmd tea.Cmd
	p.vp, cmd = p.vp.Update(msg)
	return p, cmd
}

func (p *paneModel) View() string {
	if !p.ready {
		return ""
	}
	return p.vp.View() + "\n" + p.footer()
}
