package main

// Updates from the GitHub releases of amigoscode/devops-exercises: `amigos update`, and
// the automatic daily one. Each release carries one archive per OS/architecture (built
// by GoReleaser) and checksums.txt; an archive is only used if its SHA-256 matches.

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Set at build time: -ldflags "-X main.version=1.2.0 -X main.commit=abc123"
var (
	version = "dev"
	commit  = "none"
)

// releasesURL is the project's releases page. AMIGOS_RELEASES_URL points it at a
// local server for testing; it must serve /latest and /download/<tag>/<file>.
const releasesURL = "https://github.com/amigoscode/devops-exercises/releases"

func releasesBase() string {
	if u := os.Getenv("AMIGOS_RELEASES_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return releasesURL
}

// latestTag asks which release is the newest. GitHub answers /releases/latest with a
// redirect to /releases/tag/<tag>; reading that redirect (rather than calling the
// API) has no hourly limit per address, so a whole classroom behind one router can
// check at once.
func latestTag(timeout time.Duration) (string, error) {
	client := &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, _ := http.NewRequest("GET", releasesBase()+"/latest", nil)
	req.Header.Set("User-Agent", "amigos-cli")
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("offline?")
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if i := strings.LastIndex(loc, "/tag/"); i >= 0 && resp.StatusCode/100 == 3 {
		return loc[i+len("/tag/"):], nil
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode/100 == 3 {
		return "", errors.New("no release published yet")
	}
	return "", fmt.Errorf("GitHub answered %s", resp.Status)
}

var semverRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// newer reports whether tag (v1.4.0) is a later version than have (1.3.2 or "dev").
func newer(tag, have string) bool {
	if have == "dev" {
		return false
	}
	p := func(v string) []int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		v, _, _ = strings.Cut(v, "-")
		var out []int
		for _, x := range strings.Split(v, ".") {
			n, _ := strconv.Atoi(x)
			out = append(out, n)
		}
		for len(out) < 3 {
			out = append(out, 0)
		}
		return out
	}
	a, b := p(tag), p(have)
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func download(url string) ([]byte, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "amigos-cli")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed: %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func archiveExt() string {
	if runtime.GOOS == "windows" {
		return ".zip"
	}
	return ".tar.gz"
}

// fetchRelease downloads this machine's build of tag, checks it against the
// release's checksums.txt and returns the amigos binary inside.
func fetchRelease(tag string) ([]byte, error) {
	asset := fmt.Sprintf("amigos_%s_%s%s", runtime.GOOS, runtime.GOARCH, archiveExt())
	base := releasesBase() + "/download/" + tag + "/"
	archive, err := download(base + asset)
	if err != nil {
		return nil, fmt.Errorf("release %s has no build for %s/%s (%v)", tag, runtime.GOOS, runtime.GOARCH, err)
	}
	sums, err := download(base + "checksums.txt")
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(archive)
	if !strings.Contains(string(sums), hex.EncodeToString(sum[:])+"  "+asset) {
		return nil, errors.New("the download does not match its checksum - not installing it")
	}
	return extractBinary(archive, archiveExt())
}

func selfPath() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(self)
}

// packageManager names the package manager that installed self, if any: those
// copies are updated with brew / scoop, never replaced underneath them.
func packageManager(self string) string {
	low := strings.ToLower(self)
	switch {
	case strings.Contains(low, "/cellar/") || strings.Contains(low, "/homebrew/") || strings.Contains(low, "/caskroom/"):
		return "brew"
	case strings.Contains(low, `\scoop\`):
		return "scoop"
	}
	return ""
}

func cmdUpdate() int {
	self, err := selfPath()
	if err != nil {
		return fail("could not find this program on disk: %v", err)
	}
	switch packageManager(self) {
	case "brew":
		fmt.Println("amigos was installed with Homebrew - update it with:  brew upgrade amigos")
		return 0
	case "scoop":
		fmt.Println("amigos was installed with Scoop - update it with:  scoop update amigos")
		return 0
	}

	fmt.Println(sMuted.Render("› Looking for a new version ..."))
	tag, err := latestTag(10 * time.Second)
	if err != nil {
		return fail("could not check for updates: %v", err)
	}
	if !newer(tag, version) && version != "dev" {
		fmt.Printf("%s You have the latest version (%s).\n", sGreen.Render("✔"), version)
		return 0
	}
	fmt.Println(sMuted.Render("› Downloading " + tag + " ..."))
	bin, err := fetchRelease(tag)
	if err != nil {
		return fail("%v", err)
	}
	if err := replaceSelf(self, bin); err != nil {
		return fail("could not replace %s: %v\n  Install again with the one-line installer instead.", self, err)
	}
	st := loadUpdateState()
	st.Available, st.UpdatedTo, st.From = "", "", ""
	st.save()
	fmt.Printf("%s Updated to %s. New courses and sections are unpacked the next time you run amigos.\n", sGreen.Render("✔"), tag)
	return 0
}

// ---- automatic updates -----------------------------------------------------------
//
// Once a day amigos starts a copy of itself in the background (`amigos __autoupdate`)
// that installs the newest release, so the next run is already up to date and the
// command the student typed is never slowed down. The next run says what happened,
// once. Off with AMIGOS_AUTO_UPDATE=0; never for local builds, CI, or copies a
// package manager owns.

const autoUpdateEvery = 24 * time.Hour

type updateState struct {
	Checked   time.Time `json:"checked"`
	UpdatedTo string    `json:"updated_to,omitempty"` // installed in the background, not announced yet
	From      string    `json:"from,omitempty"`
	Available string    `json:"available,omitempty"` // newer, but this copy could not be replaced
}

func updateStatePath() string {
	h, err := amigosHome()
	if err != nil {
		return ""
	}
	return filepath.Join(h, "update.json")
}

func loadUpdateState() *updateState {
	st := &updateState{}
	if p := updateStatePath(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, st)
		}
	}
	return st
}

func (st *updateState) save() {
	p := updateStatePath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	b, _ := json.MarshalIndent(st, "", "  ")
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, p)
	}
}

func autoUpdateOn() bool {
	if os.Getenv("AMIGOS_AUTO_UPDATE") == "0" || os.Getenv("CI") != "" || !semverRe.MatchString(version) {
		return false
	}
	self, err := selfPath()
	return err == nil && packageManager(self) == ""
}

// autoUpdate returns a line to show the student (an update that happened in the
// background, or one that needs them), and starts today's check if it is due.
func autoUpdate() string {
	if !autoUpdateOn() {
		return ""
	}
	st := loadUpdateState()
	notice := ""
	switch {
	case st.UpdatedTo != "" && strings.TrimPrefix(st.UpdatedTo, "v") == version:
		notice = fmt.Sprintf("%s amigos updated itself to %s (from %s) - new sections and fixes are in.",
			sGreen.Render("✔"), st.UpdatedTo, st.From)
		st.UpdatedTo, st.From = "", ""
		st.save()
	case st.Available != "" && newer(st.Available, version):
		notice = fmt.Sprintf("%s amigos %s is out, but this copy can't update itself - run: %s",
			sAmber.Render("↑"), st.Available, sBold.Render(binName+" update"))
		st.Available = "" // said once; tomorrow's check finds it again if still needed
		st.save()
	}
	if time.Since(st.Checked) >= autoUpdateEvery {
		st.Checked = time.Now()
		st.save()
		if self, err := selfPath(); err == nil {
			cmd := exec.Command(self, "__autoupdate")
			detach(cmd)
			if cmd.Start() == nil {
				_ = cmd.Process.Release()
			}
		}
	}
	return notice
}

// cmdAutoUpdate is the background half: quietly install the newest release.
func cmdAutoUpdate() int {
	tag, err := latestTag(20 * time.Second)
	if err != nil || !newer(tag, version) {
		return 0
	}
	bin, err := fetchRelease(tag)
	if err != nil {
		return 0
	}
	self, err := selfPath()
	if err != nil {
		return 0
	}
	st := loadUpdateState()
	if err := replaceSelf(self, bin); err != nil {
		st.Available = tag
	} else {
		st.UpdatedTo, st.From, st.Available = tag, "v"+version, ""
	}
	st.save()
	return 0
}

func extractBinary(archive []byte, ext string) ([]byte, error) {
	name := "amigos"
	if runtime.GOOS == "windows" {
		name = "amigos.exe"
	}
	if ext == ".zip" {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) == name {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(rc)
			}
		}
		return nil, errors.New("the archive has no " + name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, errors.New("the archive has no " + name)
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(h.Name) == name && h.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
}

// replaceSelf swaps the running binary for bin. The new file is written next to the
// old one and renamed over it; Windows can't overwrite a running .exe but can rename
// it, so there the old one is moved aside first.
func replaceSelf(self string, bin []byte) error {
	tmp := self + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		old := self + ".old"
		_ = os.Remove(old)
		if err := os.Rename(self, old); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, self); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
