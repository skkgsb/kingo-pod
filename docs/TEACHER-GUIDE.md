# kingo-pod: the guide for teachers

A course for kingo-pod is a folder on your laptop. You fill it with your
material, with what Claude Code should know about the course, and with the
apps the course needs. Then you build it into one signed file, the course
package, and put that file on the web. Your students install kingo-pod
with one line, then your course with another, and each of them gets the
same setup.

**For the steps to your first course on one page,** open
[the quickstart for teachers](TEACHER-QUICKSTART.md).

![Your course folder becomes one signed file, ai-mba-2027.kp, which kp
course build makes; you put it on the web, on your website or in a GitHub
release, and your students install it with kp install and its
address.](img/teacher-overview.svg)

> **Jump to:** [Before you start](#before-you-start) ·
> [Make a course](#make-a-course) ·
> [Fill the course folder](#fill-the-course-folder) ·
> [Keys and the model](#keys-and-the-model) · [Apps](#apps) ·
> [A course with Python notebooks](#a-course-with-python-notebooks) ·
> [Programs on your students' laptops](#programs-on-your-students-laptops) ·
> [Commands for your students](#commands-for-your-students) ·
> [See the course as your students will](#see-the-course-as-your-students-will) ·
> [Build and publish](#build-and-publish) ·
> [Your students install the course](#your-students-install-the-course) ·
> [A new version](#a-new-version) · [Your signing key](#your-signing-key) ·
> [A password for the course](#a-password-for-the-course) ·
> [When a student is stuck](#when-a-student-is-stuck)

## Before you start

**Install kingo-pod** as your students do. On a Mac, paste this line into
the Terminal. On Windows, set up Ubuntu first, as
[the guide for students](STUDENT-GUIDE.md#before-you-start) shows, and paste
the line into Ubuntu.

```sh
curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
```

kingo-pod asks only about your laptop. **Then open a new terminal
window:** only a new one knows kingo-pod's commands.

## Make a course

**Make a course** with one line:

```sh
kp course new ~/courses/ai-mba-2027
```

**Put the program and the year in the course's name**, as in
`ai-mba-2027`: the name of the folder is the name of the course, and a
student's kingo-pod keeps one course per name. The name has 2 to 28
characters: a to z, 0 to 9 and -. It starts with a letter, does not end in
`-preview`, and is not the name of one of kp's commands, such as `status`.

`kp course new` makes the folder with an example in each part, and your
signing key. It also writes `HOW-TEACHERS-PUBLISH-THIS-COURSE.html` into the
folder: the steps of this guide from building to publishing, with pictures.
Your students never get that page.

## Fill the course folder

**Put your material into these places** of the course folder. The notes in
`kingo-pod-course.toml` explain each of its lines.

| In the course folder | What you put there | What your students get |
|---|---|---|
| `kingo-pod-course.toml` | the title, the version, one sentence on what changed, the keys, the apps and the programs your course needs | the title at the install and in `kp status`; the sentence when a new version arrives |
| `course-material/` | what your students read and use: workbooks, data, slides | the folder `course-material/` in their project, with its files read only. Claude Code reads them. |
| `ai-briefing/` | what Claude Code should know: the goal of the course, the tools the class uses, your rules for the AI | `ai-briefing/from-kingo-pod/`, which Claude Code reads at the start of each session |
| `ai-skills/` | skills: one folder per task, each with a `SKILL.md` that says how to do the task, step by step | `ai-skills/from-kingo-pod/` |
| `notebooks/` | notebooks for Jupyter, if the course has it | the folder `notebooks/` in their project, which Jupyter opens. The notebooks are theirs to run and change. |

**Keep `ai-briefing/` short,** because Claude Code reads all of it in each
session; put the rest into `course-material/`. `kp course build` warns
you when `ai-briefing/` grows large.

**Give the agents LibreOffice** when your students have them make slides,
documents or workbooks. The agents then turn them into PDF files and
pictures, to check them by eye, and recalculate the formulas of a workbook.
Add these two lines to `kingo-pod-course.toml`:

```toml
[agents]
libreoffice = true
```

LibreOffice then runs on each student's laptop in a container of its own,
beside the course's apps and outside the agents' sandbox. It needs Podman,
as the apps do, and the first time a download of about 390 MB (0.9 GB on
the disk). Each student's kingo-pod names what else the laptop needs for
it. [The notes on
the sandbox](sandbox.md) say what the container can reach. Without the two
lines, a student can turn it on with `kp projects libreoffice on`.

**Let the agents search documents** when your students work with many
papers or long texts. Add this line under `[agents]`:

```toml
search = true
```

The agents then search the folder `documents` in each student's project, and
the folders a student adds, and they name the file and the page. [Search your
documents](STUDENT-GUIDE.md#search-your-documents) in the students' guide
says what the search reads and what it needs on the laptop.

**Give the agents full permissions in the apps** only when a session
needs it, such as an agent that cleans the course's data or rebuilds a
student's dashboard. Without it, the agents read the course's data and build
their own tables, workflows, questions and dashboards, but change and
delete nothing of the student's. Add this line under `[agents]`:

```toml
permissions-in-apps = "full"
```

The agents may then do in the apps what the student may: change and
delete the course's data, workflows, questions and dashboards, make
credentials in n8n, and read a mailbox of the student's own. A student can
choose either for a project with `kp projects agent-permissions-in-apps`; what
the student chooses counts over your line.

**Give the course its packages** when your students work with Python or
JavaScript. Make them in the course folder with uv and pnpm 12, the
versions of the agents: `uv init --bare`, then `uv add pandas`, writes
`pyproject.toml` and `uv.lock`, and `pnpm add chart.js` writes
`package.json` and `pnpm-lock.yaml`. `kp course build`
takes these files and `pnpm-workspace.yaml` from the top of the course
folder. kingo-pod puts them at the top of each student's project, in git and
writable, where the agents' uv and pnpm find them. A new version of the
course that changes one of them replaces it; a copy that the student
changed goes to `kingo-saved/` first. `.venv/` and `node_modules/` stay out of the package.

**Give the course its notebooks** when it has Jupyter (see [Apps](#apps)):
make the folder `notebooks/` in the course folder and put them there. With
the variant `project-packages`, a notebook reads your data as
`../course-material/sales.csv`. Without the variant, Jupyter does not see
`course-material/`, so put the data into `notebooks/` too, for example into
`notebooks/data/`.
[A course with Python notebooks](#a-course-with-python-notebooks) has the
steps for such a course in order. Keep the folder small, because kingo-pod saves this folder with
the student's work, in git and in each backup for `kp undo`, which can be
more than 20. It leaves out a file over 50 MB, and saves nothing at all when
the student's files have more than 500 MB together. `kp course build` warns
you when the folder has more than 10 MB.

**kingo-pod publishes nothing.** It keeps the notebooks in git on the
student's laptop, with the student's work. But a student who puts the
project into a public repository on GitHub publishes your notebooks with
it.

**A new version never overwrites a student's notebook.** One that the
student changed stays as it is, and yours comes beside it, for example as
`week-3 (course v1.1.0).ipynb`. Running a notebook changes it too. One that
the student did not touch is replaced. All other files in `notebooks/`
follow the same rule.

**To give your students Anthropic's office skills**, put their folders,
each with its `LICENSE.txt`, into `ai-skills/`: `docx`, `pptx`, `xlsx` and
`pdf` from <https://github.com/anthropics/skills>, under the Apache License
2.0. With LibreOffice they run as they are.

**Everything else in the folder stays out** of the package, and so do
hidden files. `kp course build` names what stays out. A course holds at most
1024 MB, and its package at most 512 MB. Videos and zipped files hardly
shrink in the package.

**See what goes where,** with the folders that [Apps](#apps) and
[Commands for your students](#commands-for-your-students) add:

![What goes where: course-material, notebooks, ai-briefing and ai-skills go
into each student's project; course-data, app-templates and mail-case into the
course's apps; kingo-pod-course.toml and commands into kingo-pod itself;
other files and hidden files stay out.](img/teacher-course-folder.svg)

## Keys and the model

**Name the keys the course needs** in the section `[keys]`. kingo-pod asks
each student once for each key, checks it, and keeps it on the laptop, outside
the project. The starter names one key:

```toml
[keys]
openrouter = { for = ["agents"] }
```

`for` says who uses the key: `"agents"` (Claude Code, OpenCode, Codex and pi),
`"langflow"` or `"n8n"`. Claude Code uses the key, but never sees it.
Langflow gets the key as a global variable named like its kind, such as
`openrouter`. n8n gets it as a credential named like its provider, such as
`OpenRouter (your key)`. A flow or a workflow can read the key there.

**Give each student an OpenRouter key of their own for the course.**
kingo-pod names it after the course, such as `OpenRouter ai-mba-2027 key`,
and it takes the course's model. In the OpenRouter account that pays for the
course, make one key for each student, each with a credit limit. Each key then pays
only for one student's work, and you can stop one key alone. Keep the
limit small: the agent can get at a key that n8n or Langflow holds (see
[Keys in n8n and Langflow](#keys-in-n8n-and-langflow)).

![One OpenRouter key per student for the course, each with a credit limit. On a
student's laptop, kp install keeps it outside the project; the agents use it
in the sandbox and never see it; n8n and Langflow hold it if the course
gives it to them, and the agent can get at it there.](img/teacher-keys.svg)

**To choose another model** than GLM 5.3 Flash, which the agents take with
the course's OpenRouter key, name it by its ID on
[openrouter.ai/models](https://openrouter.ai/models), with how many tokens it
holds (its context there):

```toml
openrouter = { for = ["agents"], model = "openai/gpt-oss-20b", context = 131072 }
```

**To name a preset instead of a model**, write its name:

```toml
openrouter = { for = ["agents"], model = "@preset/my-class" }
```

A preset is a setting with a name that you keep in your OpenRouter account,
on [openrouter.ai/settings/presets](https://openrouter.ai/settings/presets).
It says which model answers, and from which providers. You can change the
model there during the term, and no student needs a new version of the
course. The model must use tools and hold at least 100000 tokens.

**Make the students' keys in the same OpenRouter account**, as a key from
another account cannot use your preset. kingo-pod tries the preset when a
student pastes the course's key, and says so at once if it does not work.
A student who takes a key of their own for the course gets GLM 5.3 Flash
instead, and kingo-pod tells them.

**To let the agents hold a longer session**, add `context`, such as
`context = 200000`. Without it they sum up a session at 100000 tokens, which
every model for the agents holds.

`kp course build` tries the preset if you have a key from the same account
on your laptop. Without `context`, your students need the newest kingo-pod:
an older one tells them to run `kp update`.

**Turn on zero data retention** in the
[privacy settings](https://openrouter.ai/settings/privacy) of the course's
OpenRouter account. Each group of models has its own switch there: choose
ZDR only, not Allow Safety Retention, for the group of the course's model.
Anthropic's, OpenAI's and Google's models have groups of their own; GLM 5.3
Flash is in the group of all other models. If the account pays for other
work too, a guardrail on the students' keys does the same for those keys
only.

`kp course build` checks the model at OpenRouter: every agent must be able
to work with it, and it must hold the `context` you write. The build does
not check whether its providers keep what they get. The account's setting
above decides where OpenRouter sends your students' work. With ZDR only,
OpenRouter refuses a model none of whose providers keeps nothing, and a
session longer than those providers hold.

**A smaller `context`** makes the agents sum up a session as soon as it
holds that many tokens, so a session costs less. Without `model`, the
`context` is for GLM 5.3 Flash:
`openrouter = { for = ["agents"], context = 200000 }`.

### Another provider

**For a provider other than OpenRouter**, such as KT's Token Factory or
your university's server on the internet, give its key a part of its own
below the lines of `[keys]`. The part names the provider and the address
of each API it offers. Each agent speaks one API:

| API | Its name in the line | The agent |
|---|---|---|
| Anthropic's Messages API | `anthropic` | Claude Code |
| OpenAI's Chat Completions API | `openai-chat` | OpenCode |
| OpenAI's Responses API | `openai-responses` | Codex |

```toml
[keys.kt]
for = ["agents", "n8n"]
name = "KT"
model = "kt-model-1"
context = 131072
address.anthropic = "https://api.kt.example.com/anthropic"
address.openai-chat = "https://api.kt.example.com/v1"
address.openai-responses = "https://api.kt.example.com/v1"
```

The model and the addresses in this example are made up. Copy yours from
the provider's docs, and take out the `openrouter` line if the course does
not need that key.

- `name` is how kingo-pod names the provider. Your students' key is then
  called `KT ai-mba-2027 key`, and n8n's credential `KT (your key)`.
- `model` and `context` are needed for the agents: the model's ID and how
  many tokens it holds, from the provider's list of models. kingo-pod
  cannot look them up there.
- **Leave out an API that the provider does not offer.** Its agent then
  does not start with the key, and tells the student why: "Codex needs
  OpenAI's Responses API, which KT does not offer for the course
  ai-mba-2027."
- An address may end in what the agent adds itself, such as
  `/chat/completions`. kingo-pod takes that off.

**Name only a server on the internet.** A way to a laptop or a local
network would open what runs there to the agents. `kp course build`
refuses an address such as `https://127.0.0.1` or `https://gpu.local`, but
it cannot catch every such name. Without a key, the build cannot check
whether the model exists at the provider. It never checks whether the
provider keeps what it gets: read the provider's terms for that. A
student can still add a model on their own laptop, such as one in Ollama,
as [the guide for students](STUDENT-GUIDE.md#a-model-on-your-laptop) says.

**n8n gets the key** in its credential for OpenAI, with the address of
`openai-chat`, and sends the key only to that server. A provider without
`openai-chat` but with `anthropic` gets n8n's credential for Anthropic.
That credential sends the key in another header, `x-api-key`, and whether
the provider accepts it there is up to the provider. For a provider with
neither, `kp course build` refuses `"n8n"` in `for`.

**A flow for Langflow needs the provider's address** in its component,
such as the base URL of the OpenAI component, and the key from the global
variable `kt`. Put it into the flows in `app-templates/langflow/`.

**Ask the provider for one key for each student, with a spending limit,**
as with OpenRouter, if it offers that.

**A new version that changes an address** shows your students the new
address when it arrives.

**Keep the `name` for the whole course.** A new name, or a move from
OpenRouter to another provider, counts as a new key, so that version waits
for `kp update` (see [A new version](#a-new-version)). An older kingo-pod
does not know these lines and asks the student to run `kp update` first.

**Try the course with a key before your class does,** with
`kp course preview`. kingo-pod's tests run all three agents against a
made-up provider. It has not been tried with KT's Token Factory, or with
any other real provider, yet.

## Apps

A course can bring apps. kingo-pod runs them on each student's laptop, each
course with its own data, and PostgreSQL always comes along. Your students
need Podman for apps; kingo-pod tells them how to get it.

| App | What for | On disk |
|---|---|---|
| `n8n` | workflows; its Code node runs Python, with HiGHS, Pyomo and PuLP | 2.2 GB |
| `langflow` | flows; with ragas, statsmodels, NeMo Guardrails and the component Qdrant | 2.7 GB |
| `qdrant` | a database of vectors | 0.2 GB |
| `cloudbeaver` | an SQL workbench in the browser | 0.7 GB |
| `metabase` | charts and dashboards on the course's data | 1.1 GB |
| `jupyter` | notebooks in Python and Julia (JuMP, HiGHS, Ipopt) | 4.6 GB |
| `jupyter`, variant `project-packages` | notebooks in Python with the packages you list in the course's `pyproject.toml` | 0.5 GB and the packages |
| `mail` | a mailbox for a mail assistant in n8n | 0.1 GB |
| `hermes` | Hermes Agent: answers in Telegram, runs jobs at set times | 3.4 GB |

PostgreSQL takes 0.5 GB.

**What is in each app, and in which version,** is in
[the guide to the images](IMAGES-GUIDE.md): who makes each image, the
packages of Python in Jupyter, Langflow and n8n's Code node, and how to
check an image on a laptop.

**Name only the apps the course needs.** In `kingo-pod-course.toml`, take
out the `#` in front of `port-offset` and of the three lines of `[apps]`:

```toml
port-offset = 2028

[apps]
on = ["n8n", "langflow"]
from = "2.0.0"
```

`port-offset` moves the ports of the apps, so that two courses never take
the same ones; `kp course new` chose it from the name. `from` names the
versions of the apps as that kingo-pod runs them. A newer kingo-pod keeps
these versions until you change `from`. For a variant, add a line to
`[apps]`, such as `variants = { jupyter = "project-packages" }`.

**Turn on Metabase's AI, Metabot,** with a line under `[apps]`:

```toml
metabase-ai = true
```

Metabot answers questions about the data and builds questions and charts.
To have kingo-pod give it the course's key, add `"metabase"` to the key's
line, such as `openrouter = { for = ["agents", "metabase"] }`. Metabot
then asks the key's model, the course's if its line names one. It takes a
key of OpenRouter or Anthropic. Without such a key, each student types one
in Metabase under Admin, AI. **Metabot sends the provider more than the
question:** the names of tables and columns, some of their values, and the
rows of the queries it runs. kingo-pod cannot turn that off. Use it only
with data that may go to the provider.

**The same line turns on Metabase's MCP server and its Agent API**
(`/api/metabase-mcp`, `/api/agent/`), which need no model key: the AI
client brings its own. kingo-pod points the agents to the Agent API, with
their own key, but does not set up the MCP server for them;
[the notes on the sandbox](sandbox.md#what-the-agent-can-reach) say what
they can reach there.

A student can turn all three on or off on their laptop with
`kp projects metabase-ai on|off`; what the student chooses counts over your
line. Turned on against your line, Metabot gets none of the course's keys:
the student types one in Metabase.

What the apps start with:

- `course-data/`: the tables of the course, for the database
  `classroom`. kingo-pod runs the `.sql` files in the order of their names,
  then loads each `.csv` file into the table of its name (`mails.csv` into
  `mails`). The first line of a `.csv` file names the columns. kingo-pod
  loads them when the apps start for the first time.
- `app-templates/n8n/` and `app-templates/langflow/`: workflows and
  flows, as `.json` files the way the apps' APIs give them.
  `kp projects pack` writes them that way. kingo-pod puts them into the apps
  at their next start. A new version of the course replaces a copy that the
  student did not change; next to a copy the student changed, it puts the
  new one.
- `mail-case/`: the case of the mail app, with its calendar in
  `mail-case/calendar.csv`.

Claude Code reaches each app with a key of its own. In PostgreSQL, it reads
the course's data in `classroom` and writes only in the schema `project`.
In n8n, it builds and runs workflows, but cannot delete one, make a
credential or see a credential's secret. In Langflow, its key can do all
that the student can.

### Keys in n8n and Langflow

**Give the apps only keys with a small limit.** A key that n8n or Langflow
holds is a key the agent can get:

- In n8n, a workflow the agent builds can use every key stored there.
  kingo-pod lets n8n send a key only to the server of its provider.
- n8n's Code node runs Python in a container of its own, which holds no
  key. A way out of it reaches the course's network, where Langflow
  answers without a login.
- In Langflow, a custom component that the agent sends runs inside
  Langflow and can read every key stored there. Courses need custom
  components, so kingo-pod leaves them on.

People found ways around n8n's locks several times in 2026, and each was
fixed before the n8n that kingo-pod runs. A proxy that keeps the keys out
of the apps would close these ways, and kingo-pod has none.
[The notes on the sandbox](sandbox.md) have the details.

**Ask students for their own mailbox only if the agent may read it.**
With `kp mailbox setup --own`, the agent's own role in PostgreSQL cannot
read the mails (with full permissions in the apps it can), but n8n and Langflow hold logins that read every mail,
so a workflow or a flow that the agent builds can read them too, and a
custom component in Langflow can hand the agent such a login. [The guide
for students](STUDENT-GUIDE.md#the-apps-of-your-course) says what
students can turn on there.

### Hermes

**Name `hermes` in `[apps] on`** for an agent that answers your students in
Telegram and runs jobs at set times, such as a summary every morning. It is
Hermes Agent by Nous Research, version 1.0.4, in a container of its own.
Each student makes their own Telegram bot; the student guide shows how.

**Give it the course's key in the key's line:**

```toml
openrouter = { for = ["agents", "hermes"] }
```

Hermes takes the model the line names for the agents (part "Keys and the
model"), else kingo-pod's own; with Anthropic's key, Claude Sonnet 4.6. A
provider of your own it takes at its address of `openai-chat`, when the
line is for the agents too. Without `hermes` in `for`, Hermes gets no key
from the course, and each student has to give it one. When a project no
longer has a key for Hermes, kingo-pod takes its key out of Hermes at the
next `kp up`.

**Hermes runs apart from the other apps, except on a Mac.** It reaches the internet and a
folder of its own on the laptop, `~/hermes/<course>`, but no project and
not the network of the course's apps. No agent in kingo-pod's sandbox
reaches it either. It runs while the course's apps run. Hermes needs about 2 GB of memory beside the other apps.

**Hermes on a Mac reaches the course's apps after all,** and every other
port on the Mac, such as Ollama's: Podman's machine passes its
connections on to the Mac. Langflow answers without a login (see
[Keys in n8n and Langflow](#keys-in-n8n-and-langflow)), so a web page or
a message that tricks Hermes can send Langflow a custom component. The
component can read every key and password stored in Langflow, and with them the
mails of the course's mail app, and it can read, change and delete what
is in the project's `files-for-apps/`. Hermes can also start n8n's
workflows that wait for a webhook. kingo-pod does not close this way
yet. A course of its own, with only `on = ["hermes"]`, keeps Hermes away
from Langflow, as only one course's apps run at a time; Hermes then
stops while your students work in the other course.

**Tell your students what it holds.** Hermes keeps the key as plain text
in its storage, runs commands and reaches the internet, so a web page or a
message can make it send the key away. Give it a key with a small limit,
as for n8n. Its web search sends what it searches to other companies.

## A course with Python notebooks

A course that runs in Google Colab today can run in kingo-pod. Its notebooks
open in Jupyter on each student's laptop, and the agent works in them too.
The course brings one list of packages, and the agent and the notebooks
both take their packages from it, in the same versions. These steps make
such a course, `marketing-2027`.

1. **Make the list of packages.** Put a file `pyproject.toml` with these
   lines at the top of the course folder:

   ```toml
   [project]
   name = "marketing-2027"
   version = "0.1.0"
   requires-python = "==3.13.*"
   dependencies = []
   ```

   Then add your packages with [uv](https://docs.astral.sh/uv/), in the
   course folder:

   ```sh
   uv add pandas seaborn statsmodels scikit-learn
   ```

   uv writes the packages into `pyproject.toml`, and the version of each
   into `uv.lock`. The line `requires-python` names one Python for the
   agent and for Jupyter. Without it, the two may take different Pythons,
   and a package may have no file yet for the newer one.

   **For TensorFlow,** run `uv add tensorflow "numpy<2.6"`: TensorFlow
   2.22 does not start with a newer numpy. The data that Keras brings, such
   as MNIST, comes from the internet when a notebook first loads it, and
   stays in Jupyter after that.

2. **Turn on Jupyter with the packages of your list.** In
   `kingo-pod-course.toml`, take out the `#` in front of `port-offset`, and
   write these lines for `[apps]`:

   ```toml
   [apps]
   on = ["jupyter"]
   from = "2.0.0"
   variants = { jupyter = "project-packages" }
   ```

3. **Put your notebooks into `notebooks/` and your data into
   `course-material/`.** A notebook reads the data as
   `../course-material/sales.csv`. A notebook from Colab opens as it is. If
   it has a cell with `%pip install`, put that package into your list: the
   cell still works, but what it installs is only in Jupyter, and the agent
   does not have it. [Fill the course folder](#fill-the-course-folder) says
   how large the folders may be, and what a new version does with a
   notebook that a student changed.

4. **Run each notebook once, as a student would.** Put the course into its
   preview project and start the apps:

   ```sh
   kp course preview && kp up ~/kingo-pod-preview/marketing-2027
   ```

   `kp up` gets Jupyter and the packages, which takes a while the first
   time. Then run `kp apps ~/kingo-pod-preview/marketing-2027`, pick
   Jupyter, open it in the browser, and run each notebook from its first
   cell to its last. If a notebook fails with
   the version of a package, name another in the course folder, such as
   `uv add "numpy<2.6"`. Then run `kp course preview` again and restart the
   notebook's kernel in Jupyter. What ran here runs for your students,
   because `uv.lock` gives each of them these versions.

5. **Build and publish the course** as any other: see
   [Build and publish](#build-and-publish).

**Ask your students to run `kp up` once before the first class,** at a
place with good internet. `kp install` downloads Jupyter, and the first
start gets Python and the packages. Later starts need no internet.

**In class, your students work with the agent or in Jupyter itself.**
`kpc ~/marketing-2027` starts the apps and the agent, and `kp apps` opens
Jupyter. A student who needs another package asks the agent for it;
[the guide for students](STUDENT-GUIDE.md#notebooks-in-jupyter) has the
rest. For a package that the whole class needs, run `uv add` in the course
folder and publish [a new version](#a-new-version).

**This Jupyter has no compiler, no Julia and no LaTeX.** A package with
compiled code must come ready-made, as a wheel; the common packages for
data do. For Julia with JuMP and Ipopt, take the first Jupyter of the
table in [Apps](#apps). For a PDF, print the notebook from the browser.

**Code in a notebook can read every file of the student's project,** also
a `.env` with passwords, and the agent can run code there.
[The notes on the sandbox](sandbox.md) say what else Jupyter can reach.

**To keep a notebook running in Google Colab too,** make this its first
cell:

```python
import sys

if "google.colab" in sys.modules:
    %pip install -q lifetimes
    DATA = "https://example.org/marketing-2027/"
else:
    DATA = "../course-material/"
```

In Colab, the cell installs what Colab does not bring, and takes the data
from a web address where you put a copy of it. In kingo-pod it installs
nothing and takes the data from the project. The notebook then reads a
file with `pd.read_csv(DATA + "sales.csv")`. Leave out what only Colab
has, such as `google.colab.drive` and paths under `/content/`. Colab has
its own Python and its own versions of the packages: there the notebook
runs with the same packages, in other versions.

## Programs on your students' laptops

**Name the programs that your course needs** and that kingo-pod does not
bring itself, such as ffmpeg, in `[programs]`:

```toml
[programs]
ffmpeg = { about = "cut the videos of week 5" }
pdftotext = { apt = "poppler-utils", brew = "poppler" }
```

**kingo-pod offers each student to install them.** `kp install` asks as soon
as the course is installed, and the program comes from the system's own
source: with `sudo apt-get` from Ubuntu under Linux and on Windows, with
Homebrew on a Mac. kingo-pod shows the line before it runs it. A student who
says no gets the same question at each start of an agent in the course's
project, until the program is there. The course works without it in the
meantime, `kp status` names what is missing, and the agents know what your
course needs each program for.

**Write a program by its command,** as one types it in a terminal. Where
the package has another name, name it: `apt` for Ubuntu, `brew` for
Homebrew. Look them up at [packages.ubuntu.com](https://packages.ubuntu.com)
and [formulae.brew.sh](https://formulae.brew.sh). `about` says in a few words
what the course needs the program for.

**Try the course on both systems.** `kp course build` does not check whether
the packages exist, and a Mac shows only that Homebrew's name is right. The
name of a package for Ubuntu may have small letters, digits and `-`:
kingo-pod refuses names with a dot or a `+`, such as `docker.io`, because
`apt-get` may take them for a pattern.

**A Mac without Homebrew gets it from kingo-pod,** with the same yes: a
download of 170 MB from Homebrew's makers, whose installer asks for the Mac's
password once.

**Know who cannot install the programs:** a student without the rights of an
administrator, and on a Mac without Homebrew one with an Intel chip, which
Homebrew no longer takes. With a macOS older than 15, kingo-pod asks the
student to update macOS first. Say in your course what these students can do
instead.

**You need no line for** uv, pnpm, Node.js, `psql` and LibreOffice's
`soffice`, which kingo-pod brings itself, nor for Python packages, which go
into `pyproject.toml` (see
[A course with Python notebooks](#a-course-with-python-notebooks)).

## Commands for your students

**Add commands for your students' terminal** in `[commands]`:

```toml
[commands]
check = { run = "commands/check.sh", about = "check your answers" }
```

`kp check` then runs `commands/check.sh` with `sh`, in the folder the
student is in. The command runs with the student's rights, **outside the
sandbox**. So it must run nothing that it finds in the student's project:
Claude Code can write there. The command gets `KINGO_COURSE` and
`KINGO_PROJECT` (the project's folder), and with apps their addresses, such
as `KINGO_N8N_URL`. Once the apps ran, it also gets what the agents get for
them, such as `LANGFLOW_BASE_URL` and `LANGFLOW_API_KEY`.

A name has 2 to 20 characters: a to z, 0 to 9 and -. It starts with a
letter and is not the name of one of kp's own commands, such as `status`.
A course has at most 20 commands. Your students see the commands before
they install the course.

## See the course as your students will

**Run this in the course folder:**

```sh
kp course preview
```

It puts the course, as it is in its folder, into a preview project,
`~/kingo-pod-preview/<course>`. The first time, this works like an install.
After that, it works like an update, with the message your students see.
It needs no package, and your students see nothing of it. Open the preview
project with `kpc ~/kingo-pod-preview/<course>`. To start again, as a new
student would, run `kp course preview --fresh`.

## Build and publish

**Run this in the course folder:**

```sh
kp course build
```

kingo-pod shows what is new, changed or gone since your last build, and
asks. Then it writes the course package `<course>.kp` into the course
folder, signed with your signing key, and shows the key's fingerprint.

**Put the package at any https address:** on your website, or on GitHub.
On GitHub:

1. Open a repository of yours, click **Releases**, then **Draft a new
   release**.
2. Give the release a tag, such as `v1.0.0`, and attach `<course>.kp`.
   Leave **Set as a pre-release** empty: the address below leads to the
   latest release, and GitHub never counts a pre-release as the latest.
3. Publish the release. The address of your package is then
   `https://github.com/<you>/<repository>/releases/latest/download/<course>.kp`.
   It stays the same for all your later releases.

**Give your students the address of the file itself.** The address of a release
page (`…/releases/tag/v1.0.0`) or of the file's page in the repository
(`…/blob/…`) does not work, and kingo-pod says so.

**Keep the hidden file `.kingo-pod-built`** with the course folder, in git or
in a shared folder. It remembers your last build and the key that signed it.

## Your students install the course

**Give your students two lines.** The first installs kingo-pod, and is the
same for every course. Students who have kingo-pod already skip it. On
Windows, they paste it into Ubuntu.

```sh
curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
```

The second installs your course. They type it in a new terminal window:

```sh
kp install https://github.com/<you>/<repository>/releases/latest/download/<course>.kp
```

**Send them the quickstart for students too,**
<https://skkgsb.github.io/kingo-pod/student-quickstart/>. It has both lines
and the first start of the agent, on one page.

**Share your fingerprint**, for example on your course page or on your
first slide. Before they say yes, kingo-pod shows your students the
course's fingerprint, its apps and what they take on the disk, the keys it
needs and its commands. If a student sees another fingerprint, the package
does not come from you.

If a laptop has too little room for the apps, kingo-pod says how much room
they need and downloads nothing.

**Prefer the address to the file:** `kp install` also takes the package
file itself, but a course installed from a file gets no new version by
itself.

**In your workbooks, start the agent with the course's folder**, as in
`kpc ~/ai-mba-2027`, or with `kpc` alone in that folder. Outside it, `kpc`
opens a project of the student's own, never the course: the one they used
last, at first their playground, `~/projects/kp-playground`. Outside a
project's folder, `kp apps` and the course's commands take the course's
project the student used last, and `kp logs` and `kp mailbox` the one
whose apps run. `kp up`, `kp undo` and `kp projects pack` ask which
project when the student has two or more, with the cursor on the one
used last.

## A new version

1. **Raise the version** in `kingo-pod-course.toml`: `1.0.1` for a fix,
   `1.1.0` for new material. In `changes`, write one sentence on what is
   new.
2. **Run `kp course build`.**
3. **Upload the new package** under the same name, to the same place. On
   GitHub, make a new release and attach the new package.

![You raise the version, run kp course build and upload the package to the
same address. Each time a student starts an agent, kingo-pod looks there: it
puts the new version in first, or it waits for kp
update.](img/teacher-new-version.svg)

Each time a student starts Claude Code, kingo-pod looks at the address for
a new version and puts it in first. If the student changed a file of
`course-material/`, kingo-pod keeps that file in `kingo-saved/` before it
replaces it. A changed notebook stays where it is, with yours beside it. A
new version waits for `kp update` when it needs a newer
kingo-pod, a new key or a new password, or when it changes the apps, the
course data or a command. `kp update` then shows what changes, and asks
before it loads new course data. kingo-pod never goes back to a lower
version.

## Your signing key

![Your signing key is the stamp, which only you have. It makes the
signature, the seal on each package you build, and it has a fingerprint,
which you share with your students.](img/teacher-signing-key.svg)

**Never upload your signing key,** the file
`~/.config/kingo-pod/course-keys/<course>.key`. It is not in the course
folder on purpose: colleagues who share the folder, or everyone who sees a
public repository, would have your key too.

**Keep a copy of the key in your password manager.** After the first
install, your students' kingo-pod takes a new version only when the same
key signed it:

| Command | What it does |
|---|---|
| `kp course signing-keys show <course>` | shows the key as one line of text, for your password manager |
| `kp course signing-keys add` | takes that line on another computer and puts the key in its place |
| `kp course signing-keys` | lists the signing keys on this computer, with their fingerprints |

**If you lose the key** and have no copy, delete `.kingo-pod-built` in the
course folder and build again: kingo-pod makes a new key. Give your
students the new fingerprint. Each student then runs `kp install` with the
address and `--new-key` once.

## A password for the course

**Lock the course with a password** to let only your students read the
material, since anyone can download a package from a public place:

```sh
kp course build --password
```

![With a password, the course's name, version and fingerprint stay readable;
everything else, the material, the data and the apps, needs the
password.](img/teacher-password.svg)

kingo-pod makes a password, or you type your own. Your students type it
once, when they install the course. All students get the same password, so
it keeps out people outside the course. The course's name, its version and
its fingerprint stay readable without it. The next build asks you for the
password; `--password` gives the course a new one, which your students type
at `kp update`.

## When a student is stuck

**Ask the student for what `kp status --all` shows.** It names the
versions, the folders, the settings, the last error and the names of the
keys, never the keys themselves. `kp doctor` checks more, and says what
to do. The answers to the students' own questions are in
[the guide for students](STUDENT-GUIDE.md).

**A student who typed `--nono` gave nono flags of their own**, and
kingo-pod's locks may not hold for their agents then. `kp projects` and
`kp status --all` name such flags beside the project, for each shortcut,
without their values. Each agent keeps its own, and the agent's long name
without `--nono` drops them: `kp claude` for `kpc`, `kp opencode` for
`kpo`, `kp codex` for `kpx`, `kp pi` for `kpp`. [The notes on the sandbox](sandbox.md) say
what each flag opens.
