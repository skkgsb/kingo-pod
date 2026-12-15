# kingo-pod: quickstart for teachers

Six steps take you to a course that your students can install. The
[guide for teachers](TEACHER-GUIDE.md) has each step in detail.

### 1. Install kingo-pod

**Install kingo-pod** as your students do. On a Mac, paste this line into
the Terminal. On Windows, set up Ubuntu first, as
[the quickstart for students](STUDENT-QUICKSTART.md#on-windows-turn-on-ubuntu)
shows, and paste the line into Ubuntu.

```sh
curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
```

**Then open a new terminal window.** Only a new window knows kingo-pod's
commands.

### 2. Make a course

```sh
kp course new ~/courses/ai-mba-2027
```

**Put the program and the year in the course's name,** as in
`ai-mba-2027`: a student's kingo-pod keeps one course per name. kingo-pod
also makes your signing key.

### 3. Fill the course folder

**Put what your students read and use into `course-material/`:**
workbooks, data, slides. **Put what the agent should know into
`ai-briefing/`:** the goal of the course and your rules for the AI. Keep it
short: the agent reads all of it in each session.

**Open `kingo-pod-course.toml`** and set the title. Its notes explain each
line, including the keys and the apps.

### 4. Make the keys

**Make one OpenRouter key per student** in the OpenRouter account that pays
for the course, each with a small credit limit, and turn on zero data
retention there. [Keys and the model](TEACHER-GUIDE.md#keys-and-the-model)
says how.

### 5. Look at it, then build it

**See the course as your students will:**

```sh
kp course preview ~/courses/ai-mba-2027
```

Then `kpc ~/kingo-pod-preview/ai-mba-2027` opens it.

**Build the course package:**

```sh
kp course build ~/courses/ai-mba-2027
```

It writes `ai-mba-2027.kp` into the course folder and shows your
fingerprint.

### 6. Publish it, and give your students the line

**Put `ai-mba-2027.kp` at an https address,** for example as a file of a
GitHub release ([Build and publish](TEACHER-GUIDE.md#build-and-publish) has
the steps). Your students' line names the file itself:

```sh
kp install https://github.com/<you>/<repository>/releases/latest/download/ai-mba-2027.kp
```

**Send your students this line and the quickstart for students,**
<https://skkgsb.github.io/kingo-pod/student-quickstart/>. **Share your
fingerprint** on your course page or your first slide, so that they can
compare it.
