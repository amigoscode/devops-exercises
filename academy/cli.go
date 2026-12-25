package main

// The amigos command line. With no arguments it opens the Academy (the TUI); with
// arguments it does one thing and exits, so everything also works from scripts:
//
//   amigos aws login                 course first, then the command
//   amigos aws start vpc
//   amigos verify aws vpc            the command first works too
//   amigos list | progress | doctor | update | version | completion
//
// Course commands reuse the TUI's machinery (Ops, Progress), so progress made here
// shows up in the Academy and the other way round.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

const binName = "amigos"

// courseAliases are the short names students type. A course without an entry gets
// its folder name minus the number ("05-docker" -> "docker"), so adding a course
// still needs no code change. The first alias is the one shown everywhere.
var courseAliases = map[string][]string{
	"devops/01-linux-fundamentals":      {"linux"},
	"devops/02-vim":                     {"vim"},
	"devops/03-linux-for-professionals": {"linux-pro"},
	"devops/04-shell-scripting":         {"bash", "scripting"},
	"devops/05-docker":                  {"docker"},
	"devops/06-aws-essentials":          {"aws"},
	"git/01-git-github-fundamentals":    {"git", "github"},
	"sql/01-up-and-running-with-sql":    {"postgres", "sql-intro"},
	"sql/02-sql-fundamentals":           {"sql"},
	"sql/03-advanced-databases":         {"sql-advanced"},
	"sql/04-database-design":            {"db-design"},
}

func slugName(slug string) string {
	if m := numbered.FindStringSubmatch(slug); m != nil {
		return slug[len(m[1])+1:]
	}
	return slug
}

// CourseAlias is the name a course goes by on the command line.
func CourseAlias(c *Course) string {
	if a := courseAliases[c.ID]; len(a) > 0 {
		return a[0]
	}
	return slugName(c.Slug)
}

func courseNames(c *Course) []string {
	names := append([]string{}, courseAliases[c.ID]...)
	names = append(names, slugName(c.Slug), c.Slug, c.ID, c.Track+"/"+strings.TrimLeft(c.Num, "0"), c.Track+"/"+c.Num)
	return names
}

var (
	courseVerbs = []string{"start", "shell", "read", "verify", "check", "solution", "reset", "stop", "list", "login", "whoami", "logout", "help"}
	globalCmds  = []string{"list", "progress", "doctor", "update", "version", "completion", "help"}
	verbAlias   = map[string]string{"check": "verify", "open": "shell", "lesson": "read", "sections": "list", "ls": "list", "solutions": "solution"}
)

func isVerb(w string) bool {
	if _, ok := verbAlias[w]; ok {
		return true
	}
	for _, v := range courseVerbs {
		if v == w {
			return true
		}
	}
	return false
}

// ---- the app -------------------------------------------------------------------

type cli struct {
	home    Home
	courses []*Course
	ops     *Ops
	prog    *Progress
	json    bool // --json
	yes     bool // -y / --yes
	noShell bool // --no-shell
}

func loadCLI() (*cli, error) {
	h, err := findHome()
	if err != nil {
		return nil, err
	}
	courses, err := LoadCatalog(h.Repo)
	if err != nil || len(courses) == 0 {
		return nil, fmt.Errorf("no courses found in %s", h.Repo)
	}
	a := &cli{home: h, courses: courses, prog: LoadProgress(h.Repo)}
	a.ops = &Ops{Repo: h.Repo, InDocker: os.Getenv("ACADEMY_IN_DOCKER") == "1"}
	a.ops.Status = func(s string) { fmt.Fprintln(os.Stderr, sMuted.Render("› "+s+" ...")) }
	return a, nil
}

func interactive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

func termWidth() int {
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		return w
	}
	return 100
}

func fail(format string, a ...any) int {
	fmt.Fprintln(os.Stderr, sRed.Render("✘ ")+fmt.Sprintf(format, a...))
	return 2
}

// runCLI handles every invocation that has arguments. It returns the exit code.
func runCLI(raw []string) int {
	var args []string
	flags := map[string]bool{}
	for _, a := range raw {
		switch a {
		case "--json", "-y", "--yes", "--no-shell", "-h", "--help", "-v", "--version":
			flags[a] = true
		default:
			args = append(args, a)
		}
	}
	switch {
	case flags["-v"] || flags["--version"]:
		args = []string{"version"}
	case len(args) == 0 && (flags["-h"] || flags["--help"]):
		args = []string{"help"}
	case flags["-h"] || flags["--help"]:
		args = append(args, "help")
	}
	// The daily automatic update, and anything it has to say. Not for the hidden
	// helpers (tab completion, the questions pane, the updater itself) or `update`.
	if len(args) == 0 || !(strings.HasPrefix(args[0], "__") || args[0] == "update" || args[0] == "upgrade" || args[0] == "completion") {
		if n := autoUpdate(); n != "" {
			if len(args) == 0 || args[0] == "tui" || args[0] == "academy" {
				startupNotice = n // the Academy shows it in its status line
			} else if !flags["--json"] {
				fmt.Fprintln(os.Stderr, n)
			}
		}
	}
	if len(args) == 0 {
		return runTUI()
	}

	// Commands that need no courses.
	switch args[0] {
	case "version":
		fmt.Printf("%s %s (%s, %s/%s)\n", binName, version, commit, runtime.GOOS, runtime.GOARCH)
		return 0
	case "completion":
		return cmdCompletion(args[1:])
	case "update", "upgrade":
		return cmdUpdate()
	case "__autoupdate":
		return cmdAutoUpdate()
	}

	a, err := loadCLI()
	if err != nil {
		if args[0] == "help" {
			printHelp(nil)
			return 0
		}
		return fail("%v", err)
	}
	a.json, a.yes, a.noShell = flags["--json"], flags["-y"] || flags["--yes"], flags["--no-shell"]

	switch args[0] {
	case "__complete":
		a.complete(args[1:])
		return 0
	case "__pane":
		if len(args) < 2 {
			return 2
		}
		return runPane(args[1])
	case "__check":
		if len(args) < 3 {
			return 2
		}
		return checkView(args[1], args[2])
	case "help":
		if len(args) > 1 {
			if c, err := a.course(args[1]); err == nil {
				a.courseHelp(c)
				return 0
			}
		}
		printHelp(a)
		return 0
	case "list", "ls", "courses":
		if len(args) > 1 {
			break // "amigos list aws" is the course's own list
		}
		a.listCourses()
		return 0
	case "progress":
		return a.progress()
	case "doctor":
		return a.doctor()
	case "tui", "academy":
		return runTUI()
	}

	// amigos <course> <command> [section]
	if c, err := a.course(args[0]); err == nil {
		return a.courseCmd(c, args[1:])
	}
	// amigos <command> <course> [section]
	if isVerb(args[0]) && len(args) > 1 {
		c, err := a.course(args[1])
		if err != nil {
			return fail("%v", err)
		}
		return a.courseCmd(c, append([]string{args[0]}, args[2:]...))
	}
	_, err = a.course(args[0])
	fmt.Fprintln(os.Stderr, sRed.Render("✘ ")+err.Error())
	fmt.Fprintln(os.Stderr, sMuted.Render("  Run '"+binName+" help' for the commands, '"+binName+" list' for the courses."))
	return 2
}

// course finds a course by any of its names, or a unique beginning of one.
func (a *cli) course(want string) (*Course, error) {
	w := strings.ToLower(strings.TrimSuffix(want, "/"))
	for _, c := range a.courses {
		for _, n := range courseNames(c) {
			if strings.ToLower(n) == w {
				return c, nil
			}
		}
	}
	var hits []*Course
	for _, c := range a.courses {
		for _, n := range courseNames(c) {
			if len(w) >= 2 && strings.HasPrefix(strings.ToLower(n), w) {
				hits = append(hits, c)
				break
			}
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	if len(hits) > 1 {
		var names []string
		for _, c := range hits {
			names = append(names, CourseAlias(c))
		}
		return nil, fmt.Errorf("'%s' could be %s", want, strings.Join(names, ", "))
	}
	if best := closest(w, a.allNames()); best != "" {
		return nil, fmt.Errorf("no course or command called '%s' - did you mean '%s'?", want, best)
	}
	return nil, fmt.Errorf("no course or command called '%s'", want)
}

func (a *cli) allNames() []string {
	names := append([]string{}, globalCmds...)
	names = append(names, courseVerbs...)
	for _, c := range a.courses {
		names = append(names, courseNames(c)...)
	}
	return names
}

// closest returns the name within two typos of w, if there is one.
func closest(w string, names []string) string {
	best, bestD := "", 3
	for _, n := range names {
		if d := editDistance(w, strings.ToLower(n)); d < bestD {
			best, bestD = n, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// section finds a section by number ("6"), folder name ("06-vpc") or part of its
// name ("vpc") - the same rules as the course runners.
func (a *cli) section(c *Course, want string) (*Section, error) {
	w := strings.ToLower(strings.TrimSuffix(want, "/"))
	for _, s := range c.Sections {
		if s.Slug == w {
			return s, nil
		}
	}
	var hits []*Section
	if strings.Trim(w, "0123456789") == "" && w != "" {
		for _, s := range c.Sections {
			if strings.TrimLeft(s.Num, "0") == strings.TrimLeft(w, "0") {
				hits = append(hits, s)
			}
		}
	} else {
		for _, s := range c.Sections {
			if strings.Contains(s.Slug, w) || strings.Contains(strings.ToLower(s.Title), w) {
				hits = append(hits, s)
			}
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	var b strings.Builder
	if len(hits) == 0 {
		fmt.Fprintf(&b, "%s has no section '%s'. Its sections:", c.Title, want)
		hits = c.Sections
	} else {
		fmt.Fprintf(&b, "'%s' matches more than one section:", want)
	}
	for _, s := range hits {
		fmt.Fprintf(&b, "\n    %s", s.Slug)
	}
	return nil, errors.New(b.String())
}

// sectionFor picks the section a command is about: the one named, else the folder
// you are standing in, else the one you last worked on in this course.
func (a *cli) sectionFor(c *Course, args []string, verb string) (*Section, error) {
	if len(args) > 0 {
		return a.section(c, args[0])
	}
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(c.Dir, wd); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
			rel = strings.TrimPrefix(filepath.ToSlash(rel), "sandbox/")
			first, _, _ := strings.Cut(rel, "/")
			for _, s := range c.Sections {
				if s.Slug == first {
					return s, nil
				}
			}
		}
	}
	if strings.HasPrefix(a.prog.Last, c.ID+"/") {
		for _, s := range c.Sections {
			if s.Key() == a.prog.Last {
				fmt.Fprintln(os.Stderr, sMuted.Render("› "+s.Slug+" (the section you were last working on)"))
				return s, nil
			}
		}
	}
	if verb == "start" || verb == "read" {
		for _, s := range c.Sections {
			if a.prog.Peek(s.Key()).Status() != Done {
				fmt.Fprintln(os.Stderr, sMuted.Render("› "+s.Slug+" (your next section)"))
				return s, nil
			}
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "which section? e.g. %s %s %s %s", binName, CourseAlias(c), verb, c.Sections[0].Slug)
	return nil, errors.New(b.String())
}

func (a *cli) launcher(c *Course) string { return binName + " " + CourseAlias(c) }

func (a *cli) courseCmd(c *Course, args []string) int {
	verb := "list"
	if len(args) > 0 {
		verb, args = args[0], args[1:]
	}
	if v, ok := verbAlias[verb]; ok {
		verb = v
	}
	switch verb {
	case "list":
		a.listSections(c)
		return 0
	case "help":
		a.courseHelp(c)
		return 0
	case "login", "whoami", "logout":
		if !c.AWS {
			return fail("%s has no %s - only the AWS course signs in to an account", c.Title, verb)
		}
		return a.runRunner(c, true, nil, verb)
	}
	if !isVerb(verb) {
		// "amigos aws vpc" -> show that section
		s, err := a.section(c, verb)
		if err == nil {
			return a.read(s)
		}
		if strings.Trim(verb, "0123456789") == "" {
			return fail("%v", err)
		}
		if best := closest(verb, courseVerbs); best != "" {
			return fail("%s has no command '%s' - did you mean '%s'?", c.Title, verb, best)
		}
		return fail("%s has no command or section '%s'. Try: %s %s help", c.Title, verb, binName, CourseAlias(c))
	}

	s, err := a.sectionFor(c, args, verb)
	if err != nil {
		return fail("%v", err)
	}
	switch verb {
	case "read":
		return a.read(s)
	case "solution":
		return a.solution(s)
	case "start":
		return a.start(s)
	case "shell":
		return a.shell(s)
	case "verify":
		return a.verify(s)
	case "reset":
		return a.reset(s)
	case "stop":
		return a.stop(s)
	}
	return fail("unknown command %s", verb)
}

// runRunner runs a host course's runner.sh on this terminal. If capture is set,
// the output is also collected there.
func (a *cli) runRunner(c *Course, tty bool, capture io.Writer, args ...string) int {
	cmd, err := a.ops.RunnerCmd(c, a.launcher(c), tty && interactive(), args...)
	if err != nil {
		return fail("%v", err)
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if capture != nil {
		if a.json {
			cmd.Stdout, cmd.Stderr = capture, capture
		} else {
			cmd.Stdout = io.MultiWriter(os.Stdout, capture)
			cmd.Stderr = io.MultiWriter(os.Stderr, capture)
		}
	}
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		return fail("%v", err)
	}
	return 0
}

func (a *cli) touch(s *Section) {
	a.prog.Get(s.Key()).Started = true
	a.prog.Last = s.Key()
	_ = a.prog.Save()
}

func (a *cli) start(s *Section) int {
	c := s.Course
	if c.Kind == KindHost {
		a.touch(s)
		code := a.runRunner(c, true, nil, "start", s.Slug)
		if code == 0 {
			_ = os.MkdirAll(a.ops.hostSandbox(s), 0o755)
			al := CourseAlias(c)
			fmt.Println()
			fmt.Println(sBrand.Render("What to do now"))
			fmt.Println("  " + sBold.Render(padRight(binName+" "+al+" read "+s.Slug, 40)) + sMuted.Render("the lesson and its tasks"))
			if c.AWS {
				fmt.Println("  " + sBold.Render(padRight(binName+" aws login", 40)) + sMuted.Render("sign the checker in, if you haven't this session"))
			}
			fmt.Println("  " + sBold.Render(padRight(binName+" "+al+" verify "+s.Slug, 40)) + sMuted.Render("check your work - as often as you like"))
			fmt.Println("  " + sBold.Render(padRight(binName, 40)) + sMuted.Render("or do it all in the Academy"))
		}
		return code
	}
	return a.shell(s)
}

// shell gets the section ready (seeding it the first time), opens its shell, and
// checks the work when the student leaves it - the same as pressing enter in the TUI.
func (a *cli) shell(s *Section) int {
	if err := a.ops.Prepare(s); err != nil {
		return fail("%v", err)
	}
	a.touch(s)
	if a.noShell || !interactive() {
		fmt.Printf("%s %s is ready. Open it: %s\n", sGreen.Render("✔"), s.Slug, sBold.Render(binName+" "+CourseAlias(s.Course)+" shell "+s.Slug))
		return 0
	}
	m := newModel(a.ops, a.courses, a.prog)
	m.w = termWidth()
	_ = RunInTerminal(a.ops.Shell(s, m.shellBanner(s)))
	a.ops.Cleanup()
	fmt.Println()
	fmt.Println(sMuted.Render("› Checking your work ..."))
	return a.verify(s)
}

type jsonCheck struct {
	ID   string `json:"id,omitempty"`
	OK   bool   `json:"ok"`
	Text string `json:"text"`
}

type jsonResult struct {
	Course    string      `json:"course"`
	Section   string      `json:"section"`
	Passed    int         `json:"passed"`
	Failed    int         `json:"failed"`
	Completed bool        `json:"completed"`
	Checks    []jsonCheck `json:"checks"`
}

func (a *cli) verify(s *Section) int {
	c := s.Course
	var out strings.Builder
	switch {
	case c.Kind == KindHost && s.Verify != "":
		if code := a.runRunner(c, false, &out, "verify", s.Slug); code != 0 && !strings.ContainsAny(out.String(), "✅❌") {
			return code
		}
	case c.Kind == KindHost:
		text, err := a.ops.Verify(s)
		if err != nil {
			return fail("%v", err)
		}
		out.WriteString(text)
		if !a.json {
			fmt.Print(text)
		}
	default:
		if err := a.ops.ensureContainer(s, false); err != nil {
			if err == errNotStarted {
				return fail("nothing to check yet - start the section first: %s %s start %s", binName, CourseAlias(c), s.Slug)
			}
			return fail("%v", err)
		}
		cmd := exec.Command("docker", "exec", "-w", "/home/student/sandbox", c.Container(s), "bash", "/exercise/verify.sh")
		if a.json {
			cmd.Stdout, cmd.Stderr = &out, &out
		} else {
			cmd.Stdout = io.MultiWriter(os.Stdout, &out)
			cmd.Stderr = io.MultiWriter(os.Stderr, &out)
		}
		_ = cmd.Run()
	}

	res := ParseResult(out.String())
	if len(res.Checks) == 0 && res.Pass == 0 && res.Fail == 0 {
		return fail("the grader could not run - see the output above")
	}
	if res.SignedOut {
		return 1 // the checker said so above; progress is left as it was
	}
	sp := a.prog.Get(s.Key())
	just := sp.Apply(res, out.String())
	a.prog.Last = s.Key()
	_ = a.prog.Save()

	if a.json {
		r := jsonResult{Course: CourseAlias(c), Section: s.Slug, Passed: res.Pass, Failed: res.Fail, Completed: sp.Completed, Checks: []jsonCheck{}}
		for _, ch := range res.Checks {
			r.Checks = append(r.Checks, jsonCheck{ch.ID, ch.OK, ch.Text})
		}
		printJSON(r)
	} else if just {
		fmt.Println()
		fmt.Println(sGreen.Render("✔ ") + sBold.Render(s.Num+" "+s.Title+" complete!"))
		if next := a.nextSection(s); next != nil {
			fmt.Println(sMuted.Render("  Next up: ") + sBold.Render(binName+" "+CourseAlias(c)+" start "+next.Slug))
		}
	}
	if res.Fail == 0 && res.Pass > 0 {
		return 0
	}
	return 1
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func (a *cli) nextSection(s *Section) *Section {
	for i, x := range s.Course.Sections {
		if x == s && i+1 < len(s.Course.Sections) {
			return s.Course.Sections[i+1]
		}
	}
	return nil
}

func confirm(question string) bool {
	if !interactive() {
		return false
	}
	fmt.Print(question + " [y/N] ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}

func (a *cli) reset(s *Section) int {
	c := s.Course
	if c.Kind == KindHost {
		return a.runRunner(c, true, nil, "reset", s.Slug)
	}
	if !a.yes && !confirm("Start "+s.Slug+" over? Your sandbox and everything in it is thrown away.") {
		fmt.Println("Nothing changed. (Add -y to skip this question.)")
		return 1
	}
	if err := a.ops.Reset(s); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("%s %s starts over. Open it: %s\n", sGreen.Render("✔"), s.Slug, sBold.Render(binName+" "+CourseAlias(c)+" shell "+s.Slug))
	return 0
}

func (a *cli) stop(s *Section) int {
	c := s.Course
	if c.Kind == KindHost {
		code := a.runRunner(c, true, nil, "stop", s.Slug)
		_ = os.RemoveAll(a.ops.hostSandbox(s))
		return code
	}
	if !a.yes && !confirm("Remove the sandbox for "+s.Slug+"? Your work in it is deleted (your progress is kept).") {
		fmt.Println("Nothing changed. (Add -y to skip this question.)")
		return 1
	}
	if err := a.ops.Stop(s); err != nil {
		return fail("%v", err)
	}
	fmt.Printf("%s removed the sandbox for %s\n", sGreen.Render("✔"), s.Slug)
	return 0
}

// page prints text through less when it is longer than the screen.
func page(text string) {
	if interactive() && runtime.GOOS != "windows" {
		if _, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && strings.Count(text, "\n") > h-2 {
			if less, err := exec.LookPath("less"); err == nil {
				cmd := exec.Command(less, "-R", "-F", "-X")
				cmd.Stdin = strings.NewReader(text)
				cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
				if cmd.Run() == nil {
					return
				}
			}
		}
	}
	fmt.Print(text)
}

// render is the lesson markdown, styled for a terminal or left as plain markdown
// when the output goes to a file or another program.
func render(id, md string) string {
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return md + "\n"
	}
	return RenderMarkdown(id, md, min(termWidth(), 110))
}

func (a *cli) read(s *Section) int {
	head := sBrand.Render(s.Course.Title+" › "+s.Num+" "+s.Title) + "\n"
	foot := sMuted.Render("\n  Start it:  ") + sBold.Render(binName+" "+CourseAlias(s.Course)+" start "+s.Slug) + "\n"
	page(head + render("cli:"+s.Key(), s.Lesson) + foot)
	return 0
}

func (a *cli) solution(s *Section) int {
	if s.Solutions == "" {
		return fail("%s has no written solution", s.Slug)
	}
	if !a.yes && interactive() && !confirm("Peek at the solution? Struggling is where the learning happens - give it one more honest try first.") {
		return 1
	}
	page(render("cli-sol:"+s.Key(), readFile(s.Solutions)))
	return 0
}

// ---- listings --------------------------------------------------------------------

func (a *cli) courseDone(c *Course) (done, total int) {
	for _, s := range c.Sections {
		total++
		if a.prog.Peek(s.Key()).Status() == Done {
			done++
		}
	}
	return
}

func (a *cli) listCourses() {
	aw, tw := 0, 0
	for _, c := range a.courses {
		aw = max(aw, len(CourseAlias(c)))
		tw = max(tw, lipgloss.Width(c.Title))
	}
	for i, c := range a.courses {
		if i == 0 || c.Track != a.courses[i-1].Track {
			fmt.Printf("\n%s\n", sBrand.Render(strings.ToUpper(c.TrackTitle)))
		}
		done, total := a.courseDone(c)
		where := ""
		if c.AWS {
			where = sCyan.Render("  ◆ your AWS account")
		} else if c.Kind == KindHost {
			where = sCyan.Render("  ◆ your Docker")
		}
		fmt.Printf("  %s  %s  %s %s%s\n", sBold.Render(padRight(CourseAlias(c), aw)), padRight(c.Title, tw),
			Bar(done, total, 12), sMuted.Render(fmt.Sprintf("%d/%d", done, total)), where)
	}
	fmt.Println()
	fmt.Println(sMuted.Render("  See a course's sections:  ") + sBold.Render(binName+" <course>") + sMuted.Render("    e.g. ") + sBold.Render(binName+" "+CourseAlias(a.courses[0])))
	fmt.Println()
}

func (a *cli) listSections(c *Course) {
	done, total := a.courseDone(c)
	fmt.Printf("\n%s  %s %s\n", sBrand.Render(c.Title), Bar(done, total, 16), sMuted.Render(fmt.Sprintf("%d/%d done", done, total)))
	if c.Blurb != "" {
		fmt.Println(wrapText(plain(c.Blurb), min(termWidth(), 100)-2))
	}
	fmt.Println()
	for _, s := range c.Sections {
		sp := a.prog.Peek(s.Key())
		score := ""
		if sp.PassCount+sp.FailCount > 0 {
			score = sMuted.Render(fmt.Sprintf("  %d/%d checks", sp.PassCount, sp.PassCount+sp.FailCount))
		}
		if !s.Graded() {
			score = sFaint.Render("  reviewed by a human")
		}
		fmt.Printf("  %s %s  %s%s\n", statusIcon(sp.Status()), sBold.Render(padRight(s.Slug, 30)), padRight(s.Title, 34), score)
	}
	al := CourseAlias(c)
	fmt.Println()
	if c.AWS {
		fmt.Println("  " + sBold.Render(padRight(binName+" aws login", max(28, len(binName+" aws start <section>")+2))) + sMuted.Render("sign the checker in to your AWS account (once per session)"))
	}
	w := max(28, len(binName+" "+al+" start <section>")+2)
	fmt.Println("  " + sBold.Render(padRight(binName+" "+al+" start <section>", w)) + sMuted.Render("<section> is its number, name or part of it: 1, "+c.Sections[0].Slug+", "+slugName(c.Sections[0].Slug)))
	fmt.Println("  " + sBold.Render(padRight(binName+" "+al+" help", w)) + sMuted.Render("every command for this course"))
	fmt.Println()
}

// wrapText wraps plain text at w columns, without padding the lines.
func wrapText(s string, w int) string {
	var lines []string
	for _, l := range strings.Split(lipgloss.NewStyle().Width(w).Render(s), "\n") {
		lines = append(lines, sMuted.Render(strings.TrimRight(l, " ")))
	}
	return strings.Join(lines, "\n")
}

func (a *cli) progress() int {
	type row struct {
		Course string `json:"course"`
		Title  string `json:"title"`
		Done   int    `json:"done"`
		Total  int    `json:"total"`
	}
	var rows []row
	for _, c := range a.courses {
		d, t := a.courseDone(c)
		rows = append(rows, row{CourseAlias(c), c.Title, d, t})
	}
	var next *Section
	m := newModel(a.ops, a.courses, a.prog)
	next = m.continueTarget()
	if a.json {
		out := map[string]any{"courses": rows, "file": a.home.ProgressPath()}
		if next != nil {
			out["next"] = map[string]string{"course": CourseAlias(next.Course), "section": next.Slug}
		}
		printJSON(out)
		return 0
	}
	fmt.Println()
	allDone, allTotal := 0, 0
	for i, r := range rows {
		c := a.courses[i]
		allDone += r.Done
		allTotal += r.Total
		if r.Done == 0 && !a.courseStarted(c) {
			continue
		}
		fmt.Printf("  %s  %s %s\n", padRight(r.Title, 38), Bar(r.Done, r.Total, 16), sMuted.Render(fmt.Sprintf("%d/%d", r.Done, r.Total)))
	}
	if allDone == 0 && next != nil && a.prog.Last == "" {
		fmt.Println(sMuted.Render("  Nothing done yet - every journey starts with section 01."))
	}
	fmt.Printf("\n  %s %s\n", sBold.Render(fmt.Sprintf("%d of %d sections done", allDone, allTotal)), sMuted.Render("across "+fmt.Sprint(len(rows))+" courses"))
	if next != nil {
		fmt.Println(sMuted.Render("  Continue: ") + sBold.Render(binName+" "+CourseAlias(next.Course)+" start "+next.Slug))
	}
	fmt.Println(sFaint.Render("  Saved in " + a.home.ProgressPath()))
	fmt.Println()
	return 0
}

func (a *cli) courseStarted(c *Course) bool {
	for _, s := range c.Sections {
		if a.prog.Peek(s.Key()).Status() != NotStarted {
			return true
		}
	}
	return false
}

// ---- help ------------------------------------------------------------------------

func printHelp(a *cli) {
	b := sBold.Render
	m := sMuted.Render
	fmt.Println()
	fmt.Println(Logo())
	fmt.Println(m("  Hands-on, auto-graded exercises: Linux, Vim, shell, Git, Docker, AWS and SQL."))
	fmt.Println()
	fmt.Println(sBrand.Render("USAGE"))
	fmt.Println("  " + b(padRight(binName, 36)) + m("open the Academy: browse, practise, track progress"))
	fmt.Println("  " + b(padRight(binName+" <course> <command> [section]", 36)) + m("work on a course from the command line"))
	fmt.Println()
	if a != nil {
		fmt.Println(sBrand.Render("COURSES"))
		aw := 0
		for _, c := range a.courses {
			aw = max(aw, len(CourseAlias(c)))
		}
		for _, c := range a.courses {
			fmt.Printf("  %s  %s\n", b(padRight(CourseAlias(c), aw)), m(c.Title))
		}
		fmt.Println()
	}
	fmt.Println(sBrand.Render("COURSE COMMANDS"))
	rows := [][2]string{
		{"start   [section]", "set the section up - sandbox courses open their shell"},
		{"shell   [section]", "open the section's shell again; your work is checked when you leave"},
		{"verify  [section]", "check your work: ✅/❌ for every task (alias: check)"},
		{"read    [section]", "the lesson and its questions"},
		{"solution [section]", "the worked solution - try it yourself first"},
		{"reset   [section]", "start the section over"},
		{"stop    [section]", "clean up everything the section created"},
		{"list", "the course's sections and your progress (also: just " + binName + " <course>)"},
		{"login | whoami | logout", "aws only: sign the checker in to your AWS account"},
	}
	for _, r := range rows {
		fmt.Printf("  %s %s\n", b(padRight(r[0], 24)), m(r[1]))
	}
	fmt.Println(m("  [section] is a number, a name or part of one: 6, 06-vpc, vpc. Left out, it is the folder"))
	fmt.Println(m("  you are in, or the section you last worked on."))
	fmt.Println()
	fmt.Println(sBrand.Render("EVERYTHING ELSE"))
	other := [][2]string{
		{"list", "all courses, with your progress"},
		{"progress", "how far you are, and what to do next"},
		{"doctor", "check Docker, your setup, and whether there is an update"},
		{"update", "get the latest version - new courses and sections included"},
		{"completion <shell>", "tab completion for bash, zsh, fish or powershell"},
		{"version", "the version you have"},
	}
	for _, r := range other {
		fmt.Printf("  %s %s\n", b(padRight(r[0], 24)), m(r[1]))
	}
	fmt.Println(m("  Flags: --json (verify, progress) · -y (no questions) · --no-shell (start without opening a shell)"))
	fmt.Println()
	fmt.Println(sBrand.Render("EXAMPLES"))
	for _, e := range []string{"linux start 1", "linux verify", "aws login", "aws start vpc", "aws verify vpc", "aws stop vpc", "progress"} {
		fmt.Println("  " + b(binName+" "+e))
	}
	fmt.Println()
}

func (a *cli) courseHelp(c *Course) {
	al := CourseAlias(c)
	b := sBold.Render
	m := sMuted.Render
	fmt.Printf("\n%s  %s\n", sBrand.Render(c.Title), m("("+binName+" "+al+")"))
	switch {
	case c.AWS:
		fmt.Println(m("  You build in the AWS console (region us-east-1); the checker reads your account."))
		fmt.Println(m("  Sign in once with ") + b(binName+" aws login") + m(" - the sign-in lasts a few hours."))
	case c.Kind == KindHost:
		fmt.Println(m("  You run docker in your own terminal against your own Docker; verify grades what it finds."))
	case c.PSQL:
		fmt.Println(m("  Every section is a fresh Postgres in its own container; the shell opens in psql."))
	default:
		fmt.Println(m("  Every section is a disposable Ubuntu sandbox - break anything, it can't touch your machine."))
	}
	fmt.Println()
	var rows [][2]string
	if c.AWS {
		rows = append(rows, [2]string{"login", "sign the checker in to your AWS account (browser sign-in)"},
			[2]string{"whoami", "which account and user the checker is signed in as"},
			[2]string{"logout", "forget the sign-in"})
	}
	startHelp := "open the section's sandbox (seeded the first time)"
	if c.Kind == KindHost {
		startHelp = "set up what the section needs"
	}
	rows = append(rows,
		[2]string{"start   [section]", startHelp},
		[2]string{"verify  [section]", "check your work (alias: check) - exit code 0 when all pass"},
		[2]string{"read    [section]", "the lesson"},
		[2]string{"shell   [section]", "open the section's shell; your work is checked when you leave"},
		[2]string{"solution [section]", "the worked solution"},
		[2]string{"reset   [section]", "start over"},
		[2]string{"stop    [section]", "clean up everything the section created"},
		[2]string{"list", "the sections and your progress"})
	for _, r := range rows {
		fmt.Printf("  %s %s\n", b(padRight(binName+" "+al+" "+r[0], 32)), m(r[1]))
	}
	fmt.Println()
	ex := c.Sections[0]
	fmt.Println(m("  [section]: ") + b(strings.TrimLeft(ex.Num, "0")) + m(", ") + b(ex.Slug) + m(" or ") + b(slugName(ex.Slug)) + m(" all mean the same section."))
	fmt.Println()
}

// ---- doctor ----------------------------------------------------------------------

func (a *cli) doctor() int {
	ok := func(label, v string) { fmt.Printf("  %s %s %s\n", sGreen.Render("✔"), padRight(label, 14), v) }
	bad := func(label, v string) { fmt.Printf("  %s %s %s\n", sRed.Render("✘"), padRight(label, 14), v) }
	info := func(label, v string) {
		fmt.Printf("  %s %s %s\n", sMuted.Render("•"), padRight(label, 14), sMuted.Render(v))
	}
	problems := 0
	fmt.Println()
	self, _ := os.Executable()
	ok("amigos", fmt.Sprintf("%s (%s/%s)  %s", version, runtime.GOOS, runtime.GOARCH, sMuted.Render(self)))
	if a.home.Installed {
		ok("courses", a.home.Repo+sMuted.Render("  (from this binary, "+a.home.ContentVersion()+")"))
	} else {
		ok("courses", a.home.Repo+sMuted.Render("  (your clone of the repo)"))
	}
	n := 0
	for _, c := range a.courses {
		n += len(c.Sections)
	}
	info("", fmt.Sprintf("%d courses, %d sections", len(a.courses), n))
	info("progress", a.home.ProgressPath())
	if v, err := a.ops.DockerVersion(); err != nil {
		bad("docker", err.Error()+" - every course needs it: https://docs.docker.com/get-docker/")
		problems++
	} else {
		ok("docker", "running, version "+v)
	}
	if nativeBash() {
		ok("bash", "found (the Docker and AWS course checkers use it)")
	} else if runtime.GOOS == "windows" {
		info("bash", "not needed on Windows - the Docker and AWS checkers run in a small container")
	} else {
		bad("bash", "not found - the Docker and AWS course checkers need it")
		problems++
	}
	switch {
	case runtime.GOOS == "windows":
	case os.Getenv("AMIGOS_SPLIT") == "0":
		info("tmux", "side-by-side questions turned off (AMIGOS_SPLIT=0)")
	default:
		if _, err := exec.LookPath("tmux"); err == nil {
			ok("tmux", fmt.Sprintf("found - sandboxes open with the questions alongside (in terminals %d+ columns wide)", splitMinWidth))
		} else {
			info("tmux", "not found - install it to keep the questions beside your sandbox (brew install tmux / apt install tmux)")
		}
	}
	if _, err := exec.Command("docker", "volume", "inspect", "amigoscode-aws-session").CombinedOutput(); err == nil {
		info("aws", "the checker has signed in before - "+binName+" aws whoami shows if it still is")
	} else {
		info("aws", "not signed in yet (only the AWS course needs it): "+binName+" aws login")
	}
	if tag, err := latestTag(5 * time.Second); err != nil {
		info("update", "could not check for updates ("+err.Error()+")")
	} else if newer(tag, version) {
		fmt.Printf("  %s %s %s\n", sAmber.Render("↑"), padRight("update", 14), "version "+tag+" is out - run: "+sBold.Render(binName+" update"))
	} else {
		ok("update", "you have the latest version")
	}
	switch self, _ := selfPath(); {
	case packageManager(self) != "":
		info("", "updates come from "+packageManager(self))
	case os.Getenv("AMIGOS_AUTO_UPDATE") == "0":
		info("", "automatic updates are off (AMIGOS_AUTO_UPDATE=0)")
	case autoUpdateOn():
		info("", "updates install themselves once a day (turn off: AMIGOS_AUTO_UPDATE=0)")
	default:
		info("", "a local build - it doesn't update itself")
	}
	fmt.Println()
	if problems > 0 {
		return 1
	}
	return 0
}

// ---- completion ------------------------------------------------------------------

// complete prints the candidates for the next word, given the words typed so far
// (the last one may be partial - the shell filters).
func (a *cli) complete(words []string) {
	var out []string
	courseWords := func() []string {
		var w []string
		for _, c := range a.courses {
			w = append(w, CourseAlias(c))
		}
		return w
	}
	sectionWords := func(c *Course) []string {
		var w []string
		for _, s := range c.Sections {
			w = append(w, s.Slug)
		}
		return w
	}
	if len(words) > 0 {
		words = words[:len(words)-1] // drop the word being typed
	}
	switch len(words) {
	case 0:
		out = append(courseWords(), "list", "progress", "doctor", "update", "version", "completion", "help")
		out = append(out, "start", "verify", "shell", "read", "reset", "stop")
	case 1:
		if c, err := a.course(words[0]); err == nil {
			out = []string{"start", "verify", "shell", "read", "solution", "reset", "stop", "list", "help"}
			if c.AWS {
				out = append(out, "login", "whoami", "logout")
			}
		} else if words[0] == "completion" {
			out = []string{"bash", "zsh", "fish", "powershell"}
		} else if isVerb(words[0]) || words[0] == "help" {
			out = courseWords()
		}
	case 2:
		if c, err := a.course(words[0]); err == nil && isVerb(words[1]) {
			out = sectionWords(c)
		} else if c, err := a.course(words[1]); err == nil && isVerb(words[0]) {
			out = sectionWords(c)
		}
	}
	sort.Strings(out)
	fmt.Println(strings.Join(out, "\n"))
}

func cmdCompletion(args []string) int {
	sh := ""
	if len(args) > 0 {
		sh = args[0]
	}
	switch sh {
	case "bash":
		fmt.Print(`# amigos tab completion for bash. Add to ~/.bashrc:
#   source <(amigos completion bash)
_amigos() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  local words=("${COMP_WORDS[@]:1:COMP_CWORD}")
  local candidates
  candidates="$(amigos __complete "${words[@]}" 2>/dev/null)"
  local IFS=$'\n'
  COMPREPLY=( $(compgen -W "$candidates" -- "$cur") )
}
complete -F _amigos amigos
`)
	case "zsh":
		fmt.Print(`#compdef amigos
# amigos tab completion for zsh. Add to ~/.zshrc:
#   source <(amigos completion zsh)
_amigos() {
  local -a opts
  opts=("${(@f)$(amigos __complete "${(@)words[2,CURRENT]}" 2>/dev/null)}")
  compadd -a opts
}
# Works both sourced and as an autoloaded _amigos file in $fpath (Homebrew).
if [ "$funcstack[1]" = "_amigos" ]; then
  _amigos "$@"
else
  (( $+functions[compdef] )) || { autoload -Uz compinit && compinit; }
  compdef _amigos amigos
fi
`)
	case "fish":
		fmt.Print(`# amigos tab completion for fish. Save as ~/.config/fish/completions/amigos.fish:
#   amigos completion fish > ~/.config/fish/completions/amigos.fish
complete -c amigos -f -a '(amigos __complete (commandline -opc)[2..-1] (commandline -ct) 2>/dev/null)'
`)
	case "powershell", "pwsh":
		fmt.Print(`# amigos tab completion for PowerShell. Add to your $PROFILE:
#   amigos completion powershell | Out-String | Invoke-Expression
Register-ArgumentCompleter -Native -CommandName amigos -ScriptBlock {
  param($wordToComplete, $commandAst, $cursorPosition)
  $words = @($commandAst.CommandElements | Select-Object -Skip 1 | ForEach-Object { $_.ToString() })
  if ($wordToComplete -eq '') { $words += '' }
  amigos __complete @words 2>$null | Where-Object { $_ -like "$wordToComplete*" } |
    ForEach-Object { [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_) }
}
`)
	default:
		fmt.Println("Usage: " + binName + " completion <bash|zsh|fish|powershell>")
		fmt.Println()
		fmt.Println("  bash        source <(amigos completion bash)                 # in ~/.bashrc")
		fmt.Println("  zsh         source <(amigos completion zsh)                  # in ~/.zshrc")
		fmt.Println("  fish        amigos completion fish > ~/.config/fish/completions/amigos.fish")
		fmt.Println("  powershell  amigos completion powershell | Out-String | Invoke-Expression   # in $PROFILE")
		if sh != "" {
			return 2
		}
	}
	return 0
}
