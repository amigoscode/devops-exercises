package main

// Where the courses come from.
//
//   - Inside a clone of the repo (or with ACADEMY_REPO set) the courses are read
//     straight from it, and progress goes to my-journey/progress.json in that clone,
//     as it always has. This is how ./academy.sh and course developers run it.
//   - Anywhere else, an installed amigos binary unpacks the courses it carries into
//     ~/.amigos (or $AMIGOS_HOME) and works there. Progress is ~/.amigos/my-journey.
//
// Unpacking happens only when the binary's courses differ from what is on disk. Files
// a student made (sandbox/ folders, progress) are never touched; files that an older
// version unpacked and this one no longer has are removed.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const manifestName = ".amigos-manifest"

type Home struct {
	Repo      string // where the courses are read from
	Installed bool   // unpacked from the binary (not a repo clone)
}

func (h Home) ProgressPath() string { return filepath.Join(h.Repo, "my-journey", "progress.json") }

func findHome() (Home, error) {
	if r := os.Getenv("ACADEMY_REPO"); r != "" {
		return Home{Repo: r}, nil
	}
	content, ok := embeddedContent()
	if r, err := findRepo(); err == nil && (!ok || trustedClone(r)) {
		return Home{Repo: r}, nil
	}
	if !ok {
		return Home{}, errors.New("no courses found: run this from inside the devops-exercises repo, or install a release build of amigos")
	}
	dir, err := amigosHome()
	if err != nil {
		return Home{}, err
	}
	if err := unpack(content, dir); err != nil {
		return Home{}, errors.New("could not unpack the courses into " + dir + ": " + err.Error())
	}
	return Home{Repo: dir, Installed: true}, nil
}

// trustedClone: an installed amigos runs the scripts of whatever repo it finds above the
// current folder, so it only switches to one that is really a clone of this repo (or a
// fork of it): a .git folder whose origin is a devops-exercises repository. Anything
// else - say, a downloaded project that happens to contain academy/go.mod - is ignored
// and the courses built into the binary are used. ACADEMY_REPO still forces a folder.
func trustedClone(dir string) bool {
	cfg := readFile(filepath.Join(dir, ".git", "config"))
	inOrigin := false
	for _, line := range strings.Split(cfg, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inOrigin = line == `[remote "origin"]`
			continue
		}
		if !inOrigin {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == "url" {
			v = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(v), "/"), ".git")
			return strings.HasSuffix(v, "/devops-exercises") || strings.HasSuffix(v, ":devops-exercises")
		}
	}
	return false
}

func amigosHome() (string, error) {
	if h := os.Getenv("AMIGOS_HOME"); h != "" {
		return filepath.Abs(h)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".amigos"), nil
}

// contentHash fingerprints every file the binary carries (names and bytes).
func contentHash(content fs.FS) (string, []string, error) {
	var files []string
	err := fs.WalkDir(content, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && path.Base(p) != ".keep" {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		b, err := fs.ReadFile(content, f)
		if err != nil {
			return "", nil, err
		}
		io.WriteString(h, f+"\x00")
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16], files, nil
}

func unpack(content fs.FS, dir string) error {
	hash, files, err := contentHash(content)
	if err != nil {
		return err
	}
	manifest := filepath.Join(dir, manifestName)
	old := readFile(manifest)
	if strings.HasPrefix(old, hash+"\n") {
		return nil // already unpacked
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, f := range files {
		keep[f] = true
		dst := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		b, err := fs.ReadFile(content, f)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if strings.HasSuffix(f, ".sh") {
			mode = 0o755
		}
		// Write next to the target, then rename: a half-written script never runs.
		tmp := dst + ".amigos-new"
		if err := os.WriteFile(tmp, b, mode); err != nil {
			return err
		}
		if err := os.Chmod(tmp, mode); err != nil {
			return err
		}
		if err := os.Rename(tmp, dst); err != nil {
			return err
		}
	}
	// Remove what the previous version unpacked and this one dropped - never anything
	// a student made (it is not in any manifest).
	for i, f := range strings.Split(old, "\n") {
		if i == 0 || f == "" || keep[f] || strings.Contains(f, "..") {
			continue
		}
		_ = os.Remove(filepath.Join(dir, filepath.FromSlash(f)))
	}
	return os.WriteFile(manifest, []byte(hash+"\n"+strings.Join(files, "\n")+"\n"), 0o644)
}

// ContentVersion is the fingerprint of the unpacked courses ("" in a repo clone).
func (h Home) ContentVersion() string {
	if !h.Installed {
		return ""
	}
	v, _, _ := strings.Cut(readFile(filepath.Join(h.Repo, manifestName)), "\n")
	return v
}
