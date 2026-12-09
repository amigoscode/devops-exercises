package main

// Self-update from the GitHub releases of amigoscode/devops-exercises. Each release
// carries one archive per OS/architecture (built by GoReleaser) and checksums.txt;
// the archive is only used if its SHA-256 matches.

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
	"path/filepath"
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

const releasesAPI = "https://api.github.com/repos/amigoscode/devops-exercises/releases/latest"

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func latestRelease() (*release, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	api := releasesAPI
	if u := os.Getenv("AMIGOS_RELEASES_API"); u != "" { // for testing against a local server
		api = u
	}
	req, _ := http.NewRequest("GET", api, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "amigos-cli")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("offline?")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("no release published yet")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var r release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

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

func cmdUpdate() int {
	self, err := os.Executable()
	if err != nil {
		return fail("could not find this program on disk: %v", err)
	}
	self, _ = filepath.EvalSymlinks(self)
	low := strings.ToLower(self)
	switch {
	case strings.Contains(low, "/cellar/") || strings.Contains(low, "/homebrew/"):
		fmt.Println("amigos was installed with Homebrew - update it with:  brew upgrade amigos")
		return 0
	case strings.Contains(low, `\scoop\`):
		fmt.Println("amigos was installed with Scoop - update it with:  scoop update amigos")
		return 0
	}

	fmt.Println(sMuted.Render("› Looking for a new version ..."))
	r, err := latestRelease()
	if err != nil {
		return fail("could not check for updates: %v", err)
	}
	if !newer(r.Tag, version) && version != "dev" {
		fmt.Printf("%s You have the latest version (%s).\n", sGreen.Render("✔"), version)
		return 0
	}
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	want := fmt.Sprintf("amigos_%s_%s%s", runtime.GOOS, runtime.GOARCH, ext)
	var archiveURL, sumsURL string
	for _, a := range r.Assets {
		switch a.Name {
		case want:
			archiveURL = a.URL
		case "checksums.txt":
			sumsURL = a.URL
		}
	}
	if archiveURL == "" || sumsURL == "" {
		return fail("release %s has no build for %s/%s", r.Tag, runtime.GOOS, runtime.GOARCH)
	}
	fmt.Println(sMuted.Render("› Downloading " + r.Tag + " ..."))
	archive, err := download(archiveURL)
	if err != nil {
		return fail("%v", err)
	}
	sums, err := download(sumsURL)
	if err != nil {
		return fail("%v", err)
	}
	sum := sha256.Sum256(archive)
	if !strings.Contains(string(sums), hex.EncodeToString(sum[:])+"  "+want) {
		return fail("the download does not match its checksum - not installing it")
	}
	bin, err := extractBinary(archive, ext)
	if err != nil {
		return fail("%v", err)
	}
	if err := replaceSelf(self, bin); err != nil {
		return fail("could not replace %s: %v\n  Install again with the one-line installer instead.", self, err)
	}
	fmt.Printf("%s Updated to %s. New courses and sections are unpacked the next time you run amigos.\n", sGreen.Render("✔"), r.Tag)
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
