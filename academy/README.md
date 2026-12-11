# Amigoscode Academy (TUI + the `amigos` command)

The terminal app students run as **`amigos`** (installed with one line - see the repo
README), or with `./academy.sh` / `academy.cmd` from a clone. Built with Go and
[Charm](https://charm.sh) (Bubble Tea, Lip Gloss, Glamour).

`amigos` with no arguments opens the Academy; with arguments it is a normal command
line (`amigos aws verify vpc`, `amigos progress`, `amigos help`) - see `cli.go`.

## How it fits the repo

The Academy has **no exercise content of its own**. On every launch it reads the repo:

| It reads | To get |
|----------|--------|
| `track/` folders (`devops/`, `git/`, `sql/`) + `README.md` H1 | the groups in the course list and their names |
| `track/NN-course/` folders + `README.md` H1 | the courses in each group and their titles |
| `NN-course/Dockerfile` | marks an Ubuntu-sandbox course (DevOps 01-04, Git); the image every section runs in |
| `NN-course/runner.sh` | marks a host-Docker course (DevOps 05 Docker); start/verify/reset/stop are delegated to it |
| `NN-course/start-postgres.sh` | marks an SQL course (the `sql/` track): the sandbox opens straight in `psql`, connected to the database the section's `seed.sh` exports as `PGDATABASE` in `~/.bashrc`; `:check` and `:questions` work inside psql |
| `NN-section/wake.sh` (optional) | run when a stopped sandbox is started again (Docker or the machine restarted), to bring back background services the seed started |
| `NN-section/README.md` | the lesson, `## Tier N - ...` headings, `**1.2 (graded)**` / `(drill)` tasks |
| `verify.sh` output | `✅ 1.2 ...` / `❌ 1.2 ...` lines, mapped back onto the tasks |
| `solutions.md`, `self-check.sh` | the Solution tab and capstone self-checks |

So **adding a track, course or section is just adding a folder** in the usual shape. Keep task headings
as `**N.N (graded)**` and print the task id at the start of each ✅/❌ line, and the
checklist lights up automatically. `./academy.sh --list` prints what was parsed.

Sandbox courses need no configuration: the image is `amigoscode-academy/<track>-<course>`
(rebuilt automatically when the course Dockerfile changes) and each section gets a
container `academy_<track>-<course>_<section>`. Starting a section runs its `seed.sh` once;
"start over" (`r`) throws the container away and makes a new one, so everything the
student changed is reset. The section folder is copied into the container with
`docker cp` (instead of a bind mount) so it works identically when the Academy itself
runs in a container - including on Windows, where host paths don't line up.

Progress is written to `my-journey/progress.json` in the student's fork, keyed by
`track/course/section`. Progress saved before the courses moved into tracks is carried
over automatically (`movedCourses` in `progress.go`).

## Develop

```bash
cd academy
go run .            # runs natively against the repo (needs Go 1.23+ and Docker)
go run . --list     # print the parsed catalog
go vet ./...
```

`../academy.sh` fingerprints `go.mod go.sum Dockerfile *.go` and rebuilds the
`amigoscode/academy:local` image only when they change.

| File | What's in it |
|------|--------------|
| `catalog.go` | discovers courses/sections, parses READMEs into tiers and questions |
| `ops.go` | Docker operations: prepare, shell, verify, reset, stop |
| `progress.go` | progress file + grader-output parsing |
| `model.go` | Bubble Tea state and key handling |
| `view.go` | rendering: dashboard, course, section workspace, modals |
| `theme.go`, `markdown.go` | Amigoscode dark palette, wordmark, Glamour style |
| `cli.go` | the command line: course aliases, subcommands, help, `doctor`, completion |
| `home.go`, `content_*.go` | where courses come from: the repo, or unpacked from the binary into `~/.amigos` |
| `split.go` | side-by-side shell: sandbox left, questions right, in tmux (`amigos __pane` is the right pane) |
| `update.go` | `amigos update`: download, checksum, replace itself |
| `build.sh` | local release build with every course packed in (`dist/amigos`) |

## Where the courses come from

- **Inside a clone** (or with `ACADEMY_REPO` set) the courses are read straight from
  the repo and progress goes to `my-journey/progress.json`, as before.
- **Installed `amigos`** carries every course inside the binary (`-tags embedcontent`;
  `build.sh` copies the *git-tracked* course files into `academy/content/` first, so
  untracked drafts never ship). On first run, and after every update, it unpacks them
  into `~/.amigos` (`AMIGOS_HOME` to move it). Students' own files there - `sandbox/`
  folders, `my-journey/progress.json` - are never touched; files an older version
  unpacked and the new one dropped are removed (tracked in `~/.amigos/.amigos-manifest`).

A plain `go run .` / `go build` has no courses inside it and needs the repo.

## Course names on the command line

Each course gets a short alias (`courseAliases` in `cli.go`: `linux`, `aws`,
`docker`, `sql`, ...). A course without an entry gets its folder name minus the
number, so adding a course still needs no code change. Sections resolve like the
course runners do: `6`, `06-vpc` or `vpc`.

Host courses (Docker, AWS) still go through their own `runner.sh`; `amigos` sets
`COURSE_LAUNCHER="amigos aws"`, so every hint a runner or `verify.sh` prints
(`$LAUNCHER login`, `$LAUNCHER stop 06-vpc`) names the right command. On Windows, which
has no bash, the runner runs in the course's own small runner image, as `course.cmd` does.

## Releasing

**Every push to `main` that changes a course or the CLI is released** (`academy/`,
`devops/`, `git/`, `sql/`, `.goreleaser.yaml`, the workflow). The release workflow
tags the next patch version itself (v1.0.4 -> v1.0.5) and publishes it, and
installed copies pick it up within a day. Pushes that only touch other files
(the root README, CI) don't release.

```bash
git commit -m "Fix typo [skip release]"     # push without releasing
git tag v1.1.0 && git push origin v1.1.0    # a bigger version number: tag it yourself
academy/build.sh                            # try a release build locally -> dist/amigos
```

**Automatic updates.** Once a day (the first run after 24 hours) `amigos` starts
`amigos __autoupdate` in the background: it reads which release is newest from the
redirect of `/releases/latest` (not the API, so no hourly limit for a classroom
behind one address), downloads this machine's archive, checks it against
`checksums.txt` and swaps the binary. The next run prints one line saying it
updated (the Academy shows it in its status line), and the new courses unpack then.
If the binary's folder isn't writable, it says a new version is out and to run
`amigos update`. State is kept in `~/.amigos/update.json`. Never for local builds
(any version that isn't plain `x.y.z`), when `CI` is set, for Homebrew/Scoop installs,
or with `AMIGOS_AUTO_UPDATE=0`. `AMIGOS_RELEASES_URL` points it at a test server
(it must serve `/latest` as a redirect to `.../tag/<tag>`, and
`/download/<tag>/<file>`).

`.github/workflows/release.yml` builds macOS, Linux and Windows (amd64 + arm64) from
`.goreleaser.yaml` and attaches `amigos_<os>_<arch>.tar.gz` / `.zip` and
`checksums.txt` to a GitHub release. `install.sh`, `install.ps1` and `amigos update`
download from the latest release and refuse anything that doesn't match its checksum.
The workflow's actions are pinned to commit SHAs (tag in a comment); bump them
deliberately. Dry run without publishing:

```bash
docker run --rm -v "$PWD:/src" -w /src goreleaser/goreleaser release --snapshot --clean
```

**Homebrew and Scoop (optional).** To also publish `brew install amigoscode/tap/amigos`
and `scoop install amigos`, create the public repos `amigoscode/homebrew-tap` and
`amigoscode/scoop-bucket`, and add a token that can push to them as the repository
secrets `HOMEBREW_TAP_TOKEN` / `SCOOP_BUCKET_TOKEN` (fine-grained tokens with write
access to only that one repo). Without them those two steps are
skipped and the release still goes out.
