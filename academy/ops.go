package main

// Ops runs the exercises.
//
// Sandbox courses (Linux, Vim, shell, Git, SQL): one image per course, built from
// its Dockerfile, and one container per section. The section folder is copied into the container with
// `docker cp` (not bind-mounted), which works no matter where the academy runs -
// natively, or inside its own container on Windows - because the Docker client
// streams the files and no host path has to line up.
//
// Host courses (Docker, AWS): start/verify/reset/stop are delegated to the course's
// own runner.sh, so `./course.sh` and the academy stay interchangeable.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var errNotStarted = errors.New("not started")

type Ops struct {
	Repo     string
	InDocker bool // the academy itself runs inside a container (academy.sh / academy.cmd)
	Status   func(string)
	tmpDir   string // private (0700) scratch dir, created on first use
}

// scratch returns a private directory for the files handed to shells. It is created
// with os.MkdirTemp (mode 0700), never a fixed name in the shared temp dir, so no
// other local user can plant or swap the rc file bash is told to run.
func (o *Ops) scratch() (string, error) {
	if o.tmpDir == "" {
		d, err := os.MkdirTemp("", "academy-*")
		if err != nil {
			return "", err
		}
		o.tmpDir = d
	}
	return o.tmpDir, nil
}

// CheckFile is where a check run during a section's terminal session (the
// terminal's `check`, or the questions pane) leaves its output, so leaving the
// terminal can use it instead of checking all over again.
func (o *Ops) CheckFile(s *Section) string {
	dir, err := o.scratch()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "check-"+strings.NewReplacer("/", "_", "\\", "_").Replace(s.Key())+".txt")
}

// FocusFile holds the ID of the question the questions pane is showing, so the
// terminal's `check` can lead with that one (see checkView).
func (o *Ops) FocusFile(s *Section) string {
	dir, err := o.scratch()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "focus-"+strings.NewReplacer("/", "_", "\\", "_").Replace(s.Key())+".txt")
}

// TakeCheck returns (and removes) the output of the last check made during the
// session that just ended, if there was one with results in it.
func (o *Ops) TakeCheck(s *Section) (string, bool) {
	p := o.CheckFile(s)
	if p == "" {
		return "", false
	}
	b, err := os.ReadFile(p)
	_ = os.Remove(p)
	out := string(b)
	return out, err == nil && strings.ContainsAny(out, "✅❌")
}

// Cleanup removes the private scratch dir. Called when the academy exits.
func (o *Ops) Cleanup() {
	if o.tmpDir != "" {
		_ = os.RemoveAll(o.tmpDir)
	}
}

// writeScratch writes name inside the private dir and returns its path.
func (o *Ops) writeScratch(name, content string) (string, error) {
	dir, err := o.scratch()
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, name)
	// 0644 inside a 0700 dir: private on this machine, yet still readable by the
	// sandbox's student user after `docker cp` hands the file over as root.
	return p, os.WriteFile(p, []byte(content), 0o644)
}

func (o *Ops) say(msg string) {
	if o.Status != nil {
		o.Status(msg)
	}
}

func run(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func docker(args ...string) (string, error) { return run("", nil, "docker", args...) }

func (o *Ops) DockerVersion() (string, error) {
	if _, err := exec.LookPath("docker"); err != nil {
		return "", errors.New("Docker is not installed")
	}
	out, err := docker("version", "--format", "{{.Server.Version}}")
	if err != nil {
		return "", errors.New("Docker is not running - start Docker Desktop")
	}
	return strings.TrimSpace(out), nil
}

// States maps container name -> state (running, exited, ...).
func (o *Ops) States() map[string]string {
	out, err := docker("ps", "-a", "--format", "{{.Names}}\t{{.State}}")
	m := map[string]string{}
	if err != nil {
		return m
	}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if name, state, ok := strings.Cut(l, "\t"); ok {
			m[name] = state
		}
	}
	return m
}

// nativeBash: host-course runners (runner.sh) run in the local bash on macOS, Linux,
// WSL and inside the academy container. Windows has no bash, so there the runner
// runs in the course's own small runner image instead - exactly what course.cmd does.
func nativeBash() bool {
	if runtime.GOOS == "windows" {
		return false
	}
	_, err := exec.LookPath("bash")
	return err == nil
}

// RunnerCmd is the command that runs a host course's runner.sh with args. launcher is
// what the runner prints in its hints ("amigos aws", or "academy" inside the app);
// tty asks for an interactive terminal (aws login waits for a pasted code).
func (o *Ops) RunnerCmd(c *Course, launcher string, tty bool, args ...string) (*exec.Cmd, error) {
	if nativeBash() {
		cmd := exec.Command("bash", append([]string{filepath.Join(c.Dir, "runner.sh")}, args...)...)
		cmd.Dir = c.Dir
		cmd.Env = append(os.Environ(), "COURSE_LAUNCHER="+launcher)
		return cmd, nil
	}
	if err := o.ensureImage(c); err != nil {
		return nil, err
	}
	courseCwd := "/"
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(c.Dir, wd); err == nil && !strings.HasPrefix(rel, "..") {
			courseCwd = strings.TrimSuffix("/course/"+filepath.ToSlash(rel), "/.")
		}
	}
	dargs := []string{"run", "--rm", "-i"}
	if tty {
		dargs = append(dargs, "-t")
	}
	dargs = append(dargs, "-e", "COURSE_LAUNCHER="+launcher, "-e", "COURSE_CWD="+courseCwd,
		"-v", "/var/run/docker.sock:/var/run/docker.sock", "-v", c.Dir+":/course", "-w", "/course",
		c.Image())
	return exec.Command("docker", append(dargs, args...)...), nil
}

func (o *Ops) runner(c *Course, args ...string) (string, error) {
	cmd, err := o.RunnerCmd(c, "academy", false, args...)
	if err != nil {
		return err.Error(), err
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// bannerCmd prints a banner (the section's questions) on the terminal it is handed,
// then runs the shell. It replaces an `sh -c 'printf ...; exec ...'` wrapper, so it
// works the same on Windows, where there is no sh.
type bannerCmd struct {
	*exec.Cmd
	banner string
	sec    *Section
}

func (b *bannerCmd) SetStdin(r io.Reader)  { b.Cmd.Stdin = r }
func (b *bannerCmd) SetStdout(w io.Writer) { b.Cmd.Stdout = w }
func (b *bannerCmd) SetStderr(w io.Writer) { b.Cmd.Stderr = w }
func (b *bannerCmd) Run() error {
	tip := ""
	if b.sec != nil {
		var ok bool
		if ok, tip = splitCheck(b.Cmd.Stdout); ok {
			if done, err := b.runSplit(); done {
				return err
			}
		}
	}
	if b.Cmd.Stdout != nil {
		fmt.Fprint(b.Cmd.Stdout, b.banner)
		if tip != "" {
			w := min(max(termWidth()-4, 40), 100)
			fmt.Fprint(b.Cmd.Stdout, indent(sAmber.Render(lipgloss.NewStyle().Width(w).Render(tip)), margin)+"\n\n")
		}
	}
	return b.Cmd.Run()
}

// RunInTerminal runs an interactive command on this process's own terminal.
func RunInTerminal(c tea.ExecCommand) error {
	c.SetStdin(os.Stdin)
	c.SetStdout(os.Stdout)
	c.SetStderr(os.Stderr)
	return c.Run()
}

func (o *Ops) hostSandbox(s *Section) string {
	return filepath.Join(s.Course.Dir, "sandbox", s.Slug)
}

// ---- sandbox (Ubuntu container) plumbing ---------------------------------------

// ensureImage builds the course image, and rebuilds it whenever the course
// Dockerfile changes (its hash is stored as an image label).
func (o *Ops) ensureImage(c *Course) error {
	sum := sha256.Sum256([]byte(readFile(filepath.Join(c.Dir, "Dockerfile"))))
	want := hex.EncodeToString(sum[:8])
	have, err := docker("image", "inspect", "-f", `{{ index .Config.Labels "academy.dockerfile" }}`, c.Image())
	if err == nil && strings.TrimSpace(have) == want {
		return nil
	}
	o.say(fmt.Sprintf("Building the %s image - first time only, about a minute", c.Title))
	if out, err := docker("build", "--label", "academy.dockerfile="+want, "-t", c.Image(), c.Dir); err != nil {
		return fmt.Errorf("could not build the %s image:\n%s", c.Title, tail(out, 15))
	}
	return nil
}

// ensureContainer creates (or restarts) the section container and syncs the
// exercise files into it. Returns errNotStarted if create is false and it is missing.
func (o *Ops) ensureContainer(s *Section, create bool) error {
	c := s.Course
	name := c.Container(s)
	state, err := docker("inspect", "-f", "{{.State.Running}}", name)
	woke := false
	switch {
	case err != nil && !create:
		return errNotStarted
	case err != nil:
		o.say("Starting a fresh Ubuntu sandbox")
		if out, err := docker("run", "-dit", "--name", name, c.Image()); err != nil {
			return fmt.Errorf("could not start the sandbox:\n%s", tail(out, 10))
		}
	case strings.TrimSpace(state) != "true":
		o.say("Waking your sandbox up")
		if out, err := docker("start", name); err != nil {
			return fmt.Errorf("could not restart the sandbox:\n%s", tail(out, 10))
		}
		woke = true
	}
	// Keep /exercise in step with the repo.
	if out, err := docker("cp", s.Dir+string(filepath.Separator)+".", name+":/exercise"); err != nil {
		return fmt.Errorf("could not copy the exercise into the sandbox:\n%s", tail(out, 10))
	}
	// A restart (Docker or the machine rebooted) kills background processes the seed
	// started, like a local web service. A section's optional wake.sh brings them back.
	if woke {
		_, _ = docker("exec", name, "bash", "-lc", "test -f /exercise/wake.sh && test -d ~/sandbox && bash /exercise/wake.sh; true")
	}
	return nil
}

// Prepare gets a section ready to work in: image, container, seeded scenario.
func (o *Ops) Prepare(s *Section) error {
	c := s.Course
	if c.Kind == KindHost {
		if exists(o.hostSandbox(s)) {
			return nil
		}
		msg := "Setting up the scenario on your Docker daemon (pulling images)"
		if c.AWS {
			msg = "Getting the AWS checker ready"
		}
		o.say(msg)
		if out, err := o.runner(c, "start", s.Slug); err != nil {
			return fmt.Errorf("seeding failed:\n%s", tail(out, 15))
		}
		return os.MkdirAll(o.hostSandbox(s), 0o755)
	}
	if err := o.ensureImage(c); err != nil {
		return err
	}
	if err := o.ensureContainer(s, true); err != nil {
		return err
	}
	o.say("Seeding the scenario")
	if out, err := docker("exec", c.Container(s), "bash", "-lc", "test -d ~/sandbox || bash /exercise/seed.sh"); err != nil {
		return fmt.Errorf("seeding failed:\n%s", tail(out, 15))
	}
	return nil
}

// Shell is the interactive command the academy hands the terminal to. banner is
// printed first (the section's questions); inside bash a `questions` command prints
// it again, so the questions are never more than one word away.
func (o *Ops) Shell(s *Section, banner string) *bannerCmd {
	c := s.Course
	wrap := func(args ...string) *bannerCmd {
		return &bannerCmd{Cmd: exec.Command(args[0], args[1:]...), banner: banner, sec: s}
	}
	qFile, qErr := o.writeScratch("questions.txt", banner)

	if c.Kind == KindHost && !nativeBash() {
		// Windows: a PowerShell in the course folder, with the same two commands.
		self, _ := os.Executable()
		ps := "function check { & " + psq(self) + " " + CourseAlias(c) + " verify " + s.Slug + " }; " +
			"function questions { Get-Content " + psq(qFile) + " }"
		if c.AWS {
			ps += "; function login { & " + psq(self) + " aws login }; function whoami { & " + psq(self) + " aws whoami }" +
				"; function logout { & " + psq(self) + " aws logout }"
		}
		for _, sc := range []struct{ name, verb, q string }{
			{"cleanup", "stop", cleanupQuestion(s)}, {"reset", "reset", resetQuestion(s)},
		} {
			ps += "; function " + sc.name + " { if ((Read-Host " + psq(sc.q+" [y/N]") + ") -match '^(y|yes)$') { & " +
				psq(self) + " " + CourseAlias(c) + " " + sc.verb + " " + s.Slug + " } else { 'Nothing changed.' } }"
		}
		if cFile, err := o.writeScratch("commands.txt", "\n"+renderCommands(shellCommands(s, false))+"\n"); err == nil {
			ps += "; function commands { Get-Content " + psq(cFile) + " }"
		}
		cmd := wrap("powershell", "-NoLogo", "-NoExit", "-Command", ps)
		cmd.Dir = c.Dir
		return cmd
	}

	if c.Kind == KindHost {
		// Docker course: a clean bash with our own rc (Alpine's rc files would
		// replace the prompt). `check` runs the same grader as the app.
		sb := o.hostSandbox(s)
		_ = os.MkdirAll(sb, 0o755)
		rcText := "[ -f ~/.bashrc ] && [ -z \"$ACADEMY_IN_DOCKER\" ] && . ~/.bashrc\n" +
			"PS1='\\[\\e[38;2;167;139;250m\\]amigoscode\\[\\e[0m\\]:\\W \\$ '\n"
		if qErr == nil {
			rcText += "questions() { cat " + shq(qFile) + "; }\n"
		}
		if o.InDocker {
			// This shell lives in the academy container, where localhost is the
			// container itself. Send curl's localhost to the student's machine, so
			// `curl localhost:8080` reaches the ports their containers publish.
			rcText += "curl() { command curl --connect-to localhost::host.docker.internal: --connect-to 127.0.0.1::host.docker.internal: \"$@\"; }\n"
		}
		if c.AWS {
			runner := "COURSE_LAUNCHER=academy bash " + shq(filepath.Join(c.Dir, "runner.sh"))
			rcText += "login() { " + runner + " login; }\nwhoami() { " + runner + " whoami; }\nlogout() { " + runner + " logout; }\n"
			// `aws login` here would run the student's own AWS CLI (which may refuse, or
			// sign in the wrong thing). In this terminal it means the course checker.
			rcText += "aws() { case \"$1\" in login|whoami|logout) echo '(the course checker - same as typing: '\"$1\"')'; \"$1\" ;; *) command aws \"$@\" ;; esac; }\n"
		}
		// cleanup / reset: the section's clean.sh deletes everything it built (AWS
		// resources, or Docker containers, images, volumes and networks). Asked first.
		runnerSh := "COURSE_LAUNCHER=academy bash " + shq(filepath.Join(c.Dir, "runner.sh"))
		ask := func(q string) string {
			return "printf '%s [y/N] ' " + shq(q) + "; read -r a; case \"$a\" in y|Y|yes|YES) ;; *) echo 'Nothing changed.'; return 1 ;; esac; "
		}
		rcText += "cleanup() { " + ask(cleanupQuestion(s)) + runnerSh + " stop " + shq(s.Slug) + "; mkdir -p \"$SB\"; }\n"
		rcText += "reset() { " + ask(resetQuestion(s)) + runnerSh + " reset " + shq(s.Slug) + "; }\n"
		if cFile, err := o.writeScratch("commands.txt", "\n"+renderCommands(shellCommands(s, false))+"\n"); err == nil {
			rcText += "commands() { cat " + shq(cFile) + "; }\n"
		}
		rcText += commandsHint(shellCommands(s, true))
		switch {
		case s.Verify != "":
			// tee: the result is kept, so leaving needn't check again (see TakeCheck)
			// `check` leads with the question on screen in the pane and sums up the
			// rest; `check --all` (or no pane) prints every check. Either way every
			// check runs - they build on each other - and the result is saved.
			cf, ff := o.CheckFile(s), o.FocusFile(s)
			_ = os.Remove(cf)
			_ = os.Remove(ff)
			verify := "COURSE_LAUNCHER=academy bash " + shq(filepath.Join(c.Dir, "runner.sh")) + " verify " + shq(s.Slug)
			self, _ := os.Executable()
			rcText += "check() {\n" +
				"  if [ \"$1\" = --all ] || [ ! -s " + shq(ff) + " ]; then " + verify + " 2>&1 | tee " + shq(cf) + "\n" +
				"  else printf '  Checking your work...\\r'; " + verify + " >" + shq(cf) + " 2>&1; printf '\\033[2K'; " +
				shq(self) + " __check " + shq(cf) + " " + shq(ff) + "; fi\n" +
				"  " + checkFooter + "\n}\n"
		case s.SelfCheck != "":
			base := ""
			if o.InDocker {
				base = "BASE_URL=http://host.docker.internal:8080 "
			}
			rcText += "check() { " + base + "bash " + shq(s.SelfCheck) + "; }\n"
		default:
			rcText += "check() { echo 'This capstone has no auto-check - a human reviews it in the Academy.'; }\n"
		}
		cmd := wrap("bash", "--noprofile", "--norc", "-i")
		if rc, err := o.writeScratch("host.rc", rcText); err == nil {
			cmd = wrap("bash", "--noprofile", "--rcfile", rc, "-i")
		}
		// The lessons are written from the course folder (`cd sandbox/03-volumes/site`).
		cmd.Dir = c.Dir
		// BASH_SILENCE_DEPRECATION_WARNING: no "default shell is now zsh" notice on macOS.
		cmd.Env = append(os.Environ(), "SB="+sb, "BASH_SILENCE_DEPRECATION_WARNING=1", "AMIGOS_CHECK_FILE="+o.CheckFile(s), "AMIGOS_FOCUS_FILE="+o.FocusFile(s))
		return cmd
	}

	// Ubuntu sandbox: drop the questions and a tiny rc file into the container. The rc
	// sources the student's own ~/.bashrc first, so the shell behaves exactly as
	// a plain `bash` would - it just also knows `questions` and `check`. If anything
	// fails, fall back to a plain shell rather than pointing bash at a file we didn't write.
	name := c.Container(s)
	plainShell := wrap("docker", "exec", "-it", "-w", "/home/student/sandbox", name, "bash")
	funcs := "questions() { cat /tmp/academy-questions.txt; }\n" +
		"check() { ( cd ~/sandbox && bash /exercise/verify.sh ); " + checkFooter + "; }\n"
	funcs += commandsHint([]shellCmd{{"check", ""}, {"questions", ""}, {"exit", ""}})
	rc, err := o.writeScratch("sandbox.rc", "[ -f ~/.bashrc ] && . ~/.bashrc\n"+funcs)
	if err != nil || qErr != nil {
		return plainShell
	}
	if _, err := docker("cp", qFile, name+":/tmp/academy-questions.txt"); err != nil {
		return plainShell
	}
	if _, err := docker("cp", rc, name+":/tmp/academy.rc"); err != nil {
		return plainShell
	}
	if c.PSQL {
		if cmd := o.psqlShell(name, wrap); cmd != nil {
			return cmd
		}
		return plainShell
	}
	// Students who switched their login shell (chsh -s /bin/zsh) get that shell, with
	// the same two commands: zsh reads $ZDOTDIR/.zshrc, which sources their ~/.zshrc.
	if zrc, err := o.writeScratch("sandbox.zshrc", "unset ZDOTDIR\n[ -f ~/.zshrc ] && . ~/.zshrc\n"+funcs); err == nil {
		if _, err := docker("exec", name, "mkdir", "-p", "/tmp/academy-zsh"); err == nil {
			_, _ = docker("cp", zrc, name+":/tmp/academy-zsh/.zshrc")
		}
	}
	const login = `sh="$(getent passwd "$(id -un)" | cut -d: -f7)"
case "$sh" in */zsh) [ -f /tmp/academy-zsh/.zshrc ] && ZDOTDIR=/tmp/academy-zsh exec "$sh" -i ;; esac
exec bash --rcfile /tmp/academy.rc -i`
	return wrap("docker", "exec", "-it", "-w", "/home/student/sandbox", name, "bash", "-c", login)
}

// psqlShell opens an SQL course's sandbox straight in psql, connected to the
// section's database (the PGDATABASE its seed.sh exported). Inside psql, :check
// grades the work and :questions prints the questions; exit goes back. Returns nil
// if the helper files can't be put in place, so the caller falls back to bash.
func (o *Ops) psqlShell(name string, wrap func(...string) *bannerCmd) *bannerCmd {
	files := map[string]string{
		"/tmp/academy-check": "cd ~/sandbox && bash /exercise/verify.sh\n" + checkFooter + "\n",
		"/tmp/academy.psqlrc": `\set QUIET on
\set check '\\! bash /tmp/academy-check'
\set questions '\\! cat /tmp/academy-questions.txt'
\setenv PSQL_EDITOR nano
\set academy_rc ` + "`test -f ~/.psqlrc && echo 1 || echo 0`" + `
\if :academy_rc
  \i ~/.psqlrc
\endif
\unset academy_rc
\set QUIET off
`,
	}
	for dst, text := range files {
		f, err := o.writeScratch(filepath.Base(dst), text)
		if err != nil {
			return nil
		}
		if _, err := docker("cp", f, name+":"+dst); err != nil {
			return nil
		}
	}
	const launch = `eval "$(grep -h '^export PG' ~/.bashrc 2>/dev/null)"
pg_isready -q || sudo service postgresql start >/dev/null 2>&1
for _ in $(seq 1 50); do pg_isready -q && break; sleep 0.2; done
export PSQLRC=/tmp/academy.psqlrc
psql
if [ $? = 2 ]; then
  printf '\nCould not open the %s database - connecting to your own database instead.\nPress r in the Academy to start this section over.\n\n' "${PGDATABASE:-student}"
  PGDATABASE=student exec psql
fi`
	return wrap("docker", "exec", "-it", "-w", "/home/student/sandbox", name, "bash", "-c", launch)
}

// checkFooter is printed after `check` inside a sandbox.
const checkFooter = `printf '\n  \033[2mKeep going - type exit when you are done and your progress is saved.\033[0m\n'`

// shq single-quotes s for bash.
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// psq single-quotes s for PowerShell.
func psq(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func (o *Ops) Verify(s *Section) (string, error) {
	c := s.Course
	if c.Kind == KindHost {
		if s.Verify == "" {
			if s.SelfCheck == "" {
				return "", errors.New("this section is reviewed by a human in the Academy - no auto-grader")
			}
			env := []string{}
			if o.InDocker {
				env = append(env, "BASE_URL=http://host.docker.internal:8080")
			}
			return run(o.hostSandbox(s), env, "bash", s.SelfCheck)
		}
		out, _ := o.runner(c, "verify", s.Slug)
		return out, nil
	}
	if err := o.ensureContainer(s, false); err != nil {
		return "", err
	}
	out, err := docker("exec", "-w", "/home/student/sandbox", c.Container(s), "bash", "/exercise/verify.sh")
	if err != nil && !strings.ContainsAny(out, "✅❌") {
		return out, fmt.Errorf("the grader could not run:\n%s", tail(out, 10))
	}
	return out, nil
}

func (o *Ops) Reset(s *Section) error {
	c := s.Course
	if c.Kind == KindHost {
		msg := "Removing this section's containers and re-seeding"
		if c.AWS {
			msg = "Deleting what this section created in your AWS account and setting it up again"
		}
		o.say(msg)
		if out, err := o.runner(c, "reset", s.Slug); err != nil {
			return fmt.Errorf("reset failed:\n%s", tail(out, 15))
		}
		return nil
	}
	// Start over = a brand-new container. That resets everything the student
	// changed, not just ~/sandbox: git config, users they added, their shell, history.
	o.say("Throwing the old sandbox away")
	_, _ = docker("rm", "-f", c.Container(s))
	return o.Prepare(s)
}

func (o *Ops) Stop(s *Section) error {
	c := s.Course
	if c.Kind == KindHost {
		o.say("Cleaning up everything this section created")
		_, err := o.runner(c, "stop", s.Slug)
		return err
	}
	o.say("Removing the sandbox container")
	_, _ = docker("rm", "-f", c.Container(s))
	return nil
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(StripANSI(s), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// commandsHint is bash rc that prints the terminal's commands on one dim line after
// every command (not before the first prompt: the full list is printed then), so
// they are always in view without scrolling up.
func commandsHint(cmds []shellCmd) string {
	var names []string
	for _, c := range cmds {
		names = append(names, c.name)
	}
	line := sFaint.Render("  commands: " + strings.Join(names, " · "))
	return "__amigos_hint() { local rc=$?; [ -n \"$__amigos_shown\" ] && printf '%s\\n' " + shq(line) + "; __amigos_shown=1; return $rc; }\n" +
		"PROMPT_COMMAND=\"__amigos_hint${PROMPT_COMMAND:+; $PROMPT_COMMAND}\"\n"
}

// checkView prints a saved check (file) for the terminal's `check`: the question in
// focus (its ID in focusFile) in full, then one line for the rest of the section.
func checkView(file, focusFile string) int {
	b, err := os.ReadFile(file)
	if err != nil {
		return fail("no check output: %v", err)
	}
	out := string(b)
	f, _ := os.ReadFile(focusFile)
	focus := strings.TrimSpace(string(f))
	res := ParseResult(out)
	if focus == "" || len(res.Checks) == 0 {
		fmt.Print(out)
		return 0
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	first, score := -1, len(lines)
	for i, l := range lines {
		plain := StripANSI(l)
		if first < 0 && checkRe.MatchString(plain) {
			first = i
		}
		if scoreRe.MatchString(plain) {
			score = i
		}
	}
	// what the checker said before the checks (signed out, wrong kind of account...)
	for _, l := range lines[:max(first, 0)] {
		fmt.Println(l)
	}
	shown := false
	for _, c := range res.Checks {
		if c.ID == focus {
			mark := "✅"
			if !c.OK {
				mark = "❌"
			}
			fmt.Printf("  %s %s %s\n", mark, c.ID, c.Text)
			shown = true
		}
	}
	if !shown {
		fmt.Println(sFaint.Render("  " + focus + " has nothing to check - it is a drill, or graded with the others below."))
	}
	var failing []string
	for _, c := range res.Checks {
		if !c.OK && c.ID != "" && !contains(failing, c.ID) {
			failing = append(failing, c.ID)
		}
	}
	total := res.Pass + res.Fail
	sum := fmt.Sprintf("All checks: %d/%d pass", res.Pass, total)
	if len(failing) > 0 {
		sum += " · still ❌: " + strings.Join(failing, ", ")
	} else if total > 0 {
		sum += " ✔"
	}
	fmt.Println()
	fmt.Println("  " + sum + sFaint.Render("   (check --all for details)"))
	// and what it said after the score (the region reminder)
	for _, l := range lines[min(score+1, len(lines)):] {
		fmt.Println(l)
	}
	return 0
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}
