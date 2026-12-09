# Docker for Professionals - Hands-On Exercises

Hands-on, auto-graded Docker exercises for the Amigoscode **Docker for Professionals**
course. You will run real containers, build real images, wire up volumes and
networks, and stand up a multi-service app with Docker Compose - then a script
checks your work with instant ✅ / ❌ feedback.

By the end you will do what a DevOps engineer does every day: package an app into an
image, run it reproducibly anywhere, debug it when it misbehaves, and ship a stack
of services that talk to each other.

> **Easiest way in:** run `./academy.sh` (Windows: `academy.cmd`) from the repo root.
> It opens this course in a terminal app - lessons, one-key sandboxes, instant
> grading and progress tracking. The commands below still work if you prefer them.

## How this course is different

In every other course you drop *into* a throwaway container and work there. Here
**Docker itself is the subject**, so there is nothing to drop into - you run
`docker ...` commands directly in your terminal, exactly like Nelson does in the
lessons. The grader then inspects the **real Docker state** your commands produced
(which containers are running, which images and volumes exist, and so on).

**Docker is the only thing you need to install.** No `make`, no Python, no
build tools - if `docker` works in your terminal, you are ready.

- **GitHub Codespaces** (recommended): Docker is already installed and running -
  nothing to set up. Just open the Codespace and go.
- **Your own machine**: install [Docker Desktop](https://docs.docker.com/get-docker/)
  (Mac/Windows) or Docker Engine (Linux) and make sure it is running.

## How to use this set

You need the **`amigos`** command ([install it](../../README.md#-start-here-the-academy) -
one line) and Docker running. Then, from any folder:

```bash
amigos docker shell  01-containers   # set the section up and open a terminal in the course
                                     # folder - the lesson's paths start there; `check` grades,
                                     # and your work is checked again when you `exit`
amigos docker start  01-containers   # or: only seed the scenario and print what to do
amigos docker verify 01-containers   # grade your work (from any terminal)
amigos docker reset  01-containers   # remove this section's artifacts and start fresh
amigos docker stop   01-containers   # clean everything this section created
amigos docker read   01-containers   # the lesson, in the terminal
amigos docker                        # every section, with your progress
```

You do not have to type the full section name: `01-containers`, `containers` and `1`
are the same section. Inside a section's sandbox folder you can leave it out -
`amigos docker verify` knows you mean the folder you are standing in.

On Windows `amigos` runs the course scripts inside a tiny throwaway container wired to
*your* Docker daemon, so everything it seeds and grades is the real Docker state on
your machine - identical to what Mac and Linux students see.

**Working from a clone of this repo?** `./course.sh` (Windows: `course.cmd`) in this
folder takes the same commands - `./course.sh verify 01-containers` - and
`./course.sh setup` pre-pulls every image the course uses.

`reset` and `stop` only ever touch the containers, images, volumes and
networks **these exercises created** (they have specific names, listed in each
section). Your own Docker stuff is never touched.

Some sections give you starter files (an app to containerize, a compose file to
finish). Those appear under `devops/05-docker/sandbox/<section>/`, which is git-ignored, so
your edits never collide when you sync new exercises.

## The three tiers

Every section has the same shape:

1. **Tier 1 - warm-up**: the goal plus the command you need.
2. **Tier 2 - core**: the goal with a lighter hint - you pick the flags.
3. **Tier 3 - challenge**: a real scenario, goal only. You work out the how.

Tasks are marked **(graded)** - checked by `verify.sh` - or **(drill)** - worth
doing but not auto-checked (usually because it needs a login or the internet).

## Sections

| # | Section | You will practise |
|---|---------|-------------------|
| 01 | [Containers](01-containers/) | `run`, `ps`, `-p`, `--name`, `-d`, `stop`/`start`/`rm` |
| 02 | [Images](02-images/) | `image ls`, `pull`, `inspect`, `tag`, versioning |
| 03 | [Volumes](03-volumes/) | bind mounts, named volumes, persisting data |
| 04 | [Building Images](04-building-images/) | `Dockerfile`, `build`, custom images, `.dockerignore` |
| 05 | [Debugging](05-debugging/) | `logs`, `exec`, `inspect` |
| 06 | [Networking & Compose](06-networking-and-compose/) | `network`, service-to-service, `docker compose` |
| 07 | [Capstone: Full-Stack App](07-capstone/) | build a backend image + compose a UI + API + Postgres stack |
| 08 | [Capstone: Microservices](08-capstone-microservices/) | 2 services + 2 databases + 1 UI, with service-to-service calls |
| 09 | [Capstone: Ship a Real App](09-capstone-smart-lead/) | open-ended - containerize a real Spring Boot + Postgres + SQS app, reviewed in the Academy |

Stuck on any task? Each section has a `solutions.md` - but try first.

## A note on `docker rm -f` and `docker compose down`

These commands remove containers without asking. That is fine here: everything you
create is disposable and named for the exercise. In production you would be more
careful - but this is exactly the sandbox to build the muscle memory safely.
