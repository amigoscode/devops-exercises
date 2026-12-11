# Amigoscode Academy - Hands-On Exercises

Hands-on, **auto-graded** exercises for Amigoscode courses: Linux, Vim, shell
scripting, Git, Docker, AWS and SQL. Every exercise runs inside a disposable container,
so destructive commands are safe, the environment is identical for everyone, and a
script checks your work with instant ✅ / ❌ feedback. (AWS Essentials is the one
exception: you build in your own AWS account, and the checker reads it.)

The goal: take you from beginner to the practical, day-to-day skills a backend or
**DevOps engineer** relies on.

## ▶ Start here: the Academy

Everything happens in **one terminal app**: browse the courses, read each lesson,
open a real sandbox with one key, and get graded the moment you leave it. Your
progress is tracked for you.

**Install it** - one line, then the `amigos` command works in any terminal:

```bash
# macOS, Linux, WSL
curl -fsSL https://raw.githubusercontent.com/amigoscode/devops-exercises/main/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://raw.githubusercontent.com/amigoscode/devops-exercises/main/install.ps1 | iex
```

```bash
amigos              # open the Academy
amigos doctor       # check that Docker is ready
```

Every course is inside the command, so there is nothing to clone. Besides `amigos`
you need [Docker](https://docs.docker.com/get-docker/), running. New courses,
sections and fixes arrive by themselves: once a day `amigos` quietly installs the
newest version in the background and tells you next time you run it. `amigos update`
gets it right now; `AMIGOS_AUTO_UPDATE=0` turns the automatic updates off.

Working in a fork or a Codespace? `./academy.sh` (Windows: `academy.cmd`) opens the
same Academy straight from your copy of the repo - see [Your own copy](#-your-own-copy-fork-work-sync).

![Browse: courses on the left, sections on the right](academy/docs/home.png)

### How it works

1. **Pick a section** - courses on the left, grouped into DevOps, Git and SQL, and
   their sections on the right. `↑↓` to move, `→` / `enter` to go in, `←` / `esc`
   to go back. `c` jumps straight to where you left off.
2. **Read the questions** - every question of the section is listed at the top. Move
   through them with `↑↓`; the panel underneath shows the selected one in full, with
   its scenario and hints.
3. **Press `enter`** - you drop into a fresh, disposable sandbox with the scenario
   already set up, and **the questions are printed right there**. Forgot one? Type
   `questions`. Want to see how you're doing? Type `check` - it grades your work on
   the spot without leaving. Break anything you like (even `rm -rf`) - it can't touch
   your machine.

   **Side by side:** if [tmux](https://github.com/tmux/tmux/wiki) is installed (the
   installer offers it; or `brew install tmux`, `sudo apt install tmux`) and your
   terminal window is at least 100 columns wide, the sandbox opens on the left with the questions on the right, and
   they stay there while you work. Click a side to type in it, scroll with the mouse
   wheel, and press `c` on the right to tick off what already passes. Turn it off
   with `AMIGOS_SPLIT=0`. Without tmux, or in a narrower window, the questions are
   printed at the top with a tip saying how to get them beside you. On Windows they
   are printed at the top.
4. **Type `exit` when you're done** - your work is checked instantly. Each question
   turns ✔ or ✘, the cursor jumps to the first one still open, and a ✘ tells you
   exactly what is missing.

![An exercise: questions on top, the selected question underneath](academy/docs/section.png)

| Key | Does |
|-----|------|
| `↑` `↓` | move - between courses, sections, or questions |
| `→` / `enter` | go in - and inside an exercise, open your sandbox |
| `←` / `esc` | go back |
| `v` | check your work again (it also runs when you exit the sandbox) |
| `check` | *inside the sandbox:* check your work without leaving |
| `questions` | *inside the sandbox:* print the questions again |
| `space` | tick off a drill you've practised (drills aren't auto-checked) |
| `l` | show the full lesson |
| `s` | show the solution - it asks you to try once more first |
| `n` / `p` | next / previous section |
| `?` | all keys |

Progress is saved to `~/.amigos/my-journey/progress.json` - or, when you run the
Academy from a clone of your fork, to [`my-journey/progress.json`](my-journey/) in it
(see [Your own copy](#-your-own-copy-fork-work-sync) to put it on GitHub).

### From the command line

Everything the Academy does also works as a plain command - handy when you would
rather keep your own terminal, or script it:

```bash
amigos list                  # every course, with your progress
amigos linux                 # one course's sections
amigos linux start 1         # open section 1's sandbox (it is checked when you exit)
amigos linux verify          # check your work - ✅ / ❌ for every task
amigos linux read 2          # the lesson, in the terminal
amigos aws login             # AWS Essentials: sign the checker in to your account
amigos aws verify vpc        # a section by number, name or part of it: 6, 06-vpc, vpc
amigos progress              # how far you are, and what to do next
amigos help                  # every command
```

`amigos completion bash|zsh|fish|powershell` sets up tab completion, and `verify`
exits with 0 only when every check passes (`--json` for machine-readable results).

---

## 🍴 Your own copy: fork, work, sync

Installing `amigos` is all you need to do the exercises. Fork the repo as well if you
want **your own copy on GitHub**: your notes and progress committed next to the
exercises, a public record of your journey, and new content pulled in with one click.

### 1 - Fork it

Open [**github.com/amigoscode/devops-exercises/fork**](https://github.com/amigoscode/devops-exercises/fork)
→ keep the name → **Create fork**. You now have `YOUR-USERNAME/devops-exercises`.

### 2 - Open your fork

**In the browser (nothing to install):** on your fork, **Code → Codespaces → Create
codespace on main**. It provisions Docker and pre-builds the Academy in 1-2 minutes
(see [`.devcontainer`](.devcontainer/devcontainer.json)), then in its terminal:

```bash
./academy.sh
```

**On your machine:** install [Docker](https://docs.docker.com/get-docker/) and
[`amigos`](#-start-here-the-academy), then clone your fork:

```bash
git clone https://github.com/YOUR-USERNAME/devops-exercises.git
cd devops-exercises
amigos              # inside your clone, amigos uses the clone - not its own copy
```

Run from inside the clone, `amigos` reads the courses from it and saves your progress
to `my-journey/progress.json` in it. (No `amigos`?
`./academy.sh` - Windows: `academy.cmd` - opens the same Academy from the clone.)

### 3 - Save your work to your fork

Write your notes in [`my-journey/`](my-journey/) (`progress.md`, or any files you
like), then:

```bash
git add my-journey
git add -f my-journey/progress.json    # optional: your ✔ progress too (git ignores it by default)
git commit -m "Finished Linux 03"
git push
```

### 4 - Get new exercises (sync your fork)

When new courses, sections or fixes are published, bring them into your fork - any of
these three ways:

- **On GitHub (one click):** open your fork → **Sync fork** → **Update branch**. Then,
  in your clone, `git pull`.
- **With the GitHub CLI:**

  ```bash
  gh repo sync YOUR-USERNAME/devops-exercises    # updates your fork on GitHub
  git pull                                       # and your clone
  ```

- **With plain git** (set the original repo up as `upstream` once):

  ```bash
  git remote add upstream https://github.com/amigoscode/devops-exercises.git   # once
  git fetch upstream
  git merge upstream/main
  git push
  ```

New sections show up in the Academy the next time you open it.

**Why syncing never conflicts:** your exercise work lives in the sandboxes
(`~/sandbox` in each container, or the git-ignored `sandbox/` folders), and your notes
and progress live in [`my-journey/`](my-journey/), which upstream never changes. If you
did edit an exercise file yourself and the merge stops on a conflict, keep the
published version: `git checkout --theirs <file> && git add <file> && git commit`.

Not using a fork? Nothing to do - the `amigos` command updates itself once a day,
new courses included (`amigos update` to get it right away).

### 📓 Document your journey

The [`my-journey/`](my-journey/) folder is **yours** - log notes, commands and
takeaways as you go, then commit and push to your fork. Over time it becomes a
public **portfolio of your journey**. It's never touched by upstream syncs,
so it stays conflict-free.

---

## Courses

The courses are grouped into three tracks, each in its own folder.

### [DevOps](devops/)

| # | Course | Status |
|---|--------|--------|
| 01 | [Linux Fundamentals](devops/01-linux-fundamentals/) | ✅ 8 sections, fully tested |
| 02 | [Vim](devops/02-vim/) | ✅ 3 sections, fully tested |
| 03 | [Linux for Professionals](devops/03-linux-for-professionals/) | ✅ 5 sections, fully tested |
| 04 | [Shell Scripting](devops/04-shell-scripting/) | ✅ 5 sections, fully tested |
| 05 | [Docker for Professionals](devops/05-docker/) | ✅ 6 sections + 3 capstones (full-stack, microservices, real-app review), fully tested |
| 06 | [AWS Essentials](devops/06-aws-essentials/) | ✅ 6 sections in your own AWS account (account safety, EC2, IAM, S3, EBS and AMIs, VPC), more coming |

### [Git](git/)

| # | Course | Status |
|---|--------|--------|
| 01 | [Git & GitHub Fundamentals](git/01-git-github-fundamentals/) | ✅ 4 sections, fully tested |

### [SQL](sql/)

| # | Course | Status |
|---|--------|--------|
| 01 | [Up and Running with SQL and Databases](sql/01-up-and-running-with-sql/) | ✅ PostgreSQL, psql, databases and tables |
| 02 | [SQL and Databases Fundamentals](sql/02-sql-fundamentals/) | ✅ queries, filtering, aggregates, joins |
| 03 | [Advanced Databases](sql/03-advanced-databases/) | ✅ 10 sections: indexes, transactions, window functions, triggers, security |
| 04 | [Database Design & Implementation](sql/04-database-design/) | ✅ modelling, normalization, design exercises |

More courses (Git for Professionals, CI/CD) will be added with the same format.

## How the exercises work

- **A disposable sandbox per section** - a fresh Ubuntu container with the scenario
  set up in `~/sandbox`. The **SQL** courses add a real PostgreSQL server and open
  straight in `psql`, connected to the section's database - no Linux needed. Save a
  query with `\w 1.1.sql`, type `:check` to grade it (`:questions` shows the questions
  again), and the grader runs it against an untouched copy of the data. The **Docker** course is the exception: Docker itself is the
  subject, so you run `docker` against your own daemon and the grader inspects the
  real containers, images and volumes you created. **AWS Essentials** goes one step
  further: you build in your own AWS account, in the console, and the checker reads
  the account with the AWS CLI (in Docker) - every section ends with `stop`, which
  deletes what you built so nothing keeps billing.
- **Three tiers per section**: warm-up → core → a real-world challenge.
- **Auto-graded**: each section ships a `verify.sh` that scores your work.
- **Solutions included**: stuck? every section has a `solutions.md` - but try first.

## Without the Academy

Every command in the Academy is also a plain command - see
[From the command line](#from-the-command-line). From a clone, the Docker and AWS
courses also keep their own launchers (`./course.sh` / `course.cmd` in the course
folder).

## Repository layout

```
devops-exercises/
├── install.sh / install.ps1  # ▶ the one-line installers for the amigos command
├── academy.sh / academy.cmd  # the Academy from a clone (built and run in Docker)
├── academy/                  # the Academy / amigos source (Go + Charm)
├── .goreleaser.yaml          # release builds: every course packed into amigos
├── .github/workflows/        # CI on macOS/Linux/Windows, releases on a v* tag
├── .devcontainer/            # Codespaces config (Docker-in-Docker, Academy pre-built)
├── my-journey/               # your notes & progress.json (commit to your fork)
├── devops/                   # a track (one folder per track)
│   ├── 01-linux-fundamentals/  # a course
│   │   ├── Dockerfile          # the shared Ubuntu exercise image
│   │   └── NN-topic/           # each section: README, seed.sh, verify.sh, solutions.md
│   ├── ...
│   ├── 05-docker/              # host-Docker course: runner.sh + course.sh launchers
│   └── 06-aws-essentials/      # your own AWS account: runner.sh + the AWS CLI checker
├── git/
│   └── 01-git-github-fundamentals/
└── sql/                      # Ubuntu + PostgreSQL sandboxes that open in psql
    ├── 01-up-and-running-with-sql/
    └── ...
```

Adding a track, course or section is just adding a folder in this shape - the Academy
discovers it on the next launch.
