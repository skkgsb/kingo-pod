# kingo-pod 2.0 (in the making)

kingo-pod 2.0: one program in Go that brings a coding agent, and a course,
onto a student's laptop. It lives in
[skkgsb/kingo-pod](https://github.com/skkgsb/kingo-pod). kingo 1.x lives in
[frankhuettner/kingo-pod](https://github.com/frankhuettner/kingo-pod), where
this history begins: 2.0 was built there, on the branch `feature/kingo-2.0`,
until 8 Dec 2026.

**Students:** the guide for you is [docs/STUDENT-GUIDE.md](docs/STUDENT-GUIDE.md),
and [docs/STUDENT-QUICKSTART.md](docs/STUDENT-QUICKSTART.md) has the steps
to your first session on one page.

**Teachers:** the guide for you is [docs/TEACHER-GUIDE.md](docs/TEACHER-GUIDE.md),
and [docs/TEACHER-QUICKSTART.md](docs/TEACHER-QUICKSTART.md) has the steps
to your first course on one page.

**What kingo-pod puts on a laptop:** [docs/IMAGES-GUIDE.md](docs/IMAGES-GUIDE.md)
names every image of the apps, who makes it, what is in it in which
version, and how to check it.

**One document search for a team:**
[docs/TEAM-SEARCH-GUIDE.md](docs/TEAM-SEARCH-GUIDE.md) says how a computer that
is always on searches folders for other people.

The design is decided in the instructor's notes ("Kingo 2.0 — Skizze").
The build goes step by step:

1. decide (done)
2. a project without a course (done): installer, shortcuts `kpc`/`kpo`,
   Claude Code and OpenCode in the nono sandbox, keys, `kp projects`,
   `kp status`, `kp doctor`, `kp update`, right-click on the Mac
3. a course without apps (done): `kp course new`, `preview`, `build`,
   the signed course package, `kp install`, new versions at `kpc`
4. a course with apps (done): n8n, Langflow and PostgreSQL in Podman,
   backups, `kp undo`, Pack into one file, the course's commands
5. **releases** (now): pre-releases only for those who test them, Podman
   under Ubuntu (WSL), courses at any address (no list of courses)

## Install

Paste this line into a terminal (on Windows: in Ubuntu, WSL):

```sh
curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
```

On Windows, Ubuntu 24.04 comes first, once, as
[the student guide](docs/STUDENT-GUIDE.md#on-windows-ubuntu-once) says.
Then open Ubuntu and paste the line above there. For a course with apps,
kingo-pod asks to install Podman in Ubuntu (sudo apt-get), as it does the
packages Chrome needs; Ubuntu 24.04 has Podman 4.9.3, which kingo-pod needs.
On a Mac, Podman comes once from its installer at podman.io, with the
admin password; kingo-pod makes and starts its machine itself.

`install.sh` puts kingo-pod into `~/.local/bin`, checks it against the SHA-256
it names, and starts `kp setup`. No admin password, and nothing outside
your home folder. curl marks no download for Gatekeeper, and Go signs the
Mac program itself, so macOS shows no warning.

`kp setup` asks about the laptop only:

- on a Mac, the right-click entries for a folder in the Finder, under
  Quick Actions, one for each shortcut, all ticked at first: "kingo-pod:
  Claude Code" (`kpc`), "kingo-pod: OpenCode" (`kpo`), "kingo-pod:
  Codex" (`kpx`) and "kingo-pod: pi" (`kpp`). Each starts its agent the
  way it started last time in the folder's project. An entry of kp
  2.0.0-rc.25 and before (`kpcy`, `kpcyl`, ticked at first then) becomes
  its agent's entry.
- Tab completion, the commits around each session, the sandbox's list
  after a session

Then it gets nono, Claude Code and OpenCode (Codex comes with the first `kpx`, pi with the first `kpp`), and Chrome without a window,
Node.js and playwright-core for look and clickthrough (about 180 MB; under
Linux it asks to install the libraries and fonts Chrome needs, with sudo
apt-get), and writes
its lines into the file a new terminal reads (`~/.zshrc`; for bash
`~/.bashrc`, on a Mac `~/.bash_profile`): `~/.local/bin` on the PATH, the
shortcuts (`kpc`, `kpo`, `kpx`, `kpp`), and Tab completion. It keeps a copy of
the file first, changes nothing outside its two marked lines, and asks
before it takes a name that means something in your terminal already.
Last, it makes the playground, `~/projects/kp-playground`: a project of the
student's own, for anything (see [Projects](#projects)).
`kp setup` asks it all again later.

The line sets up the laptop and the playground. A course comes after it,
in a new terminal, with the line the teacher gives: `kp install <address>`;
without a course, `kpc` opens the playground. Before the yes,
kingo-pod shows where the course comes from, its teacher's key, its apps
and what they take on the disk, the keys it needs and its commands. A
teacher finds both lines in the page that `kp course new` puts in
the course folder, `HOW-TEACHERS-PUBLISH-THIS-COURSE.html` (see "Your
course on GitHub").

`kp uninstall` removes kingo-pod, its lines, its right-click entries and
the agents it got, and stops the courses' apps. Your projects always stay;
your keys and kingo-pod's data go only after a yes (`--keys-and-data`), and
the apps' data (workflows, flows, the course's database) only when you
type the course's name, also when `kp projects` removes a course with
its project. Without a terminal it stays, in Podman's volumes
`kingo-pod-<course>-…`.

## Your course on GitHub

A teacher can keep the course package at any https address: on a website,
or on GitHub. There is no list of courses; each course goes by its
address. How to build and publish it, keep the signing key and lock the
course with a password is in the guide for teachers,
[docs/TEACHER-GUIDE.md](docs/TEACHER-GUIDE.md):
[Build and publish](docs/TEACHER-GUIDE.md#build-and-publish),
[A new version](docs/TEACHER-GUIDE.md#a-new-version),
[Your signing key](docs/TEACHER-GUIDE.md#your-signing-key) and
[A password for the course](docs/TEACHER-GUIDE.md#a-password-for-the-course).

## look and clickthrough

In a session, the agent sees and tries the pages it writes:
`look page.html` makes pictures of the whole page in `look/` (`--width
600` for a phone, `--pdf` as it prints), and `clickthrough script.cjs`
runs a Node.js script with playwright-core that fills in a form or presses
a button. Both run inside the sandbox, and no page reaches a service on
this laptop over http or a WebSocket; `clickthrough --dev <port>` opens the
student's dev server (`KINGO_DEV_PORT`, 5173). Each project's
`ai-briefing/from-kingo-pod/look-at-pages.md` tells the agent. The details, and
what the sandbox allows for it: `docs/sandbox.md`.

A project can also give its agents a browser they drive themselves, step by
step (open a page, click, type, read it): `kp projects browser on` in the
project's folder, or `kp projects` → the project → "Give its agents a
browser". It is Playwright's MCP server, with the same browser and locks,
inside the sandbox. It opens https pages and the project's dev server, not
files, and keeps what it writes in `look/browser/`. Its tools take room in
every request to the model, so it is off until a project turns it on (`kp
projects browser off`).

A project says what its agents may do in the course's apps: `kp projects
agent-permissions-in-apps limited|full`, or `permissions-in-apps = "full"` under
`[agents]` in a course's `kingo-pod-course.toml` (the project's choice
counts over the course's; Frank, 19 Dec 2026). Limited is the agents' own
logins: PostgreSQL's role `agent`, n8n's key that deletes nothing and
makes no credential, and Metabase's key in the group `agents (kingo-pod)`,
which runs questions only on the connection `classroom (agents)` (the
role `agent`) and keeps them in the collection `Made by the agents`. Full
is logins of their own with the student's rights, which `kp up` makes and,
once no project of the course has full any more, takes back: the role
`agent_yours`, with the rights of `student` and `agent`; n8n's key with
every scope; Metabase's key in Administrators. `docs/sandbox.md` has the details.

A project can give its agents LibreOffice, so that they turn slides and
documents into PDF and pictures and check them by eye: `kp projects
libreoffice on`, or `libreoffice = true` under `[agents]` in a course's
`kingo-pod-course.toml`. LibreOffice cannot start in the sandbox, so kp
runs it in a container of its own (Gotenberg, in Podman, with no way out
of its network), and the agents send it files through one port
(`docs/sandbox.md`, "A project's LibreOffice"). kp names what the laptop
lacks beside it (pdftoppm, and gcc with C's headers under Linux), and under
Linux offers to install it with `sudo apt-get`.

A project's agents can search the student's documents (PDF, Office, scans
and text), by meaning and by words, and get the passage, the file and the
page (RAG, retrieval-augmented generation). `kp search` shows the folders
they search, and `kp search add <folder>` adds one; `search = true` under
`[agents]` in a course's `kingo-pod-course.toml` begins with the folder
`documents`. The search runs in one container for the laptop, with no way out
of its network; a token per project opens only the folders of that project
(`docs/sandbox.md`, "A project's document search"). Or another computer
searches a folder, and the agents ask that one:
`kp search add <folder> --via search.example.org/reports`.

Under Linux, a computer that is always on can search for other people:
`kp search serve add <folder> <person>` says who may search which folder and
gives each person a search key. A service of the user's systemd keeps the
search running, also after a logout and after a restart. The search itself
answers on 127.0.0.1 only; `kp search serve on <address>` puts a web server in
front of it, Caddy, with an https address for other computers
(`docs/sandbox.md`, "The document search for other people").

The agents get Python and JavaScript packages as with plain Claude Code:
kp puts uv, pnpm and Node.js with npm, in fixed versions, on their PATH.
uv's cache, the Pythons uv gets and pnpm's store are one folder for all
projects (`~/.cache/kingo-pod/packages`), and an agent in one project can
change what another uses there; the rest is per project. A course may put
`pyproject.toml`, `uv.lock`, `package.json`, `pnpm-lock.yaml` and
`pnpm-workspace.yaml` at its top, and kp puts them at the top of each
project (`docs/sandbox.md`, "Packages: uv and pnpm").

## Apps

A course can bring apps, with PostgreSQL always beside them. kingo-pod runs
them in Podman, each course in its own network and with its own data, and
without Podman's socket. The apps:

| App | What for | On disk |
|---|---|---|
| `n8n` | workflows; its Code node runs in a container of its own, with Python, HiGHS, Pyomo and PuLP | 2.2 GB |
| `langflow` | flows; with ragas, statsmodels, NeMo Guardrails and the component Qdrant | 2.7 GB |
| `qdrant` | a database of vectors, with a key of its own | 0.2 GB |
| `cloudbeaver` | an SQL workbench in the browser, with the connection `classroom` | 0.7 GB |
| `metabase` | charts and dashboards on the course's data, with the connection `classroom`; the agents' questions and dashboards in their collection, on their connection `classroom (agents)`; its AI (Metabot) only with `metabase-ai = true` under `[apps]` or a student's `kp projects metabase-ai on`, with a key of the course's for `"metabase"` (OpenRouter's or Anthropic's), which kingo-pod puts in through Metabase's API, or the student's typed in its page; otherwise nothing goes out by itself | 1.1 GB |
| `jupyter` | notebooks in Python and Julia (JuMP, HiGHS, Ipopt); the agent works in them through jupyter-mcp | 4.6 GB |
| `jupyter`, variant `project-packages` | notebooks in Python with the packages of the project, those of its `pyproject.toml` and `uv.lock`, which the agent uses too; a project of a student's own gets this one | 0.5 GB and the packages |
| `mail` | the mailbox of the mail assistant: a course's, or your own (`kp mailbox`) | 0.1 GB |

PostgreSQL takes 0.5 GB. A course should name only the apps it needs. In
`kingo-pod-course.toml`:

```toml
port-offset = 2028   # the apps' ports: standard + offset (Langflow 9888)

[apps]
on = ["n8n", "langflow"]
from = "2.0.0"       # the app versions as kingo-pod 2.0.0 runs them
```

Some apps come in variants: the same app, its port, password and place for
the agent, with other packages. A course chooses one in `[apps]`, for
example `variants = { jupyter = "project-packages" }`. In a
project of their own, a student names it after a colon: `kp projects apps
add jupyter:julia` for the first Jupyter in the table.

- `kpc` and `kpo` start the apps of the project's course, beside their
  checks of key and course, and the agent starts once they run; it starts
  also when they do not (without Podman, with another course's apps that
  stay, an app that fails), with a line that says why and what to do. The
  apps run on after the session.
- `kp install` and a course that comes with `kp update` get the apps'
  images at once, all at the same time (a few GB the first time); without
  Podman they say how to get it and go on. `kp up` and `kpc` get what is
  still missing the same way. No download starts without room for the
  images and a fifth more for unpacking (on a Mac, as the Finder counts
  it, with what macOS frees only when it is needed).
- Old images go by themselves (part U): after an app started, after
  LibreOffice's container was made anew and after a course's apps were
  deleted, kingo-pod deletes the images that nothing needs any more, with
  one line that says how many. Only an image whose digest kingo-pod pinned
  itself, with no tag, that no course on the laptop needs and no container
  holds; `internal/apps/images.go` gives the four rules in full. `kp
  uninstall` deletes the old ones too, and with `--keys-and-data` every
  image of kingo-pod that no container holds; on a Mac only while
  Podman's machine runs.
- Hermes Agent by Nous Research as an app of a course (part V):
  `[apps] on = ["hermes"]`. Its gateway answers in Telegram and runs cron
  jobs while the course's apps run, in a container apart: Podman's own way
  out, not the course's network (on a Mac it still reaches the apps'
  ports), no port, read-only, its folder `~/hermes/<course>`
  outside every project. It gets the project's key like n8n, through stdin
  into its `.env`; `kp hermes <words>` runs Hermes' own command in it.
  `internal/apps/hermes.go`; the gaps are in `docs/sandbox.md`.
- `kp up` starts them by hand, for the course of the project you are
  in; `kp down` stops them, and their data stays; `kp logs [<app>]`
  shows what they wrote last.
- `kp apps` lists them with their addresses and states; in a terminal,
  pick one to open it in the browser (Jupyter logged in, Qdrant on its
  dashboard) or restart it, to see its login (n8n, CloudBeaver, Metabase,
  Qdrant's key, Jupyter's token), or for n8n, CloudBeaver and Metabase to
  give it a new one.
- `kp mailbox` sets up the mail service's account: a mailbox made for the
  course, from which kingo-pod sends what you approved in n8n, and only to
  your own address; or your own mailbox, from which it never sends, and
  where workflows may change mails or put drafts only after you turned
  that on with `kp mailbox` (both start off). The agent's own role in
  PostgreSQL reads the mail tables of a course's mailbox, but not those
  of your own, also not after `kp undo`. Workflows in n8n and flows in
  Langflow do read them, and the agent can build and run those with its
  keys. `kp mailbox forget` removes your own mailbox's mails from
  `classroom`. The course's case goes into `mail-case/` of the course,
  with its calendar in `mail-case/calendar.csv`.
- A project without a course can have apps of its own (Frank, 24 Dec
  2026): `kp projects apps` shows them as a list to tick, `kp projects
  apps add|remove <app>` is for scripts, and `kp up` and `kp apps` offer
  the list in a project without apps. The choice stands in
  `projects.toml`, which the sandbox does not reach, so no agent turns an
  app on. Containers, passwords and data go by the project's ID
  (`own--<project ID>`), and kingo-pod picks a `port-offset` from 4101 on
  that no course and no other project has. Every app but Mail, which reads
  the course's files. The versions stay until `kp projects apps update`.
  Hermes and Metabase's AI get the project's key only after a yes. An app
  taken away keeps its volume; `kp projects remove` deletes the data once
  the student typed the project's name, else the project stays; `kp
  install` refuses such a project's folder. `internal/cli/ownapps.go`.
- Only the apps of one course or project run at a time.
- `files-for-apps/` in the project is `/files-for-apps` in n8n and
  Langflow; what they write there belongs to you.
- Inside the apps, each reaches the others, and itself, by the app's
  name: `postgres:5432`, `http://n8n:5678`, `http://langflow:7860`,
  `http://qdrant:6333`, `http://jupyter:8888`. The names are the same in
  a course and in its preview, so a course's workflows and flows work in
  both; the containers' names (`kingo-pod-<course>-…`) work too.
- kingo-pod makes a password for each app on this laptop. The agent's own role
  in PostgreSQL reads the course's data in `classroom` and builds only in
  the schema `project`. The agent reaches it with `psql`; on a laptop
  without a psql of its own, that is kingo-pod's small psql (`kp` under
  the name `psql`, linked in the agents' tools folder): SQL from `-c`, `-f`
  or a pipe, psql's output and exit codes, and the backslash commands that
  look around (`\d`, `\dt`, `\dn`, `\l` and a few more; `psql --help`).
- kingo-pod sets the apps up: your account in n8n, and the project's keys:
  in n8n as credentials, each only for its provider's address, such as
  `OpenRouter (your key)`, and in Langflow as global variables named by
  their kind (`openrouter`; the OpenRouter key also as
  `OPEN_ROUTER_API_KEY`, the name older flows use). n8n also gets
  `PostgreSQL (classroom)`, the course's database, and the ways to Qdrant
  (`Qdrant (vector search)`), to the mail tables (`Mailbox (mail tables)`),
  to Jupyter (`Jupyter (run code)`, see below) and to Langflow
  (`Langflow (run flows)`, a key of Langflow's of its own, sent as
  `x-api-key` only to Langflow, for an HTTP Request node to
  `http://langflow:7860/api/v1/run/<flow id>`): each credential names its
  app, and in brackets what it is for. Langflow gets `qdrant_url` and
  `qdrant`. A
  key goes to the apps the
  course names in `for`; a kind the course does not name goes to all. No
  key for models goes into n8n's code runner or into Jupyter, where the
  agent could run code.
- The agent reaches each app on its port with a key of its own: n8n with
  fewer rights than yours, Langflow, Qdrant, and Jupyter, whose notebooks
  it uses through jupyter-mcp (the agents are told of it by
  the name of the variable, never the token). Jupyter reads PostgreSQL as
  the agent's role. `notebooks/` in the project is Jupyter's folder.
- With Jupyter beside n8n, a workflow runs code in Jupyter's kernel: an
  MCP Client node, or the MCP Client Tool of an AI Agent, with the
  endpoint `http://jupyter:8888/mcp` and the credential
  `Jupyter (run code)` (Bearer Auth, with Jupyter's token, only for
  Jupyter: by this name, or by its container's,
  `kingo-pod-<course>-jupyter`, which workflows of before used); the agent
  finds the address in `$N8N_JUPYTER_MCP_URL`. n8n gets no more of PostgreSQL this way: code in
  Jupyter runs as the agent's role, which reads `public` and builds in
  `project`, while n8n's own role reads and writes both. What is new is
  that a workflow can run any code in Jupyter's kernel, as the agent can
  through jupyter-mcp.
- n8n and Langflow keep the keys that lock their data in their own data,
  so nothing is lost if kingo-pod's file with the passwords goes.
- On a Mac the apps run in Podman's machine. kingo-pod makes it when there is
  none (`podman-machine-default`, with the memory the course's apps want,
  from 2 GB for PostgreSQL alone up to 9 GB with every app, and 1 GB for
  LibreOffice and 3 GB for the document search when a project's agents
  have them; macOS keeps 3 GB),
  starts it when it stopped, and restarts it when it runs but does not
  answer, as after the Mac slept. A machine that is there keeps its size.
  `kp apps` → "Give the apps more memory" gives it more, and so does the
  menu of a project's document search; the machine and everything in it
  stop for a moment.
- What Podman leaves behind, kingo-pod clears: a dead container that an
  unclean shutdown left in Podman's storage under an app's name (seen
  under WSL), and on a Mac a port that Podman's machine still holds for a
  container that is gone. It touches nothing that Podman still knows or
  that a running container uses.
- `course-data/` in the course holds its tables for `classroom`: `.sql`
  files kingo-pod runs, by name, then `.csv` files it loads into the table of
  their name (`mails.csv` into `mails`, `mail.inbox.csv` into
  `mail.inbox`; the first line names the columns, in any case: `Name` is
  the column `name`). The `.sql` files hold SQL only: a line that starts
  with `\` would be a command of psql, and `kp course build` refuses
  it. kingo-pod loads them when the apps start the first time; if a file
  fails, the apps start all the same, without `classroom`, and the next
  start tries again. A version with other course data waits for `kingo-pod
  update`, which asks before it loads it (and saves the old first).
- `app-templates/n8n/` and `app-templates/langflow/` in the course hold
  workflows and flows, as `.json` files the way the apps' APIs give them
  (`kp projects pack` writes them so). kingo-pod puts them into the apps at
  their next start, with their IDs and the credentials found by name. In
  them, the apps go by their names (`postgres`, `http://langflow:7860`),
  which are the same in the course and in its preview. A new
  version of the course replaces a copy the student did not change; next to
  one the student changed it puts the new one, as "… (course v2.0.0)"; one
  the student deleted stays gone. "the beginning" brings them back.
- `notebooks/` in the course holds notebooks for Jupyter and what they
  need beside them. kingo-pod puts it into `notebooks/` of each student's
  project, writable and in git, when an agent starts. A new version of the
  course replaces a file there that the student did not change; next to one
  the student changed or ran it puts the new one, as
  "week-3 (course v2.0.0).ipynb". One that is gone comes back at the next
  start. A package with notebooks has the format 2, for which an older kp
  says that it needs a newer one.
  [The guide for teachers](docs/TEACHER-GUIDE.md#a-course-with-python-notebooks)
  has the steps for a course with Python notebooks.

## Backups

kingo-pod saves a project before each `kpc` and `kpo`, and a course's project
also before the apps start in new versions (a course's new `from`), which
change their databases:

- the databases `classroom`, `n8n` and `langflow`, as `pg_dump` writes
  them, without n8n's executions and Langflow's logs;
- Qdrant's collections, each as a snapshot of Qdrant's, made only when it
  changed;
- n8n's workflows and Langflow's flows, each as a JSON file;
- the project's files as git would hold them, read without `.git/`, which
  the agent can change.

A project without a course has backups too, of its files and of its own
apps; they are kept by the project's ID, in
`backups/projects/<ID>/`, so two such projects never share them. `kp
projects remove` deletes them with the project, and `kp uninstall
--keys-and-data` deletes them all: a folder that becomes a project again
gets a new ID, so nothing could reach them. A course's backups stay with
the course. When such a project gets a course (`kp install` into its
folder), its moments go among the course's (a name the course has gets a
free one); what does not move, each `kp install` and `kp update` of the
course tries again.

Before a load of a packed file kingo-pod saves a moment. When it cannot
(files over 500 MB together), a load of files only takes the project's
own git as the way back, if git then holds every file: it commits first,
or names its last commit when nothing changed. After Ctrl-C, without git
of its own, or with a file git leaves out, the load changes nothing.

Files over 500 MB together cost one walk through the folder, not the
reading of them, and the session names them once, not again while they
stay; whatever else a backup lacks, it names at each session, and a
backup you asked for names everything. The backup that marks such a
folder holds nothing, and `kp undo` and `kp status` do not show it.

The agent starts as soon as each dump has begun (`pg_dump` holds that
moment), and the rest goes on behind; a backup is made in a hidden folder
and renamed at the end, so Ctrl-C leaves no half one. A backup that holds
the same as the newest is not kept (what n8n and Langflow write by
themselves does not count), and what did not change is a hard link to the
newest. kingo-pod keeps the newest 10 and the newest of each day for 14 days,
and the ones you saved yourself until you delete them. `kp status` shows
the last one.

## Undo

`kp undo` is a beta: it has had little testing so far (Frank, 15 Dec 2026),
and the guide says so.

`kp undo` shows the moments kingo-pod saved, the newest first, with why:
before a session, before an update, before an undo, saved by you. Pick one,
then what should go back: everything, your files only, n8n only, Langflow
only, or one workflow, flow or file (the files only where they differ from
now). Before it brings anything back, kingo-pod saves how it is now, so an
undo can be undone too; if it cannot save it, it changes nothing.

- Your files come from the copy in the backup, as git held them: changed
  files go back, files you made or changed since that the copy lacks go
  (the moment before the undo holds them), and what git does not hold
  (`.env`, big files) stays, as does a file older than the moment that git
  did not hold then.
- A database goes back whole: kingo-pod fills a new one from the backup and
  puts it in place of the old in one step, only when that worked; Ctrl-C
  waits until it is there and the app runs again. n8n and Langflow keep
  the keys that lock their credentials in their own data, so the
  credentials of the moment still open; kingo-pod then sets the app up as at
  each start.
- One workflow or flow goes back with its ID, in place of the one there is
  or anew; a workflow that runs now stops first.
- A moment from newer versions of the apps (after an update) can bring
  back only your files.
- "the beginning" starts n8n, Langflow or the course data anew, as at the
  course's start, after you type the part's name; your files stay. The
  course chooses the parts in `[reset] parts`; "everything" is always
  there and names what it takes, also a part `[reset]` leaves out.
- "+ Save this moment" saves how it is now; `kp undo --executions` takes
  n8n's executions too (only the 3 newest such moments keep them).

## Pack into one file

`kp projects` → a project → "Pack into one file" (or `kp projects
pack [<folder>]`) writes the project into one zip in your Downloads: its
files as git holds them, n8n's workflows and Langflow's flows as their APIs
give them (`apps/n8n/<id>.json`, `apps/langflow/<id>.json`), and
`kingo-pack.toml`, which says what it is. To hand in, to share with your
team, to take to a new laptop. What the course and kingo-pod bring
(`course-material/`, `AGENTS.md`, `from-kingo-pod/`, the AI's memory and
sessions) is not in it. kingo-pod packs nothing if a key it knows is in it: one
of your keys, or a key or password of the apps. On Windows the zip goes
into Windows' Downloads folder, where a Windows student looks, not into
Ubuntu's (part 7m): kingo-pod asks Windows for the profile folder
(`/mnt/c/Windows/System32/cmd.exe /d /u /c echo %USERPROFILE%`, then
`wslpath`); without Windows' interop, with a Downloads folder moved
elsewhere, or when Windows refuses the file there, it goes to Ubuntu's
Downloads, or the home folder without one. While kingo-pod writes, the
file's name ends in `.unfinished-…`; Ctrl-C stops the packing and leaves
nothing behind.

"Load a packed file" (or `kp projects load <file> [<folder>]`) puts it
into a project of the same course. The menu lists the packed files of the
project's course in your Downloads (on Windows, Windows' Downloads too),
newest first, and "Another file …" for one elsewhere. kingo-pod saves how it is first (before a
load; `kp undo` brings it back), then the files come in (a file of yours
that differs goes to `kingo-saved/<date-time>/`; files the packed file
lacks stay), and the workflows and flows with their IDs, in place of the
ones there or anew. A workflow's credentials are found by their name, so
`OpenRouter (your key)` is your own on every laptop.

## The course's commands

A course can bring commands for the students' terminal. `[commands]` in
`kingo-pod-course.toml` names each, with its file in `commands/` and one line
for `kp help`:

```toml
[commands]
mail = { run = "commands/mail.sh", about = "check the course mailbox" }
```

`kp mail` then runs `commands/mail.sh` with `sh`, in the folder the
student is in, with the student's arguments; its exit code is kingo-pod's. It
runs the command of the course of the project the student is in, else of
the course's project used last (`kpc` takes one without a course
there); `kingo-pod ai-mba-2027 mail` names the
course. Tab completes the commands, and `kp help mail` says where one
comes from.

- A command runs with the student's rights, outside the sandbox. Its files
  stay where kingo-pod keeps the course, which the sandbox does not open, so the
  agent cannot change what runs; they never go into the project. The
  project is open to the agent, though: a command should run nothing it
  finds there (no `python -m`, no `source` of a file in the project).
- It gets the student's environment and `KINGO_COURSE`,
  `KINGO_COURSE_VERSION` and `KINGO_PROJECT` (the project's folder); with
  apps, for each `KINGO_<APP>_URL` (`http://127.0.0.1:<port>`, for
  PostgreSQL `postgresql://127.0.0.1:<port>/classroom`) and
  `KINGO_<APP>_CONTAINER`, and `KINGO_PODMAN`, the Podman kingo-pod uses.
  Once `kp up` has set the apps up, it also gets what the agents get for
  them, under the same names (part 7j): `N8N_BASE_URL` and `N8N_API_KEY`
  (the agents' key, not kingo-pod's), `LANGFLOW_BASE_URL` and
  `LANGFLOW_API_KEY`, `METABASE_URL` and `METABASE_API_KEY`, and `PGHOST`,
  `PGPORT`, `PGUSER`, `PGDATABASE`, `PGPASSWORD` as the role `agent` (the
  student's other `PG…` variables go); always the agents' limited ones. A test bench of the course needs not know where kingo-pod keeps
  the keys. A command that needs another role sets `PGUSER` and
  `PGPASSWORD` itself.
- Names: a to z, 0 to 9 and `-`, at most 20 characters, at most 20
  commands; none is called like a command of kingo-pod, and no course either.
  `kp course build` checks that each file is in `commands/`, which may
  hold more files the commands use. A command finds the course's folder
  as `"$(dirname "$0")/.."`, so it can copy files of the course, such as
  data from `course-material/`, into `"$KINGO_PROJECT/files-for-apps/"`,
  where n8n and Langflow see them.
- `kp install` shows the commands before the student says yes. A new
  version with a new command, or with another file in `commands/`, waits
  for `kp update`, which shows what is new or changed.

## Status, doctor, update

`kp status` answers a student's questions, in their words: is
everything ready (and if not, what to do, worst first, each with its
command), what `kpc` opens and why, the folder, the model and the key with
what it may still spend (as OpenRouter said at the last check), the laptop
with bars for memory and storage, the apps of the course and how they are
(and the room their images take), the other projects, and whether a newer
kingo-pod is out. `kp status --all` adds the technology for the teacher:
versions, places, settings, the projects with their IDs, the key names
(never the keys), the apps' images and Podman's version, the last error
from the log.

`kp doctor` checks more, and slower: GitHub and the laptop's clock
(certificates fail when it is off by more than 5 minutes), the terminal's
lines, the sandbox (`nono setup --check-only`), Claude Code, OpenCode, Codex, pi,
the key at OpenRouter now, free room, disk encryption, the projects'
folders, the right-click entries, and when a project has apps, LibreOffice
or the document search: Podman (4.9.3
or newer, as Ubuntu 24.04 has it), under Linux the IDs that rootless
Podman gives its containers (`/etc/subuid`, `/etc/subgid`), on a Mac
Podman's machine and its memory, and room for images not downloaded yet. It says what to
do, and ends with 1 when something does not work.

`kp update` reads the version and the SHA-256 of the programs from the
`install.sh` of the line above, so it always agrees with a fresh install.
A newer kingo-pod is downloaded next to the old one, checked, and renamed into
its place in one step; a download that does not match changes nothing.
Then the new kingo-pod gets its own fixed copies of the agents, removes the
old ones, and writes its lines and right-click entries again, with the
names chosen before. kingo-pod never goes back to an older version, and a
build of its own (`dev`) stays as it is.

`install.sh` names two versions of kingo-pod: the newest release, and the next one
before its release (`next`), for those who test it. A release of kingo-pod
gets releases only; a pre-release (`2.0.1-rc.1`) gets the next pre-release
and each release. `kp update --next` and `… | sh -s -- --next` take the
next one once, and from then on that kingo-pod is a pre-release. `KINGO_UPDATE_FROM` and
`KINGO_INSTALL_FROM` (only `file:///…` or `http://127.0.0.1:…`) point
tests at their own build.

## Build and test

```sh
go test ./...
go run ./cmd/kp help
scripts/build.sh          # dist/kp-{darwin,linux}-{arm64,amd64} and SHA256SUMS
```

`KINGO_DRY_RUN=1`: `kpc` and `kpo` print the sandbox and the command line
instead of starting the agent, kingo-pod downloads nothing and checks no key,
and a right-click entry writes its file but opens no Terminal.

The CI also runs the line itself, with its own build, in a fresh home
folder on Ubuntu and macOS (`test/install/run.sh`), then `kp status`,
`kp doctor` with the real nono, and `kp update` to a newer build.

A release (only on the instructor's word): `scripts/release.sh` builds the
programs and writes their SHA-256 into `install.sh` (a release into the
first block, emptying `next`; a pre-release into `next` once there is a
release, before that into the first); then commit, tag
`v<version>`, push. The workflow "kingo 2.0 release" builds again from the
tag, checks that the programs match `install.sh`, and publishes them.
Push `main` after that: `kp update` reads `install.sh` from it, so
students get the release only then. kingo-pod up to 2.0.0-rc.17 reads
`install.sh` from the branch `feature/kingo-2.0` of frankhuettner/kingo-pod,
where 2.0 was begun, and downloads from that repository's releases: keep
that branch and the release v2.0.0-rc.18 there, the first kingo-pod that
reads it here.

## Where kingo-pod keeps its files

| Place | What |
|---|---|
| `~/.local/bin/kp` | the program |
| `~/.config/kingo-pod/` | `settings.toml`, `keys.toml` (readable by you only; with Touch ID each key locked), `models.toml` (the models chosen for your keys); `courses.toml`, `course-keys/`; `apps/<course>.toml`: the passwords and keys of a course's apps, made on this laptop (`apps/own--<project ID>.toml`: of a project's own apps) |
| `~/.local/share/kingo-pod/` | `programs/`: fixed copies of nono, Claude Code, OpenCode, Codex, the browser, Node.js, playwright-core, and `tools/`, look and clickthrough as kingo-pod wrote them, and psql, a link to `kp`; `projects.toml`, the list of projects; `agents/<agent>/<project ID>/`: the agents' settings, login and data; `backups/<course>/` and `backups/projects/<project ID>/`: the backups of a course's project and of a project without a course, which the sandbox does not reach |
| `~/.local/state/kingo-pod/` | `kingo-pod.log`, `last-project` (the projects used last, the newest first); `claude-login.json`: the real tokens of your Claude login (plain text, readable by you only), and the locks of the login (`claude-login*.lock`); `sandbox/<project ID>/`: the sandbox profiles; `apps/lock`: one kingo-pod at a time starts or stops apps |
| `~/.cache/kingo-pod/` | downloads; `agents/<agent>/<project ID>/`: the agents' temp files and caches (delete them between sessions only); `right-click/`: the file Terminal opens for a right-click entry, which removes itself |

Outside these, with their reason: kingo-pod's lines in `~/.zshrc`, `~/.bashrc`
or `~/.bash_profile` (where a new terminal looks), and on a Mac the
right-click entries in `~/Library/Services/kingo-pod - ….workflow` (where the
Finder looks).

XDG variables (`XDG_CONFIG_HOME` …) count when they hold an absolute path.

kingo 1.x uses two of these folders too: `~/.config/kingo-pod` for its keys,
`~/.local/share/kingo-pod` for its nono and browser. kingo-pod 2 touches only its
own files there, also in `kp uninstall`, and keeps its programs in
`programs/`, because kingo 1.x deletes every other nono next to its own.
The shortcuts of kingo 1.x (`kpc kpcl ky kyl kingo-pod`) count as taken: kingo-pod 2
asks before it takes one of their names.

## Projects

`kpc`, `kpo`, `kpx` and `kpp` work in a project: a folder of your work that kingo-pod knows.
`kp projects new ~/projects/thesis` makes one (kingo-pod makes the folder
if it is not there); `kpc <folder>` with a folder that is none asks once
whether to make it one. `kp projects` lists them, and opens, removes or
changes one.

Without a folder, `kpc` opens the project whose folder you are in. Anywhere
else, it opens the project without a course that you used last, at first the
playground, `~/projects/kp-playground`, which `kp setup` makes (and `kpc`, if
it is gone). It never opens a course's project there; with one course, it
says how to open that: `kpc ~/ai-mba-2027`. The course is not the student's own
space; the playground is, for trying things or as a "digital brain" (Frank,
11 Dec 2026). The playground takes the key that `kpc` gives it at its first
start, and counts as used only from then on. When that is the student's
only key and a course's, `kpc` asks first, once, as the course's budget
would pay; without a terminal it does not take it (Frank, 12 Dec 2026:
"Einmal nachfragen"). Only its name makes a key a course's: "OpenRouter
ai-mba-2027 key" (or a name from before, "OpenRouter course key" or
"course key"), or "KT ai-mba-2027 key" for a provider the course names,
as `kp install` names a key pasted there. A key of the student's own
stays theirs when a course uses it too (Frank, 17 Dec 2026: "Name
entscheidet"). `kp undo`, `kp backup` and `kp projects pack` and `load`
still take the project used last, a course's too: "run `kp undo` in a
second terminal" finds the course. `kp apps` and `kp status` take the
project with apps used last, and the course's commands the course's
project used last (Frank, 17 Dec 2026), so that a `kpc` in the playground
does not leave them without apps; in the folder of a project without apps,
`kp up` and `kp apps` ask in a terminal whether the student means the
others or wants apps here, and without one they say where the others are.
`kp logs` and `kp mailbox` take the project whose apps run, else the one
used last (`kp mailbox` only one whose course has Mail). In a terminal, `kp up` (with two projects or more that
have apps), `kp undo` and
`kp projects pack` (with two projects or more) ask which one first, with
the cursor on the one they would take (Frank, 18 Dec 2026).

The agents have names too (Frank, 12 Dec 2026): `kp claude`, `kp
opencode`, `kp codex` and `kp pi` start with the switches their line names.
The shortcuts `kpc`, `kpo`, `kpx` and `kpp` start the agent the way it
started last time in the project (part O; Frank, 14 Dec 2026: "set kpc to what was picked last"):
with `--yolo` and `--continue` of the agent's last start there, which kp
keeps in `projects.toml` (`agent-switches`), and kp says which it takes.
One list, `internal/shortcut`, makes the commands, the shell's lines, the
right-click entries and the names a course may not take. The shortcuts
with letters of kp 2.0.0-rc.25 and before (`kpcy`, `kpcl`, `kpcyr`, …)
are gone: kp names the long form to type now, the shell's lines keep them
until after v2.0.0 for that, and no course may take their names. The
guide explains the long form first, then `kpc`. kp takes its own options before the
agent's: the folder, `--read`, `--write`, `--yolo`, `--login` (Claude Code
only) and `--continue`, which goes on with
the project's last session (Claude Code, OpenCode and pi with their own
`--continue`, Codex with `resume --last`; at the agent's first start in
the project, which kp sees by its own folder for the agent and the
project, kp leaves it out and says so, as Claude Code would stop without
a session: Frank, 12 Dec 2026). The rest goes to the agent; kp
stops before it starts anything when Claude Code's `--yolo` or `--login`,
or Codex's `--continue`, come after the agent's options, where the agent
does not know them (after a `--` they are the agent's to hand on). The
agent's own switches for acting without asking
(`--dangerously-skip-permissions`, Claude Code's `--permission-mode
bypassPermissions` and `auto`,
OpenCode's `--auto`, Codex's `--yolo`,
`--dangerously-bypass-approvals-and-sandbox`, `-a never` and `-c
approval_policy=never`) go on, and kp says so in a line that names `--yolo`
for the open laptop: without it the laptop stays closed (the CI's sandbox
tests start the agents so). Claude Code asks before commands because kp's
settings say `permissions.defaultMode = "default"`, as Claude Code starts
in auto mode otherwise (kingo 1.4); a mode the student types wins (Frank,
12 Dec 2026).

kingo-pod puts this into the folder:

| What | Who writes it | In git |
|---|---|---|
| `AGENTS.md` | kingo-pod, at each start (its first line holds the project's ID) | no |
| `ai-briefing/from-kingo-pod/`, `ai-skills/from-kingo-pod/` | kingo-pod; the skill `/write-notes-for-next-session` | no |
| `ai-briefing/team/`, `ai-skills/team/` | you and your team: what the agent should know, your skills | yes |
| `ai-memory/` | the agent: what it keeps, and `notes-for-next-session.md` | no |
| `ai-sessions/` | the agents: the conversations of Claude Code, OpenCode, Codex and pi | no |
| `.claude/skills/` | kingo-pod: links to the skills in `ai-skills/`, for Claude Code | no |
| `.gitignore` | kingo-pod, between `# kingo-pod: start` and `# kingo-pod: end`; the rest is yours | yes |

kingo-pod starts git in the folder (with go-git: you need no git of your own)
and commits your files before and after each session ("kingo-pod: before
session", "kingo-pod: after session"; off with `commits = false` in
`settings.toml`). A file over 50 MB stays out, and so does a commit of over
500 MB together. A folder that has git already keeps it; inside another
repository kingo-pod does not commit.

Each project has its key for the model; with one key there is nothing to
choose, with more `kp projects` or `kp projects new --key` picks it.

A start with `--key <name>` (`kp claude --key ollama`) gives the key to that
agent alone, in that project (Frank, 13 Dec 2026: "Pro Agent"). kp keeps
it in `projects.toml` (`agent-keys`), so the next `kpc` takes it too; the
other agents and the apps keep the project's keys. `--login` is kept the
same way (`(login)` in `agent-keys`): after `kp claude --login`, `kpc`
and `kp claude` take the login in that project.
kp checks that the agent can take the key, asks once before a project
takes a course's key that it does not use yet, and `--key` with the
project's key ends the choice. **Choose its keys** in `kp projects` is for all the agents
and ends every choice of one; `kp keys remove` ends the choices that named
the key, `kp login logout` those of the login. `kp projects` and
`kp status` show them ("kpc: ollama", "kpc: login").

A course key, the OpenRouter key kp names after its course
("OpenRouter ai-mba-2027 key", or "OpenRouter ai-mba-2027 key 2", …;
Frank, 12 Dec 2026) and tells students to use, takes the course's model:
that of the course whose project takes it, else of the course it is named
after (or of that course's preview, on a teacher's laptop), else of the one
course kp installed on the laptop (a preview does not count here), else
GLM 5.3 Flash. "OpenRouter <course> key" counts only for a course on the
laptop or its preview, so a key of one's own such as "OpenRouter work key"
stays one's own. It counts while the course's folder holds a version, also
one that cannot be read; the empty folder a first install leaves after a
wrong password or a no does not count. A key's name may have 48 characters,
enough for the longest course name; a word of more than 32, or one that
begins like a key, looks like a key pasted in the wrong place. The names from before, "course key" (up to rc.21) and
"OpenRouter course key", still count, for every course. The course pays,
so `kp keys` refuses another model for it, and `kp keys add` keeps no other
kind of key under its name. For a new OpenRouter key, kp proposes the name
of the first course on the laptop that has
no key under its name yet (and none once a key has a name from before), in
any project: the key works in every one, and `kp status` names the same
key as `kpc`. The courses come in the order kp installed them
(`courses.toml`; when kp cannot read it, the course folders by name),
never a preview, and only those that count for a course key. Else it
proposes "my own OpenRouter key" (`keyNameFor`).
A course names its model in the line of its key, with how many tokens the
model holds (a student's kp needs no network for it at a start):

```toml
[keys]
openrouter = { for = ["agents"], model = "openai/gpt-oss-20b", context = 131072 }
```

`kp course build` checks both at OpenRouter, and again only when they
changed since the last build (`.kingo-pod-built` remembers them). It
refuses a model that no provider at OpenRouter serves with zero data
retention (OpenRouter's list `/api/v1/endpoints/zdr`, without Safety
Retention): the course's key must not send students' work to a provider
that keeps it, as GLM does not. And `context` must fit one of these
providers too, since the agents compact only at `context`. A smaller
`context` than the model holds makes the agents compact a session there,
which costs less; alone, it is for GLM 5.3 Flash:
`openrouter = { for = ["agents"], context = 200000 }`.

Every other OpenRouter key is the student's own. A model chosen for it
counts in every project, also in a course's: `kp keys add <name> --model
<ID>`, `kp keys model <name> <ID>` (`default` takes the choice back), or
`kp keys` → the key → "Choose its model". `--context <tokens>` beside the
ID makes the agents compact a session there, from 100000 tokens to what
the model holds. In place of the ID, a key takes a preset of its OpenRouter
account, `@preset/<name>`. OpenRouter's public list has no presets, so kp
asks with the key: the preset must use a tool in at least one of the three
APIs before kp keeps it. Its tokens come from `--context` or from the list
OpenRouter gives that key; else they count as 100000, the least that kp
takes for the agents. kp cannot read a preset. It says which model answered
its try, keeps that name for `kp keys`, and checks nothing else about the
preset's models. A course may name a preset too, also
without `context`. Only a key of the account that keeps it can use it, so a
student's own key without a model takes GLM 5.3 Flash in that course, and a
new key of the course tries the preset at once. A package whose preset has no
`context` has the format 2, for which an older kp says that it needs a newer
one. Without a choice it takes the
course's model in a course's project and GLM 5.3 Flash elsewhere. kp looks
the ID up in OpenRouter's list of models, which anyone may read (the
request carries no key), and refuses a model without tools, one that
kpc, kpo, kpx or kpp cannot reach (one key serves all four), one that holds fewer than
100000 tokens (so that Claude Code always takes kp's window for
compacting), and one that writes fewer than 32000 in one answer (OpenCode
asks for that many). For a model that no provider serves with zero data
retention, it says that the providers may keep what the agent sends, and
takes it: the key is the student's. The choices live in
`~/.config/kingo-pod/models.toml`, by the key's name, with the model's
name and context, so a start needs no network; `keys.toml` stays as an
older kp reads it, and no agent reaches either file. A session compacts at
what the model holds, with no cap of kp's own (GLM 5.3 Flash: 1048576
tokens), unless the course or the student set a smaller `context`. Each
step of the agent sends the whole session, so a long session costs more
with each step; `/compact` or a new session makes it cheap again.

A key of another provider goes to the address the student gives:
`kp keys add <name> --address <url>`. One address is enough. kp asks that
server, and no other, for its list of models with the key, takes the
tokens from the list where it names them, and finds out with an empty
request at each API's address which of the three it offers. Once the key
is kept, the model uses a tool in each of these APIs, which costs a few
hundred tokens. `kp keys model <name>` shows the list again and changes
the model; `kp keys check` and an agent's start say when the list has the
model no more. `kp keys add <name> --address <API>=<url> … --model <ID>
--context <tokens>` gives all of it, and kp then finds out nothing itself.
`models.toml` keeps the addresses, the model and its tokens by the key's
name.

## Your Claude login

`kp claude --login` starts Claude Code with your own Claude subscription.
At the first start Claude Code asks you to log in, in the browser. nono
hands the real tokens to kp, outside the sandbox, and kp keeps them in
`claude-login.json` in its state folder (plain text, readable by you
only). Claude Code gets stand-ins only, in
`agents/claude-login/<project ID>/`. The nono of each session asks kp for
the real token, and kp renews the tokens at Anthropic with Claude Code's
client ID. So Claude Code runs with the login in several projects at
once, and a project without a login gets the login of another project at
its start. kp keeps
`--login` for the project (see [Projects](#projects)).

`kp login` says whether this laptop has your login, and in a terminal asks
whether to log out. `kp login logout` logs out: kp deletes
`claude-login.json`, the stand-ins, and the login's tokens in nono's file
(other logins there stay). An open session loses the login within a
minute, when its nono asks kp again. Claude Code's own `/logout` deletes
its project's file and tries to revoke the login at Anthropic.
`claude-login.json` stays: the next start gives the project the login of
another project, if one has it. If Anthropic took the login back, Claude
Code asks for a new one. Your Claude account stays as it is.

A login made with kingo-pod 2.0.0-rc.25 or before lay in nono's own file
(`~/.local/state/nono/oauth-capture/providers.json`); the first start of
Claude Code with the login moves it into `claude-login.json`.

OpenCode with a ChatGPT login comes after v2.0.0. At the login
OpenCode checks the signature of OpenAI's ID token, and nono replaces that
token or refuses the answer, in every version so far. Codex with a ChatGPT
login is not there yet either: it needs a test by hand with a
ChatGPT account first.

## Codex

`kpx` starts Codex (OpenAI's coding agent, a fixed copy, 0.174.0) with
your key's model through OpenRouter, as `kpo` starts OpenCode; with
`--yolo` without questions. kingo-pod gets Codex at the first `kpx` (about 115 MB
to download, 300 MB on the disk), not in `kp setup`, so that a laptop
where no one starts it does not carry it; `kp update` keeps it new once it
is there. Codex asks before each command that does more than
read, and before each change of a file. kingo-pod gives it, per project,
its own folder (`agents/codex/<project ID>/`, Codex's `CODEX_HOME`), the
conversations in `ai-sessions/codex/`, the project's skills, the apps
and the browser, and in `agents/codex/<project ID>/AGENTS.md` the text of
the briefing and of the notes of the last session, as Codex does not
follow the `@` of the project's `AGENTS.md`. kingo-pod writes Codex's
`config.toml` at each start. Codex's own web search is off: it runs at
OpenAI, which an OpenRouter key does not reach; the agent reads pages
with curl, as the others do. Only an OpenRouter key works with Codex.

## pi

`kpp` starts pi (Mario Zechner's and Earendil's small coding agent, MIT, a
fixed copy, 1.10.0) in the sandbox, as `kpx` starts Codex (part W; Yanbo's
idea). kingo-pod gets it at the first `kpp` (about 56 MB). pi speaks
OpenAI's Chat Completions API with an OpenRouter key, a provider at an
address and a model on your laptop, and Anthropic's Messages API with an
Anthropic key, where it starts with Claude Sonnet 5.5 (`/model` in pi, or
`kpp --model <ID>`, picks another). kingo-pod gives it, per project, its
own folder (`agents/pi/<project ID>/`, pi's `PI_CODING_AGENT_DIR`) with its
`models.json` and the apps' and the browser's MCP servers, the
conversations in `ai-sessions/pi/`, the project's skills and the briefing's
text. pi has no questions of its own: kingo-pod's extension asks before each
command and each change of a file, unless you start it with `--yolo`.
pi loads no extension or package by itself, only one you name with `-e`.

## Touch ID for your keys

On a Mac with Touch ID or Apple silicon and macOS 14 or newer, `kp setup`
offers to guard your keys with Touch ID (off until you turn it on;
`kp setup --touch-id on`, and `off` again: without `--yes`,
the switch changes only this and asks nothing else). Then `keys.toml`
holds each key locked with [age](https://age-encryption.org) to a key of
its own, and that one locked to a key in your Mac's Secure Enclave, made by
[age-plugin-se](https://github.com/remko/age-plugin-se) 0.3.0, which
kingo-pod downloads with a fixed checksum. Touch ID or your Mac's password
opens it; a copy of the file is useless on any other Mac.

- Touch ID asks once at each start of an agent, for all your keys, and
  not again in that run, also after you cancelled it. kingo-pod holds the
  opened key of the file for the session and gives your key to nono
  through a socket of its own, in kingo-pod's state folder: only
  `kp keys get` that this nono started may ask, and the agent cannot
  reach it. A key you replace during the session goes to the agent at
  nono's next ask.
- `kp keys`, `kp status`, `kp projects` and `kp doctor` never ask. `kp keys
  check` asks. `kp up` asks only when an app must get a key anew, such as
  after you replaced it; turning Touch ID on or off changes nothing in the
  apps. If you cancel there, that app goes without the new key this time,
  and the next `kp up` asks again.
- `kp setup --touch-id` waits for no agent: while one runs, it asks you to
  close your agents first.
- The file shows a provider's beginning and the last 4 characters of a
  key, and only of a long one. `kp projects pack` finds such a key by a
  slow, salted sum without Touch ID; a short one it cannot look for, and
  says so.
- kingo-pod deletes no key. When your keys cannot be opened (another Mac,
  an erased one), `kp setup --touch-id off` names the cause and, after
  your yes in a terminal, sets them aside: the whole file stays beside it
  as `keys.toml.locked-<date>`, and you paste the keys again.
- Not guarded: the copies in n8n and Langflow, and the apps' secrets.
  Backups from before you turned it on may hold your keys readable.

## The sandbox

What an agent started with `kpc`, `kpo`, `kpx` or `kpp` can and cannot reach, and what stays
shared (`/tmp` on a Mac): [docs/sandbox.md](docs/sandbox.md). With `--yolo`
(and with `kpc`, `kpo`, `kpx` or `kpp` after a start with it in the project) the
agent asks nothing, and this laptop is open to it: every
port, to connect and to listen, and look and clickthrough without their
locks ("The open laptop" there).
