// Amigoscode Academy - a terminal UI and command line for the devops-exercises repo.
//
// Installed, it is the `amigos` command (a release build carries every course inside
// it): `amigos` opens the Academy, `amigos aws verify vpc` and friends work from the
// command line (cli.go). From a clone, ./academy.sh (or academy.cmd on Windows) builds
// and runs it in a small container, so Docker stays the only thing to install.
// Maintainers can also run it natively:  cd academy && go run .
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

var program *tea.Program

func main() {
	args := os.Args[1:]
	// No "What's next: try Docker Debug" adverts after every docker exec.
	_ = os.Setenv("DOCKER_CLI_HINTS", "false")
	if len(args) > 0 && args[0] == "--list" {
		h, err := findHome()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		courses, _ := LoadCatalog(h.Repo)
		printCatalog(courses)
		return
	}
	os.Exit(runCLI(args))
}

// runTUI opens the Academy: the full-screen app (amigos with no arguments).
// startupNotice is shown in the Academy's status line when it opens (an automatic update).
var startupNotice string

func runTUI() int {
	h, err := findHome()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	courses, err := LoadCatalog(h.Repo)
	if err != nil || len(courses) == 0 {
		fmt.Fprintln(os.Stderr, "No courses found in", h.Repo)
		return 1
	}

	ops := &Ops{Repo: h.Repo, InDocker: os.Getenv("ACADEMY_IN_DOCKER") == "1"}
	ops.Status = func(s string) {
		if program != nil {
			program.Send(statusMsg(s))
		}
	}
	defer ops.Cleanup()
	m := newModel(ops, courses, LoadProgress(h.Repo))
	m.startFlash = startupNotice

	// Paint the whole terminal in the Amigoscode navy (OSC 11) and restore it on exit
	// (OSC 111). Terminals that don't support it simply keep their own dark/light bg.
	fmt.Print("\x1b]11;" + bgHex + "\x07")
	defer fmt.Print("\x1b]111\x07")

	program = tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := program.Run(); err != nil {
		fmt.Print("\x1b]111\x07")
		fmt.Fprintln(os.Stderr, "academy:", err)
		return 1
	}
	where := "my-journey/progress.json"
	if h.Installed {
		where = h.ProgressPath()
	}
	fmt.Println("See you next session. Progress saved to " + where)
	return 0
}

// findRepo: $ACADEMY_REPO, else walk up from the working directory.
func findRepo() (string, error) {
	if r := os.Getenv("ACADEMY_REPO"); r != "" {
		return r, nil
	}
	dir, _ := os.Getwd()
	for {
		if exists(filepath.Join(dir, "academy", "go.mod")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("run this from inside the devops-exercises repo (or set ACADEMY_REPO)")
		}
		dir = parent
	}
}

func printCatalog(courses []*Course) {
	for i, c := range courses {
		if i == 0 || c.Track != courses[i-1].Track {
			fmt.Printf("\n%s\n", strings.ToUpper(c.TrackTitle))
		}
		kind := "sandbox image=" + c.Image()
		if c.Kind == KindHost {
			kind = "host"
		}
		fmt.Printf("%s  %s  [%s]\n", c.Num, c.Title, kind)
		for _, s := range c.Sections {
			graded, drills := 0, 0
			for _, t := range s.Tasks {
				if t.Kind == "drill" {
					drills++
				} else {
					graded++
				}
			}
			fmt.Printf("    %s %-34s tiers=%d tasks=%d drills=%d verify=%v\n", s.Num, s.Title, len(s.Tiers), graded, drills, s.Verify != "")
		}
	}
}
