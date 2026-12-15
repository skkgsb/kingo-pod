# kingo-pod: quickstart for students

Three steps take you to your first session with the agent. The
[guide for students](STUDENT-GUIDE.md) has each step in detail, and what
to do when something breaks.

![You install kingo-pod with one line, the same for everyone, then your
course with the line from your teacher; then kpc with your course's folder
starts the agent.](img/student-install.svg)

### Before you start

**You need** 8 GB of memory and good internet, once. Install at home, not
on the classroom Wi-Fi.

**On a Mac,** a course with apps, such as n8n, needs Podman first. Your
teacher tells you whether your course has apps. Install Podman as
[the guide](STUDENT-GUIDE.md#on-a-mac-podman-once) says.

**On Windows,** you turn on Ubuntu first, as below.

#### On Windows: turn on Ubuntu

**Open PowerShell** from the Start menu, paste this line and press Enter:

```powershell
wsl --install -d Ubuntu-24.04
```

**Restart** if Windows asks you to, then **choose a user name and a
password** for Ubuntu. You do not see the password as you type it, not
even as stars. [The guide](STUDENT-GUIDE.md#on-windows-ubuntu-once)
has the details.

### 1. Install kingo-pod

**On a Mac,** open the Terminal app.

**On Windows,** open Ubuntu 24.04 from the Start menu. Right-click pastes
there.

**Paste this line** and press Enter. Never put `sudo` in front of it.

```sh
curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
```

**Press Enter at each question:** Enter takes what kingo-pod marks.

**Under Ubuntu,** type your Linux password when Ubuntu asks for it.

**Then open a new terminal window.** Only a new window knows kingo-pod's
commands.

### 2. Install your course

**Paste the line from your teacher** and press Enter. It looks like
`kp install https://…/<course>.kp`.

**Compare the fingerprint** if your teacher shared one. If the two differ,
press n and tell your teacher.

**Press Enter** for the course's folder, and **paste your course's key**
when kingo-pod asks for it. You see stars or dots in place of the key.

**If kingo-pod asks whether to use a key you added before,** press Enter
only if it is your teacher's key for this course. For a key of your own,
press n: [the guide](STUDENT-GUIDE.md#your-course) says how to add the
course's key then.

**Under Ubuntu,** a course with apps asks whether kingo-pod may install
Podman. Press Enter, and type your Linux password if Ubuntu asks for it.

**Without a course,** add your own key from OpenRouter instead:

```sh
kp keys add "my own OpenRouter key"
```

### 3. Start the agent

**Type `kpc` with your course's folder,** as kingo-pod shows at the end:

```sh
kpc ~/ai-mba-2027
```

Without a course, `kpc` alone opens your playground,
`~/projects/kp-playground`.

**The first time, press Enter** at Claude Code's two questions. **Type
`/exit`** to end the session. **The next time, type `kpc`** in the same
way.

### If something is wrong

| Command | What it does |
|---|---|
| `kp status` | names what needs you, with the command to run |
| `kp undo` | brings your project back to before a session (a beta) |
| `kp help` | lists every command |

**Still stuck? Send your teacher** what `kp status --all` shows. It holds no
keys.
