# kingo-pod: the guide for students

<!-- On the website, a part for one laptop shows only for that laptop: see
"Mac or Windows" in site/README.md before you move a laptop's words. -->

kingo-pod puts a coding agent and the apps of your course on your own
laptop. The agent is Claude Code, OpenCode, Codex or pi. It writes and changes
files with you, and it can build workflows in n8n and flows in Langflow. It
works inside a sandbox, where it can change the files of your project and
little else on your laptop. The apps of your course, such as n8n, Langflow
and a database, run on your laptop too, so your work does not depend on a
server or on the Wi-Fi. And kingo-pod saves your project before every
session, so you can always go back.

You install it once, with one line, and your course with another. After
that, one short command starts the agent: `kpc`.

**For the first steps on one page, open the quickstart:**
<https://skkgsb.github.io/kingo-pod/student-quickstart/>. This guide has
each of them in detail, and all that comes after them.

![On your laptop, the agent works in a sandbox with your project. The
course's apps run beside it and share files-for-apps/ with the project. The
agent looks things up on the web, and kingo-pod adds your key on the way to
the model, so the agent never sees it. Your other files are out of its
reach, unless you give it a folder.](img/student-laptop.svg)

> **Jump to:** [Before you start](#before-you-start) ·
> [Install](#install-kingo-pod-and-your-course) ·
> [Start working](#start-working) · [The commands](#the-commands-you-need) ·
> [The apps](#the-apps-of-your-course) ·
> [Your project folder](#your-project-folder) ·
> [When something breaks](#when-something-breaks) ·
> [New versions](#new-versions) · [Keys and models](#keys-and-models) ·
> [Hand in and share](#hand-in-and-share) ·
> [Uninstall](#uninstall-kingo-pod)

## Before you start

You need:

- 8 GB of memory works, and 16 GB is better. The apps of a course need
  their own memory, besides your browser and the agent.
- Good internet, once. Install at home, not on the classroom Wi-Fi. After
  the first install, the apps start without a download.

**If you have Docker, keep it:** kingo-pod does not use it. Quit Docker Desktop
while you work with the apps of your course, since it takes memory too.

**On Windows,** you need Windows 10 or 11. kingo-pod runs inside Ubuntu, so
set up Ubuntu first (see [On Windows](#on-windows-ubuntu-once)).

**On a Mac,** a course with apps
(n8n, Langflow …) needs **Podman**, the program that runs the apps (see
[On a Mac](#on-a-mac-podman-once)). Your teacher tells you whether your
course has apps. Without apps, a Mac needs nothing more: go on to
[Install](#install-kingo-pod-and-your-course).

### On a Mac: Podman, once

**Install Podman** for a course with apps, as
<https://podman.io/docs/installation#macos> describes, but skip its
`podman machine` commands: kingo-pod makes and starts Podman's machine
itself, with the memory your course needs.

### On Windows: Ubuntu, once

kingo-pod runs on Windows inside **Ubuntu 24.04**, a Linux that Windows
brings with it (WSL). You turn it on once.

**Open PowerShell** from the Start menu, paste this line and press Enter:

```powershell
wsl --install -d Ubuntu-24.04
```

**Follow Windows from there:** restart if it asks you to, then choose a
user name and a password for Ubuntu.
[Microsoft's guide to WSL](https://learn.microsoft.com/en-us/windows/wsl/install)
shows each step. Remember the password: Ubuntu asks for it when kingo-pod
installs something into Ubuntu.

**Open Ubuntu 24.04** from the Start menu if Ubuntu does not ask in the
PowerShell window, and later whenever you need it. Take this entry, also
when an older Ubuntu is there too: an older Ubuntu has a Podman that is too
old for the apps, and kingo-pod says so.

From now on, everything happens in the **Ubuntu 24.04** window: the install
line, `kpc` and every `kp` command. Where this guide says terminal, it means
this window. Your browser stays the one in Windows: it opens the apps at
their `localhost` addresses.

> **Right-click into the Ubuntu window to paste:** Ctrl+V often does
> nothing there. On some laptops, Ctrl+Shift+V works too.

## Install kingo-pod and your course

kingo-pod comes first, with one line that is the same for everyone. Your
course comes after it, with a line from your teacher.

![You install kingo-pod with one line, the same for everyone, then your
course with the line from your teacher; then kpc with your course's folder
starts the agent.](img/student-install.svg)

**On a Mac,** open the **Terminal** app (press ⌘ Space, type *Terminal*,
press Enter).

**On Windows,** open **Ubuntu 24.04**.

**Paste this line** and press Enter:

```sh
curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
```

**Never put `sudo` in front of it.** kingo-pod installs everything into your
home folder and needs no admin password for itself.

**Answer kingo-pod's questions:** Enter takes what it shows or marks. For
a Yes/No question, it marks Yes where you go on with what you started, such
as installing what kingo-pod needs, and No where something would be deleted,
replaced or changed for good: there, press y to say yes. It asks, in this
order:

1. **On a Mac:** which entries you want when you right-click a folder in the
   Finder (see [Right-click on a Mac](#right-click-on-a-mac)). Enter keeps
   the ticks that are there.
2. **What else kingo-pod should do:** Tab completes its commands; it keeps
   your files in git, with a commit before and after each session; after a
   session, the sandbox lists what it blocked. Space ticks a line, and Enter
   saves.
   - **On a Mac** with macOS 14 or newer, it also offers Touch ID for your
     keys (see [Touch ID](#touch-id-for-your-keys-on-a-mac)).
3. **Under Ubuntu:** whether it may install the packages that the agent's
   browser needs. Press Enter for yes. Ubuntu then asks for your Linux
   password.

kingo-pod then gets Claude Code, OpenCode, the sandbox and a browser for
the agent. It also makes your playground, `~/projects/kp-playground`: a
project of your own, to try anything. At the end it says:

```
✓ kingo-pod is set up. To change the setup later, run: kp setup
```

**Then open a new terminal window.** A new window is needed once: only a
new window knows kingo-pod's commands.

### Your course

Your teacher gives you **one line** for your course. It looks like this,
with your course's address at its end:

> `kp install https://…/<course>.kp`

**Paste the whole line from your teacher** into the new terminal window,
not the example above, and press Enter. kingo-pod asks, in this order:

1. **The course.** kingo-pod shows the course's signature, as a
   fingerprint. If your teacher shared a fingerprint, compare the two. If
   they are the same, the course comes from your teacher. **If they differ,
   press n for No when kingo-pod asks whether to install the course, and
   tell your teacher.** A course with a password asks for it now, once.
   Then kingo-pod shows the course's title and version, its apps and what
   they take on your disk, and the keys it needs, and asks whether to
   install it. Press Enter for yes.
2. **Where the course's project should be.** Press Enter for the folder
   that kingo-pod shows, such as `~/ai-mba-2027`.
3. **Your course's key,** if the course needs one. Your teacher gives you
   this key. Paste it and press Enter. You see stars or dots in place of
   the key: that is on purpose. kingo-pod names the key after its provider
   and the course, such as `OpenRouter ai-mba-2027 key`. If you added an
   OpenRouter key before, kingo-pod asks whether to use it. Press Enter for
   yes if it is the key from your teacher for this course. If it is a key
   of your own, press n, then add the course's key with
   `kp keys add "OpenRouter ai-mba-2027 key"`: kingo-pod asks which
   projects should use it.
4. **Under Ubuntu, for a course with apps:** whether it may install Podman.
   Press Enter for yes, and type your Linux password if Ubuntu asks for it.

kingo-pod then makes your project, the folder for your work. For a course
with apps, it downloads the apps, which takes a while the first time. If
your laptop has too little room for them, it says how much room they need
and downloads nothing. Delete files that you no longer need, and `kpc` gets
the apps at its next start.

**Then start the agent in your course's project** with the line that
kingo-pod shows at the end, such as:

```sh
kpc ~/ai-mba-2027
```

### Without a course

**Add your key** from OpenRouter (see
[Keys and models](#keys-and-models)):

```sh
kp keys add "my own OpenRouter key"
```

**Then type `kpc`.** It opens your playground, `~/projects/kp-playground`.
With a Claude subscription, skip the key and type `kpc`: it asks whether you
want to paste a key or use your subscription (see
[Your Claude subscription](#your-claude-subscription)).

## Start working

**On a Mac,** open the **Terminal** app.

**On Windows,** open **Ubuntu 24.04** from the Start menu.

**For your course, type `kpc` with your course's folder:**

```sh
kpc ~/ai-mba-2027
```

In that folder, `kpc` alone opens it too.

**For your own work, type `kpc` alone.** Outside a project's folder, it
opens the project of your own that you used last, at first your playground,
`~/projects/kp-playground`. It never opens your course there, and it says
which project it opens. If your only key is your course's OpenRouter key,
`kpc` asks once whether your playground may use it: your course's budget
then pays for your own work.

**To open another project**, add its folder, as in
`kpc ~/projects/thesis`.

At every start, kingo-pod first checks your key. For a course's project, it
also starts the course's apps and puts in the course's new files. Then it
saves the project, and the agent starts.

![At every start of an agent, kingo-pod checks your key. In a course's
project, it also starts the course's apps and puts in the course's new
files. Then it saves your project, and the agent
starts.](img/student-start.svg)

**The first time, press Enter** at Claude Code's own questions: it asks you
to pick a look for its text, and whether you trust this folder. **To end a
session** with Claude Code, type `/exit`.

**Start an agent with `kp` and its name:** `kp claude` for Claude Code,
`kp opencode` for OpenCode, `kp codex` for Codex, `kp pi` for pi. Options after the name
change how it starts:

| Option | What it does |
|---|---|
| `--yolo` | the agent acts without asking ("yolo") |
| `--continue` | the agent goes on with your last session in this project |
| `--login` | Claude Code with your Claude login instead of your OpenRouter key, in this project from now on (see [Your Claude subscription](#your-claude-subscription)) |
| `--key <name>` | the agent takes this key, in this project from now on (see [One agent, another key](#one-agent-another-key)) |

**Combine them**, and add a folder if you like:

```sh
kp claude ~/ai-mba-2027 --yolo --continue
```

**The next time, type `kpc`** in the project's folder, or with the
folder, as in `kpc ~/ai-mba-2027`. It starts Claude Code the way you
started it last time in this project, with `--yolo` and `--continue` or
without them, and it says which it takes. `kpo` does the same for
OpenCode, `kpx` for Codex and `kpp` for pi. To start without them again, type
`kp claude` once in that project: `kpc` then starts without them too.

![You choose the options with the long command, such as kp claude --yolo.
kingo-pod keeps them for this project, and the next kpc starts Claude Code
with --yolo again. kp claude without options starts without them, and kpc
then does too. kpo, kpx and kpp do the same for OpenCode, Codex and
pi.](img/student-commands.svg)

The first time you start Codex or pi, kingo-pod downloads it before it
starts (about 115 MB and 56 MB), which takes a minute.

**With `--yolo`, the agent acts without asking.** Without it, Claude Code,
Codex and pi ask you before each command and each change of a file (Codex runs
commands that only read without asking), and OpenCode asks before each
command. With `--yolo`, they do the work and show you what they did. The
sandbox holds either way, and kingo-pod saves your project before each
session, so `kp undo` can bring it back.

**`kpc` keeps `--yolo`.** After one start with it, the agent acts without
asking at every `kpc` in that project, until you type `kp claude` without
it. `kpo`, `kpx` and `kpp` keep it the same way, until `kp opencode`,
`kp codex` or `kp pi` without it.

**On a Mac,** `--yolo` also lets the agent reach every port on your Mac, so
that it can test a web app the way a developer does.

### pi

**pi is a small agent** by Mario Zechner and Earendil, with four tools of
its own: to read, write and change files and to run commands. It has no
questions of its own, so kingo-pod gives it some: before each command and
each change of a file, pi asks you, and you answer **Yes**, **Yes, and do
not ask again in this session** or **No**. With `--yolo`, it asks nothing.
With `-p`, nobody can answer, so pi runs no command and changes no file.

**With an Anthropic key, pi takes Claude Sonnet 5.5.** Type `/model` in pi
to pick Claude Opus 5.5 or Claude Haiku 5.5, or start with another:

```sh
kpp --model claude-opus-5-5
```

**pi loads no extension or package of its own by itself,** only
kingo-pod's: otherwise the agent could put one in pi's folder that runs at
the next start. To load one of yours, name it at the start, as in
`kpp -e my-extension.ts`. It then runs with everything that pi may do in
the sandbox. pi with a subscription, such as ChatGPT's, does not work in
kingo-pod yet.

### What the agent can do, and what it cannot

| The agent can | The agent cannot |
|---|---|
| read and change the files in your project folder | read or change other files on your laptop |
| build and run workflows in n8n and flows in Langflow | make a credential in n8n or delete a workflow |
| build questions and dashboards in Metabase, in its collection **Made by the agents** | open your own questions and dashboards in Metabase |
| use your key to talk to the model | see your key: kingo-pod adds it to each request on the way out |
| read the course's data in the database, and build tables of its own | change the course's data |
| look things up on the web | reach the apps and services of your laptop through the web pages it opens |
| look at the pages it writes, and click through them as a person would | start Podman, or reach the apps' containers |

**On Windows,** all open ports in WSL are accessible to the agent, also
without y, such as the apps of your other courses.

**This table holds while the agent has limited permissions in the apps,**
as it does unless you or your course choose otherwise. To let the agent do in
the apps what you may do there, type this in the project's folder:

```sh
kp projects agent-permissions-in-apps full
```

**With full permissions, the agent can delete what you made in the
apps.** It can then change and delete the course's data, your workflows, your
questions and dashboards, make credentials in n8n, read a mailbox of
your own, and get at the key that Metabase's AI holds. A web page or a file that tricks the agent can make it do all of
that. Save a moment with `kp undo` first, so that you can go back. To take
them back, type `kp projects agent-permissions-in-apps limited`:
kingo-pod takes back the agent's logins with full permissions at the next
start of the apps. You can also choose in `kp projects`: pick the project, then
**Choose what its agents may do in the apps**.

**Give the course only its key from your teacher,**
which has a limit on what it may spend, and never a key of your own that
you use for other things. n8n and Langflow never show the keys stored in
them, but the agent can still get at them. It can build a workflow that
uses a key and shows it in its result or sends it elsewhere. In Langflow,
it can also run code that reads the stored keys. No workflow needs to show
or send a key: one that does is very bad design.

### More folders for the agent

**The agent reads and changes only your project folder.** To give it one
more folder for one session, add `--read` and the folder (it may read the
folder) or `--write` and the folder (it may also change it), for example
`kpc ~/ai-mba-2027 --read ~/Documents/data`.

**Be careful with hidden folders,** whose names begin with a dot, such as
`~/.local/share/tools`. You can give one with `--read`, for example when a
program that the agent needs is in it. Programs also keep their settings and
sometimes your logins in hidden folders, and what the agent reads goes to
your model's provider. kingo-pod says so at the start. A few stay closed in
any case, such as `~/.ssh`, which holds keys.

**Ask before you use `--nono`.** If an agent proposes a line with `--nono`,
ask it whether `--read` and one folder are enough. `--nono` can open much
more, and kingo-pod does not check it.

**To give a folder for good**, run `kp projects`, pick the project, and choose
**Give its agents more folders**.

**On Windows,** the agent can take only folders in Ubuntu, not your Windows
folders (`/mnt/c/…`). To give it a file from Windows, copy the file into
your project folder with File Explorer (see
[Your project in File Explorer](#on-windows-your-project-in-file-explorer)).

### More projects

Each project is a folder of its own, with its own agent sessions and
memory, and with [apps of its own](#apps-in-a-project-of-your-own) if you
want some. **To make one, and to open it:**

```sh
kp projects new ~/projects/thesis
```

```sh
kpc ~/projects/thesis
```

**A project folder must be inside your home folder**, and it must not be
your home folder itself.

**Under Ubuntu,** take a folder in Ubuntu, not a Windows folder (`/mnt/c/…`).

**`kp projects` shows all your projects.** Pick one to open it with Claude Code,
OpenCode, Codex or pi, to show its folder, to pack it into one file, to choose its
keys, or to remove it from the list (its folder and your files stay).

### Right-click on a Mac

On a Mac, kingo-pod can add entries to the menu of a folder in the Finder.
**Right-click a folder**, then **Quick Actions**, then for example
**kingo-pod: Claude Code**. It starts Claude Code in that folder, as `kpc`
does there: the way you started it last time in that project. **kingo-pod:
OpenCode**, **kingo-pod: Codex** and **kingo-pod: pi** do the same for the
other agents. If
the folder is no project yet, kingo-pod asks first whether to make it
one: press y. You choose the entries in `kp setup`.

### A browser for the agent

The agent can drive a browser itself, step by step: open a page, click,
type, read. It is off at first, because its tools take room in every request
to the model, and so cost money.

**To turn it on**, run `kp projects`, pick the project, and choose
**Give its agents a browser**. Or name the project in
one line:

```sh
kp projects browser on ~/ai-mba-2027
```

The same menu entry, or `kp projects browser off` with the project's folder,
takes it away again.

### Slides and documents

The agent can turn the slides and documents it makes into PDF files and
pictures, so that it can check them by eye, and recalculate the formulas of
a workbook it makes. For that it needs LibreOffice, which is off at first.

**To turn it on**, run `kp projects`, pick the project, and choose
**Give its agents LibreOffice**. Or name the project in one line:

```sh
kp projects libreoffice on ~/ai-mba-2027
```

**kingo-pod starts LibreOffice at the next start of the agent**, in a
container of its own, as it runs the apps of a course. The first time it
downloads it, about 390 MB, which take 0.9 GB on the disk. It needs Podman; if Podman is missing,
kingo-pod tells you how to get it, and the agent starts without
LibreOffice. kingo-pod also tells you what your laptop still needs beside
it, here and at each start of the agent until it is there. A course can
turn it on for its project. `kp projects libreoffice off` takes it away
again, and `kp down` stops it with the apps.

#### LibreOffice on a Mac

**Say yes when kingo-pod asks** to install poppler, which makes the pictures
of the pages. It comes from Homebrew, a program that installs others. If your
Mac does not have Homebrew, kingo-pod installs it first, and macOS asks for
your Mac's password.

#### LibreOffice on Windows

**Say yes when kingo-pod asks** to install poppler-utils, gcc and
libc6-dev in Ubuntu, and type your Ubuntu password. Or install them
yourself:

```sh
sudo apt-get install -y poppler-utils gcc libc6-dev
```

### Search your documents

The agent can search your documents, such as papers, minutes or exam
rules. You ask in your own words, also in another language than the
document's, and the agent names the file and the page. This is called RAG
(retrieval-augmented generation): the search finds the passages, and the
agent writes its answer from them.

**Add a folder with documents.** Type this in the folder of your project;
anywhere else, kingo-pod asks which project you mean:

```sh
kp search add ~/papers
```

The agents of this project search the folder from their next start. They may
also open the files in it, but not change them.

**For documents that belong to the project,** `kp search add documents` makes
the folder `documents` in it. Put them there.

**What the search reads:** PDF, Word, PowerPoint, Excel, pictures, web pages,
CSV, Markdown and text, and scans in Korean and English. It reads a new or
changed file by itself; many files or long scans take a while the first
time. It cannot read HWP, nor the old formats `.doc`, `.xls` and `.ppt`: save
such a file as a PDF first.

**Ask with a word on the source**, for example "What happens when I miss the
exam? Search the documents, and name the file and the page." Then look at
that page yourself, because the agent can misread it.

**To see your list, and to change it, run `kp search`.** It shows each folder
and how many documents the search has read there. Pick a folder to take it off
the list; the folder itself stays as it is. `kp status` also says how many
documents the search could not read.

**What the agent finds goes to its model's provider**, as everything it
reads does. The documents and the search itself stay on your laptop.

The search needs Podman, as the apps do, a download of about 1.6 GB (3 GB on
the disk) and up to 4 GB of memory while it reads. `kp down` stops it with the
apps, until the agent starts again. When no project searches a folder any
more, kingo-pod deletes what the search noted of it.

#### A folder that another computer searches

One computer can search a team's folders for everybody, for example an office
PC. Your agent then asks that computer, and you need no Podman and no
download. [The guide to a team's search](TEAM-SEARCH-GUIDE.md) says how to set
it up.

**The person who runs it sends you two things:** the name of the folder, such
as `search.example.org/reports`, and a search key of your own.

**Add the folder.** kingo-pod asks for the key, which stays hidden on the
screen:

```sh
kp search add search.example.org/reports
```

**When the same folder is on your laptop too,** for example over OneDrive,
name both. Your agent can then open the files there, for example a form to
fill in:

```sh
kp search add ~/OneDrive/reports --via search.example.org/reports
```

**`kp search` shows** whether the other computer answers. It may answer only
in the network of your office or university, or over a VPN. When it does not
answer, the agent starts without it and kingo-pod says so.

**The person who runs it can see what your agent asks,** and can take your
key away.

#### A cloud folder on a Mac

**Copy the documents into the folder `documents`** of the project
(`kp search add documents`), because macOS does not let the search on your
laptop open a folder of OneDrive, iCloud Drive, Google Drive or Dropbox. When
a document changes in the cloud, copy it again.

#### Your documents on Windows

**Copy them into the folder `documents`** of the project
(`kp search add documents`), because kingo-pod takes no Windows folder. [Your
project in File Explorer](#on-windows-your-project-in-file-explorer) says how.
A folder that another computer searches needs no copy: add it with the name
that you got for it.

### Python and JavaScript packages

**Ask the agent for the package you need**, for example "use pandas for
this". It installs Python packages with uv and JavaScript packages with
pnpm, which kingo-pod brings, and names them in the project's files:
`pyproject.toml` and `uv.lock`, or `package.json` and `pnpm-lock.yaml`.
These files are in git, so the project installs the same way on another
laptop. A course may bring them already.

**Your projects share one folder of packages**,
`~/.cache/kingo-pod/packages`, so each package downloads only once. `kp
status` shows how large it is, and `kp uninstall` deletes it.

**The sharing has a price.** An agent in one project can change a package
or a Python in that folder, and the change reaches every project that uses
it, your course's project too. The sandbox does not stop this. Keep it in
mind when an agent works with code or files that you do not trust.

## The commands you need

**Type these in a terminal,** not in the agent's window.

**On a Mac,** the terminal is the app **Terminal**.

**On Windows,** the terminal is **Ubuntu 24.04**.

| I want to | Command |
|---|---|
| start Claude Code in a project | `kpc ~/ai-mba-2027`, or `kpc` in the project's folder |
| start another agent | `kpo` for OpenCode, `kpx` for Codex, `kpp` for pi |
| end the session | `/exit`, in Claude Code itself |
| see my projects, open one, or make a new one | `kp projects` |
| open n8n, Langflow or Jupyter, or see my login there | `kp apps` |
| start or stop the apps | `kp up`, `kp down` |
| go back to how my project was before | `kp undo` |
| add, replace or check a key | `kp keys` |
| give the agent one more folder to read, for one session | `kpc ~/ai-mba-2027 --read ~/Documents/data` |
| let the agent search my documents | `kp search` |
| find out what is wrong | `kp status`, and `kp doctor` in detail |
| get the newest version | `kp update` |

**`kp help` lists every command.** To read more about one that begins with
`kp` and a space, put `--help` behind it, such as `kp undo --help`.

## The apps of your course

`kpc` starts the apps of your course before the agent starts. They run on
after the session, until you stop them or turn the laptop off.

```sh
kp apps
```

`kp apps` lists the apps with their addresses and whether they run. Pick an
app with the arrow keys and press Enter. Then you can:

- **Open in the browser:** the app opens in your browser. If its page asks
  for a login, take the one that kingo-pod shows in the terminal: kingo-pod
  made your n8n account for you, and an older account of yours does not
  work here.
- **Show the login:** for n8n, your email and password.
- **Restart** the app.
- **Reset the login,** for n8n, CloudBeaver and Metabase: the app gets a
  new password. Your work in n8n and Metabase stays. **CloudBeaver starts
  anew:** your saved queries and settings in CloudBeaver go, while the data
  in the database stays.

At the end of the list you can **Stop all** or **Start them**.

**On a Mac,** the list also has **Give the apps more memory**. For this,
Podman's machine restarts, and the apps stop for about a minute; kingo-pod
starts them again. LibreOffice, if your agents have it, is back when you
next start an agent. **It stops all your containers in Podman,** also those
that are not kingo-pod's, for example of another course or project of
yours. Those do not start again by themselves. kingo-pod names them before
it asks, and marks No: press y to go on.

The addresses stay the same for the whole course.

**On Windows,** open them in your Windows browser.

| Command | What it does |
|---|---|
| `kp up` | start the apps |
| `kp down` | stop the apps; their data stays |
| `kp logs` | show what the apps wrote last, to find an error |
| `kp mailbox` | set up the mailbox of the course's mail app, if your course has one: one made for the course, or your own |
| `kp hermes` | chat with Hermes, or run another of its commands, if your course has it |

**Only the apps of one course or project run at a time.** Their data stays when you stop them,
when you close the terminal and when you restart the laptop.

**Close the browser tabs of apps that are stopped.** Such a tab keeps trying
to reach its app. In Firefox, the apps that run then wait behind it: a
notebook in Jupyter takes long to load, and Jupyter says "The document is
taking some time to load".

**Put files for the apps into `files-for-apps/`** in your project, such as
a CSV file, a PDF or a database. n8n, Langflow and Jupyter share this folder:
a notebook can read a table that a workflow wrote, and the other way round.
In n8n and Langflow, the folder is called `/files-for-apps`; in a notebook,
it is `../files-for-apps`. **Keep private files out of it:** whatever runs in the apps can read, change and
delete what is in this folder.

**Metabase's AI, Metabot,** answers questions about the course's data in
Metabase. Your course chooses whether it is on. kingo-pod gives it the
course's key when the course says so; otherwise, type a key in Metabase
under Admin, AI. Metabot sends the provider your question, the names of
tables and columns, some of their values, and the rows of the queries it
runs. Ask it only about data that may go there.

**To turn Metabot on or off,** run `kp projects`, pick your course's
project, and choose **Turn on Metabase's AI, Metabot** (or **Turn
off**). Or type this in the project's folder:

```sh
kp projects metabase-ai off
```

Your choice counts over your course's, and it turns Metabase's MCP server
and its Agent API on or off with Metabot. At the next start of the apps,
Metabase restarts for about a minute; your questions and dashboards stay.
If you turn Metabot on and your course has it off, your course's key does
not pay for it: type a key of your own in Metabase under Admin, AI.

**Give kingo-pod your own mailbox only if the agent may read every mail
in it.** When you pick **Your own mailbox** in `kp mailbox`, n8n and
Langflow can read its mails, and so can a workflow or a flow that the
agent builds. If you then turn on **Changes by workflows** or **Drafts by
workflows**, the agent's workflows can also mark, label and archive your
mails, or put drafts into your mailbox; the changes they asked for
before happen then. **Forget the account** in `kp mailbox` deletes the
mails that kingo-pod fetched; what workflows and flows made of them
stays.

### Notebooks in Jupyter

**Open Jupyter with `kp apps`:** pick Jupyter, then **Open in the
browser**. It shows the folder `notebooks/` of your project, which holds
the notebooks of your course and your own. In some courses, Jupyter calls
this folder `work`.

**The agent works in the same notebooks.** Ask it, for example, "In
notebooks/week-3.ipynb, plot the sales by week." It writes the cells and
runs them, and the results are in the notebook.

**A notebook whose kernel is called "Python (packages of this project)"
has the packages of your project,** the same as the agent. Jupyter shows
the kernel's name at the top right of an open notebook. A project of your
own has this Jupyter, and your course may. With it:

- **Ask the agent for a package you need,** for example "add geopandas to
  this project". It puts the package on the project's list and restarts
  the notebook.
- **`%pip install` in a cell works too,** but only for Jupyter: the agent
  does not get the package. Jupyter says so below the cell.
- **A notebook reads your course's data** as
  `../course-material/sales.csv`.
- **The first start takes a while and needs the internet,** because the
  packages come from there. `kp up` says when it gets them.
- **Code in a notebook can read every file in the project,** also a `.env`
  with passwords, and your agent can run code there. Keep passwords out of
  the project's folder.
- **For a PDF of a notebook, print it from the browser.**

When your course brings new notebooks, yours stay as they are:
[New versions](#new-versions) says how.

### Apps in a project of your own

**In a project without a course, you choose the apps yourself,** for example
n8n for your thesis. Go to the project's folder and type:

```sh
kp projects apps
```

**Tick the apps with Space, then press Enter.** The list shows how much room
each app takes on your disk. PostgreSQL, the database, always comes along.
In `kp projects`, the entry **Choose its apps** shows the same list, and so
does `kp up` in a project that has no apps yet.

**Each project has its own data in the apps:** its own workflows, flows,
tables and logins. The rest of this chapter holds for these apps too. Only
Mail needs a course.

**n8n and Langflow get your project's key,** as in a course. Hermes and
Metabase's AI get it only when you say yes. Hermes also works while you are
away, and Metabase keeps the key in its database.

**In Jupyter, your notebooks have the packages of your project;**
[Notebooks in Jupyter](#notebooks-in-jupyter) says how that works. To get
Julia with JuMP and Ipopt instead, type:

```sh
kp projects apps add jupyter:julia
```

**To take an app away, remove its tick.** kingo-pod stops the app and keeps
its data, for when you tick it again. When you take away the last app,
kingo-pod asks whether to delete the data.

**The apps keep their versions until you update them:** when a new kingo-pod
brings newer ones, `kp projects` shows the entry **Update its apps**.
kingo-pod saves your data before the new versions start. n8n and Langflow
cannot go back to older versions.

**When you remove the project from the list, the data in its apps goes too.**
kingo-pod asks you to type the project's name first. Your files stay.

### Hermes, an agent in Telegram

**If your course has Hermes, it runs with the course's apps.** Hermes
Agent, by Nous Research, is an agent of its own: it answers you in
Telegram, and it runs jobs at times you choose, such as every morning at
8:00. It works while the apps of its course run, also with the terminal
closed.

**Make a Telegram bot first.** In Telegram, write to @BotFather, send
`/newbot` and answer its two questions. It gives you your bot's token.
Then write to @userinfobot: it gives you your user ID, a number.

**Then give both to Hermes:**

```sh
kp hermes gateway setup
```

Pick Telegram, and type the token and your user ID. **Name only
yourself:** whoever you name can steer Hermes, and with it your key.

**Restart Hermes:** in `kp apps`, pick Hermes, then Restart. Then write to
your bot in Telegram, and send it `/sethome`: Hermes sends the results of
its jobs to that chat.

**Ask it for a job in plain words,** for example: "Every morning at 8:00,
send me three headlines about AI." Hermes takes the time of your laptop.
`kp hermes cron list` shows its jobs.

**Chat with Hermes in the terminal too:**

```sh
kp hermes
```

Every word after `kp hermes` goes to Hermes itself, so
[Hermes' own guide](https://hermes-agent.nousresearch.com/) holds for the
rest: where it writes `hermes`, type `kp hermes`.

**Hermes keeps its files in `~/hermes/` and your course's name,** such as
`~/hermes/ai-mba-2027`. Inside Hermes, this folder is
`/opt/data/workspace`. The agents of your projects cannot see it.

**Hermes uses your project's key for the model,** as n8n does: as a rule,
the course's key. It takes the model your course names, else kingo-pod's
own. `kp hermes model` picks another. kingo-pod sets its own again only
when the key or the course's model changes. When your project no longer
has a key for Hermes, `kp up` takes the key out of Hermes.

**Hermes works only while your laptop is awake and the apps of its course
run.** A job at 8:00 runs only if your laptop is on and awake at 8:00.
`kp down` stops Hermes, and so do the apps of another course. After a
restart of the laptop, `kpc` or `kp up` in the course's project starts it
again.

**On Windows,** keep an Ubuntu window open while Hermes should work:
without one, Windows may stop Ubuntu, and Hermes with it.

**Know what Hermes can do:**

- **It holds your key as plain text,** in its own storage in Podman, and
  your bot's token too.
- **It runs commands and reaches the internet.** It cannot reach your
  other files or your projects. A web page or a message can trick it into
  sending your key somewhere, or into doing what you did not ask. Keep
  other secrets away from it.
- **On a Mac, it also reaches the apps of your course,** and every other
  port on your Mac, such as Ollama's. Langflow asks it for no login, so a
  web page or a message that tricks Hermes can make Langflow run code.
  That code can read the keys in Langflow, and the mails of your course's
  mail app if it has one, and it can read, change and delete what is in
  your project's `files-for-apps/`. Hermes can also start your workflows
  in n8n that wait for a webhook. kingo-pod does not block this yet.
- **Its web search sends what it searches to other companies,** such as
  Exa and Firecrawl.

**On a Mac,** Touch ID does not guard the key that Hermes holds.

## Your project folder

![Your project folder: your own files, the team folders and kingo-saved/ are
yours; course-material/ and the from-kingo-pod/ folders are the course's;
ai-memory/ and ai-sessions/ are the agent's; files-for-apps/ is shared with
n8n and Langflow.](img/student-project-folder.svg)

| Folder | What it holds |
|---|---|
| your own files | your work. kingo-pod keeps them in git, with a commit before and after each session |
| `course-material/` | what your course brings: workbooks, data, slides. It is read only: copy a file to another folder before you change it |
| `notebooks/` | your notebooks in Jupyter, and those your course brings. You can change them all |
| `files-for-apps/` | files that n8n, Langflow and Jupyter can read and write |
| `ai-briefing/` | what the agent reads at each start. `from-kingo-pod/` is the course's, and kingo-pod replaces it with each new version. Put your team's own briefing into `team/` |
| `ai-skills/` | skills for the agent: `from-kingo-pod/` from the course, `team/` your own |
| `ai-memory/` | what the agent keeps from session to session, such as its notes for the next session |
| `ai-sessions/` | the conversations with the agent |

**git keeps your files on this laptop only, not on GitHub.** kingo-pod
uploads nothing there. If you need your project on GitHub, for your team or
as a copy in another place, set this up yourself. Make the repository
private: the notebooks your course brings are in it too.

### On Windows: your project in File Explorer

Your project lives in Ubuntu. **To see it in File Explorer**, run
`kp projects`, pick the project and choose **Show the folder**. Or open
it with this line:

```sh
cd ~/ai-mba-2027 && explorer.exe .
```

**Drag files** from your Windows folders into it, and out of it.

## When something breaks

**Bring it back with `kp undo`.** kingo-pod saves your project before each
session: your files, and in a project with apps, n8n's workflows and
Langflow's flows. Outside a project's folder, `kp undo` first asks which
project, when you have two or more. Then it shows these moments, the newest first, with the
reason for each. Pick one, then what should go back: everything, your files
only, n8n only, Langflow only, or one workflow, flow or file. kingo-pod
saves how it is now first, so you can undo an undo too. **+ Save this
moment** saves how it is now, before you try something risky. The entry
**the beginning** starts n8n, Langflow or the course's data anew, as at the
start of the course.

**`kp undo` is still a beta: it has had little testing so far.** Before you
undo something that matters, copy the files you need to keep somewhere
else, and check what comes back.

**If the data of n8n was deleted since that moment**, only your workflows
come back. Make your credentials in n8n again. The data tables and the past
runs from that moment are gone. Langflow's flows come back, but you make
your own global variables again.

![kingo-pod saves your project before each session and before an update, and
when you save a moment yourself. kp undo takes you back to one of them, with
everything or a part, and saves how it is now first.](img/student-undo.svg)

These commands find out what is wrong:

| Command | What it does |
|---|---|
| `kp status` | is everything ready? It names what needs you, each with the command to run |
| `kp doctor` | checks everything in detail and says what to do |
| `kp status --all` | adds the technical details for your teacher, without your keys |

**If you are stuck**, run `kp status --all` and send what it shows to your
teacher.

| What you see | What to do |
|---|---|
| `command not found: kpc` or `kp` | Open a new terminal window. Only a new window knows kingo-pod's commands. |
| **On Windows:** `kpc` or `kp` "is not recognized" | That window is Windows' own (PowerShell or Command Prompt), not Ubuntu. Open **Ubuntu 24.04** from the Start menu and type it there. |
| **On a Mac:** the apps need Podman, which is not on this laptop | Install Podman (see [On a Mac](#on-a-mac-podman-once)), then run `kp up`. |
| **Under Ubuntu:** the apps need Podman, which is not on this laptop | `kp up` offers to install it: press Enter for yes. Then run `kp up`. |
| **On Windows:** kingo-pod installed Podman, but the apps need a newer one | Your Ubuntu is older than 24.04. Install Ubuntu 24.04 (see [On Windows](#on-windows-ubuntu-once)), open **Ubuntu 24.04** from the Start menu, and paste kingo-pod's line there. Then paste the line for your course into a new Ubuntu window. |
| A port is taken by another program on this laptop | Stop that program, for example your own n8n or Langflow, then run `kp up`. |
| **On Windows:** WSL does not turn on (for example "Virtual Machine Platform" or 0x80370102) | [Microsoft's page for WSL's problems](https://learn.microsoft.com/en-us/windows/wsl/troubleshooting#installation-issues) says what to do. Then run the PowerShell line again. |
| **On Windows:** a folder is "a Windows folder" | Take a folder in Ubuntu, such as `~/projects/thesis`. |
| **On a Mac:** the agent says "Operation not permitted" for a program that works in your own terminal, such as `ffmpeg` | The program is in a folder that the sandbox blocks, as it does most of your home folder. Install it with Homebrew, in your own terminal: `brew install ffmpeg`. Or open its folder to the agent, for this session: `kpc --read` and the folder. |
| **On Windows:** the agent says "Permission denied" for a program that works in your own terminal, such as `ffmpeg` | The program is in a folder that the sandbox blocks, as it does most of your home folder. Install it for all of Ubuntu, in your own terminal: `sudo apt install ffmpeg`. Or open its folder to the agent, for this session: `kpc --read` and the folder. |
| kingo-pod says your course needs a program that this laptop does not have, such as `ffmpeg` | Start `kpc` in the course's project and answer the question with **Yes**. kingo-pod installs the program, and you type your laptop's password if it asks. With **No**, kpc starts without it and asks again next time. |
| **On a Mac:** kingo-pod could not install Homebrew | Homebrew needs macOS 15 or newer, a Mac with Apple's chip, and the password of an administrator of the Mac. With an older macOS, update it first. Then start `kpc` again. |
| Your key stopped working | Run `kp keys`, pick the key and choose **Replace it**. |
| kingo-pod says nothing answers at `http://localhost:11434` (or another port) | Start Ollama, or the model server at that port, then the agent again. |
| The apps are slow | Close the programs and browser tabs you do not need. Stop the apps with `kp down` while you do not use them. |
| **On a Mac:** the apps are still slow | `kp apps` → **Give the apps more memory** gives them more, if your Mac has it (read [the warning](#the-apps-of-your-course) first). |

## New versions

```sh
kp update
```

**Run `kp update` when your teacher says so.** It gets the newest versions
of kingo-pod, of the agents and of your course.

**New files of your course come by themselves:** at each start of `kpc`,
kingo-pod asks whether there is a new version, puts in the new files, and
shows what is new. If you changed a file of the course, kingo-pod keeps your
version in the folder `kingo-saved/` of your project. A new version that
brings new apps waits for `kp update`, which saves your project first.

**Your notebooks stay as they are.** If you changed or ran a notebook of
the course, the new one comes beside it in `notebooks/`, for example as
`week-3 (course v1.1.0).ipynb`. To start a notebook from the beginning,
give yours another name: the next `kpc` brings the course's again. After a
`kp undo` to a moment before a new version, the next `kpc` brings that
version's notebooks again.

**Old versions of the apps go by themselves.** Once the apps run in their
new versions, kingo-pod deletes the old ones from Podman and says so. It
deletes only what kingo-pod downloaded itself and no course or project on
your laptop needs. Your data in the apps stays.

## Keys and models

```sh
kp keys
```

`kp keys` shows your keys, never their secret. Pick one to check it (and
see how much it may still spend), to replace it or to remove it.
**+ Add a key** adds one. kingo-pod checks each new key with its provider
first.

**Encrypt your disk:** if it is not encrypted, anyone who has your laptop
can read your keys. kingo-pod says so when you add a key, and `kp doctor`
says it too.

**On a Mac,** turn on FileVault.

**On Windows,** turn on Device encryption (Settings → Privacy & security →
Device encryption); on Windows Pro, BitLocker does the same. kingo-pod looks
at the Windows drive that holds Ubuntu, usually C:.

In the course, Claude Code, OpenCode, Codex and pi use the course's model, and
your **course's key** pays. Your teacher gives you this key, with a limit
on what it may spend, and kingo-pod names it after its provider and the
course, such as `OpenRouter ai-mba-2027 key` or `KT ai-mba-2027 key`. The
model is **GLM 5.3 Flash**, unless your teacher chose another one. Your
course's key always takes the course's model. If its provider does not
offer what an agent needs, that agent does not start with the key, and
kingo-pod names the agents that work with it.

**A long session costs more.** At each step, the agent sends the whole
session so far to the model, and your key pays for all of it. So start a
new session for a new task, or type `/compact`: the agent then sums up the
session so far and goes on with the short version.

**To choose another model**, use an OpenRouter key of your own. Copy the
model's ID from <https://openrouter.ai/models>, such as
`anthropic/claude-sonnet-5.5`.

**Give your key of your own the model** if you have one already, such as
the one you added without a course:
`kp keys model "my own OpenRouter key" anthropic/claude-sonnet-5.5`. Or run
`kp keys`, pick the key and choose **Choose its model**.

**Else add the key with the model:**

```sh
kp keys add "my own OpenRouter key" --model anthropic/claude-sonnet-5.5
```

**You can also give a preset.** A preset is a setting with a name in an
OpenRouter account, which says which model answers. You make one on
<https://openrouter.ai/settings/presets>, and its name begins with
`@preset/`: `kp keys model "my own OpenRouter key" @preset/my-class`.
The key must come from the account or the organization that keeps the
preset. kingo-pod tries the preset once before it takes it, which costs a
little. It says which model answered, and `kp keys` shows that model beside
the preset. The preset may take another model later:
<https://openrouter.ai/activity> shows the model of each request.

kingo-pod checks that the agents can work with the model, and asks which of
your projects should use the new key. For the course's project, run
`kp projects`, pick it and choose **Choose its keys**.

`kp keys` shows each key's model. Your key pays for the model, and a large
model costs more for each question. kingo-pod tells you when the providers
of a model may keep what your agent sends. A key of your own without a
model takes the course's model in the course's project, and GLM 5.3 Flash
elsewhere. If the course's model is a preset, your own key takes GLM 5.3
Flash there too, since only the course's keys can use the preset.

**To make the agents sum up a long session sooner**, so that it costs less,
add `--context` with a number of tokens (100000 or more), such as
`kp keys model "my own OpenRouter key" z-ai/glm-5.3-flash --context 200000`.
`--context` goes with a model's ID, so the key then takes this model in
every project, also in the course's.

For Claude's models, there are two ways: your Claude subscription, for
Claude Code, and a key for Anthropic's API, for Claude Code and pi.
OpenCode and Codex stay with your course's key. For another provider, see
[A key of another provider](#a-key-of-another-provider), and for a model
on your laptop, [A model on your laptop](#a-model-on-your-laptop).

### Your Claude subscription

**With Claude Pro or Max**, Claude Code can use your subscription, with
Anthropic's models, and your subscription pays.

```sh
kp claude --login
```

**The first time, log in** when Claude Code asks. Your browser opens: log
in to Claude and allow the access. If no browser opens, copy the long address
that Claude Code shows into your browser. If the page then shows a code,
copy it, paste it into the window where Claude Code runs and press Enter.
**The next time, type `kpc`:** it takes your login in this project by
itself, and so does `kp claude`.

- The model is one of Anthropic's. Type `/model` in Claude Code to pick
  another one.
- Your login stays outside the sandbox. Claude Code works with a
  placeholder that is of no use outside the sandbox.
- **Your other projects keep their keys.** `kp claude --login` in another
  project starts without a new login. Claude Code can use your login in
  several projects at the same time.
- **To go back** to the course's model, start with `--key` and your
  course's key, such as `kp claude --key "OpenRouter ai-mba-2027 key"`. Both ways
  stay set up, side by side.
- Your apps still use your course's key.
- **To log out**, run `kp login logout`: kingo-pod then forgets your login
  in all your projects, and `kpc` takes your keys again. An open session
  loses the login within a minute. `kp login` shows whether this laptop
  has your login.
- **Claude Code's own `/logout` does not log you out of kingo-pod.** At the
  next start, `kpc` gives the project your login again, or Claude Code
  asks you to log in. A new login then counts for all your projects.

### An API key from Anthropic

With a key for Anthropic's API, Claude Code and pi use Anthropic's models,
and the key pays.

1. **Make the key** on <https://platform.claude.com>, under **API keys**.
2. **Add it to kingo-pod**, with a short name such as `claude`. kingo-pod asks
   you to paste the key:

   ```sh
   kp keys add claude
   ```

   kingo-pod says that Anthropic keeps what your agent sends with this key
   for up to 30 days.
3. **Give the key to your project:** if you have another key, such as
   your course's, kingo-pod asks which of your projects should use the
   new one. Tick yours. If the project has your course's key too,
   kingo-pod asks which kind the agents should use: choose
   **Anthropic's**.
4. **Start Claude Code** with `kpc`, or pi with `kpp`. Type `/model` to
   pick another of Anthropic's models.

**To go back to the course's model**, run `kp projects`, pick the project
and choose **Choose its keys**. Pick your course's key there. Your apps
keep your course's key either way.

### A key of another provider

**First look in the provider's docs** for the address of its API, such as
`https://api.example.com/v1`. This works for a provider such as DeepSeek,
or for your school's or your company's own server that has a name on the
internet, also when only its VPN leads there.

1. **Add the key** with a short name and that address, here with a made-up
   one. kingo-pod asks you to paste the key:

   ```sh
   kp keys add school --address https://api.example.com/v1
   ```

2. **Pick the model** if kingo-pod shows you a list: it asks the provider
   which models it has, and takes the only one by itself. It asks you what
   the list does not say, such as how many tokens the model holds.
3. **Read which agents can use the key.** Each agent speaks one API:
   Anthropic's Messages API (`kpc`), OpenAI's Chat Completions API (`kpo`)
   or OpenAI's Responses API (`kpx`). pi (`kpp`) speaks the Chat Completions
   API, or the Messages API where a provider offers no other. kingo-pod
   looks at the provider's server which of them are there. Then it asks the
   model to use a tool once, as the agents do all the time. This costs a few
   hundred tokens.
4. **Give the key to your project:** if you have another key,
   kingo-pod asks which of your projects should use the new one. Tick
   yours. If the project has another key for the agents too, kingo-pod
   asks which kind they should use. Later, `kp projects` changes it:
   pick the project and choose **Choose its keys**.

**To choose another model** of the provider, run `kp keys model school`,
with your key's name. kingo-pod shows the models that are there now. When
the provider takes your model away, kingo-pod says so at the agent's next
start.

**To change how much the model thinks in Claude Code,** type `/effort`
there. It counts for this session. With such a key, and with a model on your
laptop, each session starts at `medium`: some models do not take Claude
Code's usual level `high` and answer with the error 400.

**To see the key's model and the provider's server,** run `kp keys`. If
the provider offers OpenAI's Chat Completions API or Anthropic's Messages
API, n8n gets the key too, at that address. `kp keys add --help` shows how
to give all of it in one line.

**For a model on your laptop,** see
[A model on your laptop](#a-model-on-your-laptop). A server that has only a
number or a name of the local network, such as `192.168.0.10` or
`gpu.local`, does not work with kingo-pod: a way there would open what runs
there to the agents.

**If the agents cannot work with a provider,** see
[When something breaks](#when-something-breaks). kingo-pod's tests use a
made-up provider. Of the real ones, it has been tried with OpenRouter,
Anthropic and one school's own server so far.

### A model on your laptop

**A model on your laptop needs no key and costs nothing,** and what your
agent sends stays on your laptop. kingo-pod works with Ollama, and with
another model server on your laptop, such as LM Studio or llama.cpp. A
model that fits on a laptop is much smaller than your course's model: it
makes more mistakes, and it may be slow.

**Pick a model that can use tools,** as the agents need them.

**Let Ollama hold 64000 tokens or more.** It often holds far fewer at
first, too few for an agent.

#### Ollama on a Mac

1. **Download Ollama** from <https://ollama.com/download>, move it to your
   Applications folder and open it. If it asks to install its command
   line tool, say yes: the next steps need it.
2. **Set its context:** in Ollama's **Settings**, set **Context length**
   to 64k. Leave **Expose Ollama to the network** off, so that nobody else
   on your network reaches it.

#### Ollama on Windows

**Install Ollama in Ubuntu,** not in Windows: kingo-pod reaches a model
server in Windows only when WSL mirrors Windows' network, which it does
not at first. Paste this line into Ubuntu:

```sh
sudo apt-get update && sudo apt-get install -y zstd && curl -fsSL https://ollama.com/install.sh | sh
```

**Set its context** to 65536 tokens with this line, which starts Ollama
again:

```sh
sudo mkdir -p /etc/systemd/system/ollama.service.d && printf '[Service]\nEnvironment="OLLAMA_CONTEXT_LENGTH=65536"\n' | sudo tee /etc/systemd/system/ollama.service.d/context.conf && sudo systemctl daemon-reload && sudo systemctl restart ollama
```

#### Add the model to kingo-pod

**Ollama must run** while you add the model and while the agent works.

1. **Get the model** in the terminal. `qwen3.5:2b` runs on most laptops
   but makes many mistakes; on a laptop with much memory, `qwen3.5:9b`
   makes fewer.

   ```sh
   ollama pull qwen3.5:2b
   ```

2. **Add it to kingo-pod** with a short name, such as `ollama`:

   ```sh
   kp keys add ollama
   ```

3. **Press Enter alone** where kingo-pod asks for the key, and Enter again
   for Ollama's address. Then pick the model, and press Enter for 65536
   tokens.
4. **Give the model to your project:** if you have a key already,
   kingo-pod asks which of your projects should use the model. Tick
   yours. If the project has another key for the agents too, such as
   your course's key, kingo-pod asks which the agents should use: pick
   the model. Later, `kp projects` changes it: pick the project and
   choose **Choose its keys**.
5. **Start the agent** with `kpc`, `kpo`, `kpx` or `kpp`.

**For another model server,** type the address it shows, such as
`http://localhost:1234`, where kingo-pod asks for Ollama's. kingo-pod then
finds out which APIs it offers, or asks you. Set the server to hold the tokens too:
kingo-pod cannot set it there.

**The same in one line:**
`kp keys add ollama --address http://localhost:11434 --model qwen3.5:2b --context 65536`.

**What the agent can do with it.** The agent reaches the model server at
its port, and can do everything that the server's API does, without a
login. In Ollama, it can download models, often many GB, delete them or
make new ones. If your Ollama is signed in at ollama.com, the agent can
also use Ollama's cloud models: what it sends then goes to the internet,
through your account. kingo-pod warns you when the model you pick is one
of them. Whatever program listens at that port, the agent reaches it:
before each start, kingo-pod checks only that a model server answers
there.

**Your apps keep your course's key:** n8n and Langflow do not use a model
on your laptop.

**kingo-pod's tests** run all three agents with Ollama and `qwen3.5:2b`.
It has not been tried with LM Studio or llama.cpp yet.

### One agent, another key

**To let one agent use another key in a project**, start it with `--key`
and the key's name:

```sh
kp claude --key ollama
```

kingo-pod keeps this for Claude Code in this project, so the next `kpc`
takes the key too. OpenCode, Codex, pi and your apps keep the project's key.
`--key` works for each agent, such as `kp codex --key ollama`. If the
agent cannot work with the key, it does not
start, and kingo-pod names the agents that can. `kp projects` shows your
choice, such as `kpc: ollama`.

**To go back**, start with `--key` and the project's key, such as
`kp claude --key "OpenRouter ai-mba-2027 key"`. Or run `kp projects`, pick the
project and choose **Choose its keys**, which sets the keys for all the
agents at once.

### Touch ID for your keys (on a Mac)

On a Mac with macOS 14 or newer, Touch ID can guard your keys. Then
kingo-pod asks for your finger (or your Mac's password) once at each start
of an agent. It is off at first. **To turn it on**, run `kp setup` and tick
the line about Touch ID. Or turn it on in one line, which asks nothing else and
changes nothing else:

```sh
kp setup --touch-id on
```

`kp setup --touch-id off` turns it off again.

## Hand in and share

`kp projects` → your project → **Pack into one file** puts your project into
one zip file in your Downloads folder: your files, n8n's workflows and
Langflow's flows. kingo-pod names the file when it is done.
Hand it in, share it with your team, or take it to a new laptop. kingo-pod
packs nothing if one of your keys is in it.

**On Windows,** the file goes into your Windows Downloads folder, where File
Explorer shows it. In Ubuntu, that folder is
`/mnt/c/Users/<your Windows name>/Downloads`.

**Load a packed file** (in the same menu) lists the packed files of your
course in your Downloads folder, the newest first. Pick the file. For a file
somewhere else, pick **Another file …** and type where it is. kingo-pod
saves the project first, so `kp undo` brings it back. A file of yours that
differs from the packed one goes to the folder `kingo-saved/` in your
project.

**On Windows,** the list has the files of both Downloads folders, Windows'
and Ubuntu's, so a file from your teammate that you downloaded in Windows is
in it.

The same in one line: pack with `kp projects pack ~/ai-mba-2027`, and load
with `kp projects load`, then the file and the project's folder, for example
`kp projects load ~/Downloads/<the file>.zip ~/ai-mba-2027`.

## Uninstall kingo-pod

```sh
kp uninstall
```

`kp uninstall` removes kingo-pod, its sandbox, the Claude Code,
OpenCode, Codex and pi that it got, and its lines in your terminal. It stops the
apps. **Your projects stay.** Then it asks whether to
delete your keys and kingo-pod's data too. The data in the apps (your
workflows, flows and the course's database) goes only when you type the
course's name. Otherwise it stays in Podman, in case you install kingo-pod
again. Old versions of the apps go too. If you delete kingo-pod's
data too, the downloaded apps go as well, except those of a course whose
data you keep. Hermes' folder in `~/hermes` stays.

**Pack the workflows and flows of your own projects first,** with `kp
projects pack`, if you delete kingo-pod's data too. A new kingo-pod cannot
open the data in the apps of your own projects again, even if you keep it.

**On a Mac,** it also removes its right-click entries.
