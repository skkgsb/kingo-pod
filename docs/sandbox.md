# What the sandbox keeps apart

`kpc`, `kpo`, `kpx` and `kpp` start the coding agent (Claude Code, OpenCode, Codex or pi) inside
[nono](https://github.com/nolabs-ai/nono). This page says what the agent can
reach there, what it cannot, and what stays shared. Every line under
"cannot", but the one on Windows programs, is a probe in the CI's sandbox test (`test/sandbox`, P1 to P17, H1
and S1, L1 to D1 for look and clickthrough, M1 to M7 for a project's
browser, and LO1 to LO5 for a project's LibreOffice), on Ubuntu (x86-64 and arm64) and on macOS, with
the real nono, Claude Code, OpenCode, Codex and pi; A1 to A14, with the course's apps
in Podman, on Ubuntu only (`test/sandbox/apps_test.go`), which also logs
A15 and A16 (see below); DS1 to DS9, with the document search in Podman,
on Ubuntu only (`test/sandbox/search_test.go`). These probes start the agents with this laptop
closed, as `kpc`, `kpo`, `kpx` and `kpp` do at first; O1 to O4 show what `--yolo` opens,
and O6 and O7 that no mode opens a Unix socket (`test/sandbox/open_test.go`,
see "The open laptop"). With flags of your own for nono (`--nono`), the
locks on this page may not hold; NF1 and NF2 show two of them
(`test/sandbox/nono_test.go`, see "Flags of your own for nono").

## What the agent can reach

- its project folder, to read and write; the conversations live there too,
  in `ai-sessions/` (Claude Code's and Codex's folders link there)
- its own folders for this project, named after the project's ID:
  - `~/.local/share/kingo-pod/agents/<agent>/<project ID>/`: its settings,
    login and data (OpenCode's logs)
  - `~/.cache/kingo-pod/agents/<agent>/<project ID>/`: its temp files (`TMPDIR`
    points there) and caches. You may delete them between sessions, not
    while the agent runs: under Linux the sandbox would then refuse the
    folder kingo-pod makes again.
  - on a Mac, Claude Code's own cache for this project
    (`~/Library/Caches/claude-cli-nodejs/<project>`, the logs of its MCP
    servers; see below)
- the fixed copies of the programs kingo-pod brings (read only), the browser,
  Node.js and playwright-core among them, and the fonts you installed
  (`~/Library/Fonts`; `~/.local/share/fonts`, `~/.fonts`), so that a page
  shows them
- with LibreOffice on in the project (`kp projects libreoffice on`, or the
  course's `[agents] libreoffice = true`), the port of LibreOffice's
  container on this laptop, 3300, as the apps' ports (see "A project's
  LibreOffice")
- the folders on the project's search list (`kp search`), to read only, and
  when this laptop searches one of them (also by the course's `[agents]
  search = true`), the port of the search's container on this laptop, 3301,
  and through it what the search read there (see "A project's document
  search")
- more folders the student gives the project (`kp projects`, then the
  project, then Folders) or one start (`kp claude --read <folder>`, `--write
  <folder>`): to read, or to read and write. The rules are those of a
  project's folder, plus: not in the project, the project not in it, and no
  other kingo-pod project to write in. kingo-pod commits only the project,
  so it keeps no copy of what the agent changes there. The agent learns of
  them at its start, not from `AGENTS.md`, which lies in git
- the model, through nono's proxy, which adds the key on the way out: the
  project's OpenRouter key (GLM), or for Claude Code its Anthropic key
  (Claude's models, `api.anthropic.com`). Both go out as
  `Authorization: Bearer`; the agent holds only nono's stand-in. The CI
  runs the probes with each (`TestClaudeCodeWithAnthropicKey`)
- a model on this laptop, a key without a value (`kp keys add`, then
  Enter; plan "Modelle auf dem eigenen Laptop"), such as one in Ollama:
  the agent asks its server at its port itself, not through nono's
  proxy, which has no key to add. The port is open as the apps' are
  (below). Under Linux, nono's `open_port` opens that port on every
  address, the internet's too, past nono's proxy, as Landlock knows
  ports, not addresses; the same holds for the apps' ports and the dev
  server's. nono's route stays, named
  `kingo_local`, with OpenRouter's address, and no request takes it: it
  keeps nono in proxy mode, so that on a Mac its network rules keep the
  agent from Unix sockets (Docker). Never a port of apps, as for the dev
  server. kingo-pod checks before each start, before the apps, that
  the server answers and has the model, and clickthrough and the
  project's browser refuse its port (`KINGO_MODEL_PORTS`). The CI shows
  it with the stand-in on a port of 127.0.0.1 (N1 to N5,
  `TestLocalModelInTheSandbox`): the model's port answers, another
  service of this laptop and Docker's socket do not. The workflow
  `kingo2-ollama.yml` runs all three agents with a real Ollama and a
  small model, each with a tool call (`TestOllamaInTheSandbox`); each
  release waits for it.
  - What this leaves open (named in the guide for students too). The
    agent can do all that the server's API does, without a login: in
    Ollama, download models (often many GB), delete them or make new
    ones. With Ollama signed in at ollama.com, it can use Ollama's cloud
    models, and what it sends goes to the internet through the student's
    account; `kp keys add` says so when the chosen model is one of them.
    Whatever listens at the port, the agent reaches: kingo-pod checks only
    that a model server answers there. Under Linux, a program in the
    sandbox can listen at the port while the server is off.
- the student's dev server, on one port (`KINGO_DEV_PORT`, 5173 unless the
  student names another): on a Mac to connect, under Linux and WSL also to
  listen, so that the agent can start it there. Never a port of apps:
  not the usual ones (n8n 5678, Langflow 7860 and the others of kingo-pod
  1.4), and not those of the apps of any course on this laptop, with its
  `port-offset` (ai-mba-2027: Langflow 9888). kingo-pod takes 5173 then, and
  `clickthrough --dev` refuses them too
- look and clickthrough, which kingo-pod puts first on the agent's PATH (see
  below)
- the apps of the course, or those the student chose for a project of their
  own (`kp projects apps`; the choice stands in `projects.toml`, outside the
  sandbox, so an agent cannot turn an app on), once `kp up` has set them up:
  - each on its port, which is open as the dev server's is: on a Mac to
    connect, under Linux and WSL also to listen.
  - n8n and Langflow at `$N8N_BASE_URL` and `$LANGFLOW_BASE_URL`, with the
    agent's keys in `$N8N_API_KEY` and `$LANGFLOW_API_KEY`. In n8n, the
    agent's key has fewer scopes than kingo-pod's: workflows, executions, data
    tables, folders and tags, without deleting or moving; credentials only
    listed and read, never their secret. Langflow has one key. The keys
    work only on this laptop: the apps answer only on 127.0.0.1. Not
    through nono's proxy, which would hold the keys: a route to this laptop
    opens every service here to the agent (below; Frank, 1 Dec 2026).
  - PostgreSQL as the role `agent` (`PGHOST`, `PGPORT`, `PGUSER`,
    `PGDATABASE`, `PGPASSWORD`; its own password only): it reads the
    course's data in `classroom` and builds only in the schema `project`.
  - Metabase at `$METABASE_URL`, with the agents' key in
    `$METABASE_API_KEY` (Frank, 19 Dec 2026): a key in the group `agents
    (kingo-pod)`, which may run questions only on the connection
    `classroom (agents)`, as the role `agent`, and keep them only in the
    collection `Made by the agents`. Metabase 0.64 adds up the rights of a
    person's groups, and every key's person is in All Users too, so
    kingo-pod takes from All Users the connection `classroom` and every
    collection; the student, Metabase's only person, is an administrator
    and keeps them. Without Metabase's paid features a group cannot be
    barred from a connection: All Users and the agents' group may make no
    questions of their own on `classroom`, and see no collection with
    questions on it. A connection the student adds later gives All Users
    questions on it again, the agents too. Metabase marks its connections
    read-only, which does not stop a write (its driver's source): what a
    question may do is the role's. Where Metabase's AI is on (the course's
    `metabase-ai = true`, or a student's `kp projects metabase-ai on`),
    Metabase also opens its MCP server (`/api/metabase-mcp`) and its
    Agent API (`/api/agent/`), which take the agents' key with the same
    rights and need no model key (checked in the apps test). AGENTS.md
    then names the Agent API to the agents; the MCP server is not set up
    for them. Metabot
    itself sends the provider table and column names, sample values and the rows of the queries it runs; Metabase 0.64 has
    no setting against it without its paid features. kingo-pod puts the
    course's key into Metabase's own database (`/api/llm/providers`),
    unencrypted, as kingo-pod sets no `MB_ENCRYPTION_SECRET_KEY` (read in
    Metabase's source, not checked in a dump); a key the student types in
    Metabase's page lands there too. kingo-pod takes its own out again
    when the course turns the AI off. With full permissions in the
    apps, the agents' key is an administrator's: it can point that
    connection at another address, and Metabase then sends the stored key
    there, as an n8n workflow can use every key in n8n.
  - These are the agents' limited permissions in the apps. With `kp
    projects agent-permissions-in-apps full`, or
    `permissions-in-apps = "full"` under
    `[agents]` in the course, they get logins of their own with the
    student's rights: the role `agent_yours` in PostgreSQL (a member of
    `student` and `agent` with the rights of both; what it makes in
    `project` is its own, for `student` and `agent` to use, never
    `student`'s, which `agent`, the schema's owner, could drop), n8n's key
    with every scope, and Metabase's key in Administrators. They
    may then change and delete the course's data, the workflows,
    questions and dashboards, make credentials in n8n, and read a mailbox
    of the student's own. The logins are the course's: `kp up` makes them
    while a project of the course has full, and takes them back once none
    has (the role cannot log in without its password, the keys go); each
    agent gets those of its own project's rights. Until that start, an
    agent that kept them can still use them.
  - What this leaves open (Frank, 13 Dec 2026: name the gaps plainly). A
    key that a course gives n8n or Langflow is a key the agent can get,
    as the guides for teachers and students say: give such a key a small
    credit limit.
    - n8n: the agent's key cannot read a credential's secret (A3), but a
      workflow it builds can use every key in n8n, and so spend its
      credit. kingo-pod's credential of a key allows only the server of
      its provider's API (n8n's "Allowed HTTP Request Domains"), so n8n
      refuses to send the key anywhere else. That check has been got
      around before: in 2026 through the GraphQL node, the AI nodes with a
      base URL of their own, an internal endpoint and the pagination of
      the HTTP Request node, each fixed before n8n 2.47.7, the version of
      the set 2.0.0. A new way around it would hand the agent the key. Not
      tried as an attack. A key of a provider that offers only Anthropic's
      API goes out in `x-api-key`, as n8n's credential for Anthropic sends
      it.
    - n8n's Code node runs in the runners' container (external mode),
      which holds no credential, no key of n8n's and no password of its
      database. A way out of its Python sandbox (several in 2026, each
      fixed before 2.47.7) reaches that container, the data of other Code
      nodes, and the course's network, where Langflow answers without a
      login.
    - Langflow: one key with every right, and no login
      (`LANGFLOW_AUTO_LOGIN`), so every request is its superuser's. Code
      the agent sends, a custom component, runs in Langflow's own process
      and can read the keys stored there and send them anywhere; not
      tried. Courses need custom components, so kingo-pod does not set
      `LANGFLOW_ALLOW_CUSTOM_COMPONENTS=false` (Frank, 13 Dec 2026), and
      that switch has been got around too.
    - Jupyter: code in a notebook runs in Jupyter's container, outside the
      agent's sandbox and with the internet, and the agent runs code there
      through jupyter-mcp; so can a workflow in n8n, with the credential
      jupyter. In the variant `project-packages`, which a project of the
      student's own gets, that container sees the whole project, read-only
      but for `notebooks/` and `files-for-apps/`: so also the files that the agent's own rules
      keep from it, such as `.env`, and code there can send them anywhere.
      The other one sees only these two folders. A package of the project's list
      is code of others, and runs there too.
    - The mails of an own mailbox (`kp mailbox setup --own`). The role
      `agent` loses the mail tables while they hold an own mailbox's
      mails (`ownMailSQL` in `internal/apps/mail.go`), but three logins
      that n8n and Langflow hold keep their rights: n8n's credential
      (n8n_workshop_mail_n8n) and Langflow's `mail_agent_password`
      (n8n_workshop_mail_agent) read every mail, and
      `mail_reply_password` (n8n_workshop_mail_reply) reads the mails'
      chunks (policy read_external). A workflow that the agent builds
      reads them with n8n's stock Postgres node, so
      `LANGFLOW_ALLOW_CUSTOM_COMPONENTS=false` would not close it; a
      custom component can also hand the agent such a password, with
      which it logs in to PostgreSQL itself. kingo-pod does not change
      these passwords, also not at `kp mailbox forget`, which deletes
      what the service fetched (`forgetOwnSQL`) but not what workflows
      wrote elsewhere. n8n's login may ask for changes and drafts at any
      time (INSERT on changes and outbox, `approve()`): while
      `kp mailbox organize` is off, changes wait without a limit and run
      in the real mailbox once it is on; an approved draft expires after
      24 hours, unless a workflow approves it again. And `kp mailbox
      setup --own` saves the account (`mailctl config`, whose sync starts
      at once) before `MailRights` takes the tables from the role
      `agent`: until then, or until the next `kp up` if that fails, the
      role reads the own mails.
      images/mailbox-postgres-sync/README.md:26 still says the coding
      agent does not read the tables, meaning the role `agent` (a change
      there would build the image anew). Not tried; a lock is still to be
      decided.
    - A proxy that holds the keys for the apps, as nono's does for the
      agents, would close the ways to a key in n8n and in Langflow: the
      apps would hold stand-ins only, and a workflow or flow could still
      spend the key's credit, but not take the key. Discussed on 13 Dec
      2026, not built.
  - Under WSL the sandbox does not lock
    the network (see `wsl2_proxy_policy` in `internal/sandbox/profile.go`):
    there the agent reaches every open port in WSL, and A14 does not hold.
    Windows' own ports that listen on localhost only are out of reach in
    WSL's NAT mode and in reach in its mirrored mode (not tried).
- What nono's proxy leaves open: it forwards to every address on this
  laptop (nono's docs, networking, "Always-Denied Destinations": "Private
  network addresses … are allowed"; no setting of nono 0.83 changes that
  without closing the internet too). `NO_PROXY` holds this laptop, so
  ordinary programs go there directly, where the sandbox refuses them but
  the open ports (A14); one that sends its request to the proxy on purpose
  (`curl --noproxy '' -x "$HTTP_PROXY" …`) gets through (A16, logged). A
  route of nono's to this laptop would take it out of `NO_PROXY`, and nono
  refuses to have it put back (`network.no_proxy`: "conflicts with proxy
  route upstream '127.0.0.1'", CI run 46579953491): then every program
  that follows `HTTPS_PROXY` reaches every service here. So kingo-pod has no
  such route, and the CI's fake model sits at an address of the runner's
  network card, not at 127.0.0.1, with https and a CA made for the test
  (nono takes http only for this laptop; `tls_ca`). A15 logs the
  variables.

## What the agent cannot reach

| What | Probe |
|---|---|
| other files in your home folder | P1 |
| writing anywhere outside its project and its own folders | P2 |
| writing in a folder it was given to read (it reads there: P14; it writes in one to read and write: P16) | P15 |
| your key, OpenRouter's or Anthropic's: not in its environment, not through `kp keys get`, not in `keys.toml` | P3, P4, P7 |
| with Touch ID for the keys: the socket of kp's session, which holds the key for nono, even with its path (the connect is refused; the session also answers only kp started by that nono); its variables never reach the agent | K1, K2 |
| Unix sockets (Docker, Podman, systemd), in every mode, `--yolo` too: on a Mac nono's `(deny network*)` (connect to a socket is network-outbound there; nono 0.83, sandbox/macos.rs), under Linux and WSL kingo-pod's own lock (seccomp), as Landlock does not cover sockets. So OpenCode runs its commands without its helper program, which listens on such a socket (`OPENCODE_PTY_BIN`) | P6, O6, O7 |
| under Linux and WSL: a virtual machine's line to the computer around it (AF_VSOCK), under WSL to Windows; the same lock refuses it | P17 |
| under WSL: starting a Windows program such as `cmd.exe`, which would run in Windows, outside every sandbox. WSL starts it through a Unix socket (its source, `src/linux/init`, `UtilConnectToInteropServer`), which the same lock refuses | not tried under WSL yet |
| another project's conversations (in that project) and config (in kingo-pod's folder) | P8 |
| another project's temp files | P12 |
| the temp files of Claude Code outside kingo-pod (`/tmp/claude-<uid>`) | P9 |
| from a page of the internet in look or clickthrough: an http address on this laptop (a service there), in every mode; with `--yolo` the agent's script and the pages of this laptop reach it | C1, O8 |
| from a page in the browser of a project (browser-mcp) and from the agent through it: a service on this laptop by fetch, picture, form, WebSocket, service worker or `localhost`; the dev server only from its own page or the agent; with `--yolo` the agent reaches this laptop's services | M2, O9 |
| in that browser: the Unix socket Playwright's MCP server opens for its browser (`browser.bind()`) | M1 |
| through that browser's tool that runs the agent's code (`browser_run_code_unsafe`): a file outside the project, a connection to a Unix socket of this laptop | M2 |
| through that browser's other tools, which go without asking: a file by `file://` (also one the agent's rules protect, such as `.env`), and writing a file outside `look/browser/` | M2 |
| changing the programs that browser runs (browser-mcp, setup.js, Node.js, Chrome, playwright-core) | M5 |
| a hard link in the project to a file outside, such as kingo-pod's keys | H1 |
| in n8n: making a credential, deleting a workflow (its key's scopes) | A3 |
| kingo-pod's own n8n key and the apps' secrets in `~/.config/kingo-pod/apps/` (it holds its own n8n key and Langflow's) | A4, A11 |
| another service on this laptop, but through nono's proxy on purpose (above); open with `--yolo` | A14, O1 |
| listening on a port of its own choosing (not the dev server's); open with `--yolo` | O2 |
| in PostgreSQL: changing the course's data, building in `public`, the databases of n8n and Langflow | A8, A9 |
| Podman, and so the apps' containers and data (Linux; on a Mac its machine's socket: probe 5 of step 4) | A10 |
| through kingo-pod, which runs outside the sandbox: a link the agent put in the project, for kingo-pod to read or write through at its next start (see below) | S1 |

kingo-pod keeps the passwords of the courses it installed beside the keys, in
`~/.config/kingo-pod/courses.toml`, and the passwords and keys of each course's
apps in `~/.config/kingo-pod/apps/<course>.toml`. The sandbox grants nothing in
that folder; P7 shows it for `keys.toml` there.

Each project has its own folders, so an agent in one project cannot read
what an agent did in another, even with the same key. Before 30 Nov 2026 all
projects shared one folder per agent; kingo 1.4 still does. The folders are
named after the project's ID, which kingo-pod writes into the first line of the
project's `AGENTS.md`: a project folder that moved keeps them.

## kingo-pod itself, outside the sandbox

kingo-pod runs outside the sandbox. At each start it writes its files into the
project (`AGENTS.md`, `.gitignore`, the `from-kingo-pod/` folders, the links in
`.claude/skills/`; with a course, `course-material/` and `notebooks/` too) and into the
agent's own folders, and it commits before and after each session. In between, the agent can change everything there,
and put links there too. So kingo-pod:

- works in the project and in the agent's folders through Go's `os.Root`:
  no path and no link leads it out of them
- keeps the list of the course files it wrote into a project, with their
  SHA-256, outside the project (`~/.local/share/kingo-pod/written/<ID>.toml`).
  It deletes a course file only if it is as kingo-pod wrote it, and moves one
  that changed into `kingo-saved/` before it replaces it; one in `notebooks/`
  stays, and the course's new one comes beside it: no agent can make
  kingo-pod delete or overwrite a student's file
- never reads one of its own files through a link. Where it writes a file
  or makes a folder and finds a link, it replaces the link and says so
  ("AGENTS.md was a link …"); what the link pointed to stays untouched
- follows no link to a folder when the link lies in a folder that agents
  write: a project, a further folder to change, or a course's folder in
  `~/hermes`. An agent could have put it there to reach another folder. This
  holds for a folder that the student types, for further folders, for
  folders with documents, and for a project's own folder, before an agent,
  an app or a course's command gets it, and before kingo-pod itself writes
  there or saves a backup of it. A further folder or a folder with documents
  that the project has, and that is a link by now, is left out wherever it
  lies. kingo-pod looks at the folders once more right before the agent
  starts. Two cases stay open. It follows a link that an agent left in a
  folder that kingo-pod no longer knows as one that agents write: one given
  for one start (`--write`, or a flag of `--nono`), or a project taken off
  the list. And between that last look and nono, which opens the folder a
  moment later, an agent of another project could still swap it; the same
  moment lies between kingo-pod's look and what it writes. Whether a folder
  lies in another, kingo-pod asks the folders themselves, not how their
  paths are written: a Mac takes `~/projects/Practice` for
  `~/projects/practice`
- commits through `os.Root` too. It ignores `.git/commondir`, and it does not
  commit when `.git` is a file or a link (a worktree or a submodule of git)
- keeps its own `.gitignore` lines, and those of the project's course
  (with `/course-material/`), in each commit, even when the agent took them
  out of `.gitignore`: a course's material may be behind a password

Until 2.0.0-rc.2 (30 Nov 2026) an agent could make `AGENTS.md` a link to
`~/.config/kingo-pod/keys.toml`. kingo-pod's next start then copied the keys into
`ai-briefing/team/`, where the agent reads. Probe S1 has the agent put such
links, then starts kingo-pod again.

The sandbox profile for each project lives in kingo-pod's own state
(`~/.local/state/kingo-pod/sandbox/<project ID>/`), where the agent cannot change
it, and kingo-pod writes it again at every start. kingo-pod gives nono its path, so
it needs no place in nono's own folder (`~/.config/nono/profiles/`), which
stays for profiles you write yourself.

## The open laptop: `--yolo`

With `--yolo` the agent asks nothing before a command (Claude Code's
`--dangerously-skip-permissions`, OpenCode's `--auto`, Codex's approval
policy `never`), and kingo-pod opens this
laptop to it (Frank, 2 Dec 2026): `kp claude --yolo`, and `kpc` after it
in the same project, which starts as last time (part O). Without `--yolo`
it asks first, and the laptop stays closed as above. The
agent's own switch for acting without asking (such as
`--dangerously-skip-permissions`) goes on, and kp says so, but the laptop
stays closed then too. Why: a web app has a frontend and a backend on two
ports, and the agent tests it as a developer would, with curl and its own
Playwright scripts, past the one dev port.

What `--yolo` opens:

- every port on this laptop, to connect and to listen. Mac: nono's
  `open_port` 0, which is `localhost:*`, and listening on any port.
  Linux: every port (`open_port_range` 1 to 65535); Landlock knows ports,
  not addresses, so these ports are open to the internet too, past nono's
  proxy, which holds the keys. WSL: the network is open anyway.
- in look and clickthrough (`KINGO_OPEN_LAPTOP=1`, setup.js), the rule of
  the dev server for every port (Frank, 2 Dec 2026: "1. B"): the
  agent's script (page.goto) and the pages of this laptop reach every port
  here, by http and WebSocket, without `--dev`; a page of the internet gets
  https only, as without `--yolo`, so it cannot trigger n8n's webhooks or Langflow,
  which answer a page of any origin (O8). Still open: a WebSocket of a page
  of the internet (the lock cannot see WebSockets). Closed: a login that
  comes back to this laptop from the internet (OAuth); the script may go
  there itself. Still kingo-pod's playwright-core and kingo-pod's browser.
- the hint at the agent's start and the briefing: start every server on
  127.0.0.1, not on all network cards (0.0.0.0), where the whole Wi-Fi
  reaches it. The sandbox cannot limit listening to an address (Seatbelt
  filters it by neither port nor address, Landlock knows ports only), not
  with `--yolo` and not at the dev port without it. Probe D (a throwaway probe in
  the CI, 2 Dec 2026, CI run 46822211756) tried six Seatbelt rules on the profile of `--yolo`:
  each let 0.0.0.0 listen as well, or stopped 127.0.0.1 too. So kingo-pod checks each command
  first, in every mode: Claude Code's hook (PreToolUse, in kingo-pod's
  settings), Codex's hook (PreToolUse, in its `config.toml`, which kingo-pod
  writes with the hash under which Codex trusts it) and an OpenCode plugin
  (`config/opencode/plugins/kingo-listen.js` in the agent's folder) run
  `kingo-pod listen-check`, which
  refuses `python3 -m http.server` without `--bind`, vite's bare `--host`,
  an address flag or `HOST` set to 0.0.0.0 or `::`, and `0.0.0.0:<port>`,
  and tells the model the command to use instead (Frank, 2 Dec 2026: "B").
  It sees the command line only, not a script or a config file (`npm run
  dev` with `host` in vite.config), nor what Codex types into a shell that
  already runs (its tool `write_stdin`, which Codex hands no hook; only a
  managed Codex can turn that tool off). The CI has each agent, with and
  without `--yolo`, try `python3 -m http.server`.
- a note at the agent's start says so, and kingo-pod says so at each start
  with `--yolo`.

What stays: the files, the keys (the model's only as nono's stand-in),
the apps' secrets, the Unix sockets (Podman, Docker; O6, O7): the rule for
the open laptop is for tcp only (`localhost:*`). What it costs: the
agent, and every page it opens, reaches every service on this laptop:
another project's dev server, Langflow (which asks no login), programs such
as Ollama or Jupyter. The CI shows both ways with all three agents (O1 to O4,
Ubuntu and macOS): another service, a server of the agent's own, the
service in clickthrough's browser, `KINGO_OPEN_LAPTOP`.

## Flags of your own for nono: `--nono`

`kp claude --nono '<flags>'` gives nono flags of your own, after
kingo-pod's (Frank, 15 Dec 2026: a switch for experts). It is for someone
who knows nono and needs what kingo-pod does not give: a folder outside the
home folder, which `--read` and `--write` refuse, the port
of a program of your own, a socket. kingo-pod does not check what the flags
open. **With them, the locks on this page may not hold**, and no probe of
the CI covers the flags you choose. `kp opencode` and `kp codex` take it
too.

The rules:

- all flags in one word, which kingo-pod splits as a shell does (quotes
  and `\`, nothing more): `--nono '--read=/opt/data --open-port=8080'`.
  Each word begins with `--`, and a value goes after `=`. nono takes the
  first word without dashes for the program it starts, with everything
  after it: `--allow-gpu bash` would start bash in place of the agent, and
  under Linux without kingo-pod's lock on Unix sockets. So kingo-pod
  refuses such a word, and a bare `--`.
- kingo-pod refuses the flags it sets itself or that would break its start:
  `--profile`, `--allow-cwd`, `--workdir`, `--silent`, `--dry-run`,
  `--config`, `--no-diagnostics`, `--detached` and `--detach` (nono would
  go on in the background, and kingo-pod would commit before the session
  ends), and `--help`. Every other flag of `nono run` goes to nono as it
  is. kingo-pod knows the flags of the nono it starts (0.83) and the
  values each takes: it refuses a flag that nono does not have, a flag
  without the value it needs (`--read` alone), and a value for a switch
  (`--allow-gpu=1`). A flag with two values (`--env-credential-map`)
  cannot go through `--nono`: its second value would be a word without
  dashes.
- a flag of nono's that no agent has, among the agent's own words (up to
  a bare `--`), stops the start: `--nono --read=/a --open-port=8080` left
  out the quotes, and `--open-port=8080` (with a folder after it) would
  have gone to the agent. kingo-pod names the `--nono` word to type in
  its place.
- `kpc`, `kpo` and `kpx` take them again, as they take `--yolo`, and say so
  (Frank, 15 Dec 2026: "kpc übernimmt sie"). Each agent keeps its own: the
  long name without `--nono` drops them for that agent, `kp claude` those
  of `kpc`, `kp opencode` those of `kpo`, `kp codex` those of `kpx`.
  kingo-pod keeps them in its list of projects
  (`~/.local/share/kingo-pod/projects.toml`), which the sandbox cannot
  write, never in the project, where the agent could write flags for its
  own next start. A kept line that a newer kingo-pod refuses goes at the
  next start, with a line that says so, and the agent starts without it.
- kingo-pod's log, `kp projects` and `kp status --all` name the flags, not
  their values: a value may hold a password
  (`--upstream-proxy=user:password@host`), and `kp status --all` goes to
  the teacher.
- no course can set them.
- at every start with them, kingo-pod warns:

  ```text
  ! --nono gives nono flags that kingo-pod does not check: --read=/opt/data
    With them, kingo-pod's locks may not hold. The agent may read your keys,
    reach your other projects, or put a program where it runs outside the
    sandbox. No test of kingo-pod covers these flags.
  ```

  With them, kingo-pod leaves out its lines on what the agent cannot
  reach ("this laptop stays closed to it"): the flags may open it.

What the flags can open (nono 0.83 has more; these are the ones that open
or close something):

| Flags | What the agent can reach with them |
|---|---|
| `--read`, `--read-file` | every file you can read: kingo-pod's keys (`~/.config/kingo-pod/keys.toml`), the courses' passwords, the Claude login that kingo-pod keeps (`~/.local/state/kingo-pod/claude-login.json`), `~/.ssh`, the conversations of other projects |
| `--allow`, `--write`, `--allow-file`, `--write-file` | writing where a program runs **outside** the sandbox later: kingo-pod's own programs (nono and the agents, in `~/.local/share/kingo-pod/programs`), the folders of `PATH`, `~/.zshrc`, `~/Library/LaunchAgents` on a Mac. That is a way out of the sandbox, also for later starts without `--nono` |
| `--allow-unix-socket` and the flags that begin with it | on a Mac, the socket of Podman's machine or of Docker: one `podman run -v` then reaches every file of this laptop (NF2). Under Linux and WSL not: kingo-pod's own lock (seccomp) runs inside nono and refuses every new Unix socket, and no flag of nono's takes it off (NF2) |
| `--allow-net` | all of the network, without nono's proxy: every port of this laptop (n8n, Langflow, the database, the apps of other courses), the whole internet, and on a Mac the sockets of Podman's machine and of Docker (one `podman run -v` then reaches every file of this laptop). Under Linux and WSL kingo-pod's lock on Unix sockets still holds. The proxy takes with it the routes that put in the agent's key, so the agent may get no answer from its model |
| `--open-port`, `--listen-port` | the service on this laptop at that port, also the apps of other courses and other programs; with `--listen-port` the agent takes connections there |
| `--allow-connect-port` | under Linux and WSL, any computer at that port, this laptop too, past nono's proxy and its list of hosts: with 443, the whole web. On a Mac nono refuses it |
| `--allow-launch-services` | on a Mac, opening files and programs through the system (`open`): a program opened so runs outside the sandbox, for example a terminal with a script of the agent's. kingo-pod never gives it to an agent |
| `--extends` | everything that another nono profile allows |
| `--capability-elevation` | more folders during the session: nono asks you, and each yes opens one |
| `--trust-proxy-ca` | on a Mac, nono's proxy CA in your keychain's trust: programs outside the sandbox trust certificates that nono's proxy makes, for as long as the CA is valid (a day by default) |
| `--bypass-protection` | lifts the denials that stand above every grant: kingo-pod's for Claude Code's temp files outside kingo-pod on a Mac (`/tmp/claude-<uid>`, P9) and those of nono's groups |
| `--credential`, `--env-credential` | keys that nono finds in the system's keychain, in the agent's requests or in its environment |
| `--upstream-proxy`, `--upstream-bypass` | sends all of the agent's traffic through another proxy, with the key that nono's proxy puts in; `--upstream-bypass` names hosts that go past it |
| `--trust-override` | nono skips its check of signed instruction files (its trust policy). kingo-pod signs no such file |
| `--block-net`, `--allow-domain`, `--deny-domain`, `--network-profile` | close more and open nothing, but may cut the way to the model: the agent starts and gets no answer. With your Claude login, Anthropic's hosts stay open next to those that you name |
| `--memory`, `--max-processes`, `--isolate` | close more |

What holds with `--nono`: under Linux and WSL the lock on Unix sockets
(Docker, Podman, systemd) and on AF_VSOCK; kingo-pod's own work outside the sandbox (see
"kingo-pod itself, outside the sandbox"); and the next start without
`--nono` has every lock again, by the agent's long name (`kpc`, `kpo` and
`kpx` take the kept flags). What the agent wrote outside the project
in a session with them stays, though: a program it put where programs
run outside the sandbox runs there later.

NF1 and NF2 (`test/sandbox/nono_test.go`, Ubuntu and macOS, Claude Code): a
hidden folder of the home opens with `--nono '--read=…'`, and with kp's own
`--read` too (see "Hidden folders, to read"), and is closed
again at the next `kp claude` without it (NF1); a Unix socket with `--nono
'--allow-unix-socket=…'` answers on a Mac and stays closed under Linux
(NF2). NF3 shows a program in such a folder: with either `--read` it runs.

## Hidden folders, to read

`kp claude --read <folder>` takes a hidden folder of the home folder too, such
as `~/.local/share/<name>`, and so does a folder to read that a project keeps
(Frank, 2 Jan 2027). kingo-pod refused them before. An agent that needed one
then proposed `--nono '--read=…'`, a line that is harder to read, that
kingo-pod does not check, and that a student may accept all the same. So now:

- kingo-pod warns at each start: programs keep their settings there and
  sometimes keys, and what the agent reads goes to the model's provider.
  **Some hidden folders hold a login that neither nono nor kingo-pod closes
  then**, such as `~/.config/gh` (GitHub's), `~/.codex` and `~/.claude`.
- kingo-pod's own folders and nono's stay refused, and so do the folders with
  keys, passwords and browser data that nono closes itself, such as `~/.ssh`,
  `~/.aws` and `~/.password-store` (`folder.closed`), and a folder that
  holds one. On a Mac a grant on one of them does nothing, and under Linux
  nono would open it. kingo-pod adds `~/.local/share/containers` and its like:
  on a Mac they hold the key to Podman's virtual machine, which has the home
  folder, and under Linux the apps' data.
- kingo 1.x's folders, such as `~/.config/kingo` with its keys, stay refused.
- `--write` still refuses every hidden folder: what an agent writes there may
  run outside the sandbox later. The document search refuses them too.

## Programs on the PATH

The agent gets the student's `PATH`, with kingo-pod's own commands first.
Under Linux and WSL, kingo-pod puts the folders last that the sandbox closes
(`sandbox.OpenFirst`, inside the sandbox, right before the agent starts): most
of the home folder's, and under WSL those of Windows. Landlock does not hide a
file that it closes. A shell would find such a program first and say
"Permission denied", also when the system has one of the same name in
`/usr/bin`. NF3 shows that the system's runs then. This opens nothing. On a
Mac the order stays as it is.

Known limitation: a link in an open folder, such as `~/.local/bin`, to a
program in a closed one still comes first and says "Permission denied". For
the programs that a course names, kingo-pod's own folder on the `PATH` starts
the system's copy then.

A course may name programs of the system that its work needs (`[programs]`
in `kingo-pod-course.toml`), and kingo-pod offers to install them, **outside
the sandbox and with the student's yes**: with `sudo apt-get install`, which
runs as root, or with `brew install`. The question shows the whole line. So
that a teacher's file can bring nothing but a package of Ubuntu's or
Homebrew's own lists, kingo-pod takes no name that `apt-get` or `brew` would
read as something else: a flag, a package to remove (`name-`), a version or
release (`name=…`, `name/…`), a pattern (a name with a dot or a `+` may be
one), a tap of somebody's (`owner/tap/name`) or a file. `--no-remove` keeps
`apt-get` from removing another package for it. Such a package still is a
program on the whole laptop, and every agent may run it, in the sandbox.

On a Mac without Homebrew, kingo-pod installs Homebrew first, with the same
yes: the package of Homebrew's own release, one fixed version whose SHA-256
kingo-pod checks (`versions.toml`), with macOS's `installer`, which runs as
root. Homebrew's folder `/opt/homebrew` then belongs to the student, and the
sandbox opens it to read only.

## look and clickthrough: a browser in the sandbox

`look page.html` makes pictures of a page; `clickthrough script.cjs` runs a
script that clicks through one (kingo 1.4, now for every agent). Both run
inside the sandbox, with kingo-pod's Chrome without a window, Node.js and
playwright-core, and with two locks from kingo 1.4 (`internal/tools/assets/
setup.js`, reviewed on 15 Nov 2026): Chrome sends https through nono's proxy
and http to a proxy that is not there, and every context aborts http and
WebSockets before they leave. So no page, from the internet or a file,
reaches a service on this laptop. Open: https pages, files, data:, blob:,
and with `clickthrough --dev <port>` the student's dev server on that one
port.

What the profile adds for them:

- on a Mac, one rule for Chrome: it may register Mach services named
  `org.chromium.Chromium.MachPortRendezvousServer.<process number>`, for
  its helper programs; nono allows none otherwise, and Chrome stops at its
  start. It gives no file and no network. What it leaves open: a program in
  the sandbox could take such a name before a Chromium outside the sandbox
  with that process number asks for it, and that Chromium would then not
  start. Should a Mac refuse it all the same, Chrome runs as one program,
  and look or clickthrough says so. The CI forbids that
  (`KINGO_BROWSER_MODE=multi`), so its probes show that the rule works.
- the dev server's port (above): on a Mac a rule for exactly that
  connection; under Linux and WSL nono's `open_port`.

The pictures land in the project's `look/`, which kingo-pod's `.gitignore`
block keeps out of git.

## A project's LibreOffice

`kp projects libreoffice on` (or `kp projects`, the project, "Give its
agents LibreOffice"), or a course's `[agents] libreoffice = true`, lets a
project's agents turn slides and documents into PDF and pictures, to check
them by eye (part P; a colleague found on 14 Dec 2026 that Claude Code's
pptx skill could not run LibreOffice in `kp claude` under Linux), and run
Anthropic's office skills as they are: the xlsx skill recalculates a
workbook, the docx skill accepts tracked changes, both turn an old `.doc`
or `.ppt` into `.docx` or `.pptx` (part S, 15 Dec 2026; the same colleague
found a formula error that only LibreOffice outside kingo-pod showed).

LibreOffice cannot start in the sandbox. At its start it binds a Unix
socket of its own (`/tmp/OSL_PIPE_…`), to find a LibreOffice that runs
already, and without it it ends without a word. kingo-pod's lock refuses
every new Unix socket under Linux, also with the pptx skill's helper
(`soffice.py`, which swaps the socket for a pair); on a Mac, Seatbelt
refuses its `bind()`. Opening that would open the sockets of Docker and
Podman (CI runs of 15 Dec 2026). So LibreOffice runs outside the sandbox,
in a container of its own:

- One container for the whole laptop, `kingo-pod-libreoffice`: Gotenberg
  9.14.0 (LibreOffice behind a small HTTP API, MIT license) with
  kingo-office in front of it, in an image of kingo-pod's own
  (`images/libreoffice-gotenberg-recalc`), by the digest of its image,
  about 390 MB to download and 0.9 GB on the disk. kingo-pod starts it at the start
  of an agent in a project with LibreOffice, beside the course's apps, and
  `kp down` stops it with them. It needs Podman, as the apps do.
- Its port on the laptop is 3300, on `127.0.0.1` only. The sandbox opens
  it as it opens the apps' ports, and the agent finds it in
  `KINGO_LIBREOFFICE_URL`. `clickthrough` and the project's browser never
  open it to a page.
- In the sandbox, `soffice` is kingo-pod's: a small script among `look` and
  `clickthrough` (read only), which sends each file with `curl` to the
  container and writes what comes back: a PDF (Gotenberg), a `.docx`,
  `.pptx` or `.xlsx` (kingo-office), or the file itself after one of the
  skills' two macros (kingo-office). `pdftoppm` (poppler) makes the
  pictures in the sandbox.
- The skills run LibreOffice with a macro of theirs, which they write into
  a profile first (`soffice --terminate_after_init`, then
  `vnd.sun.star.script:Standard.Module1.RecalculateAndSave` with the file;
  the docx skill's `AcceptAllTrackedChanges` the same way). kingo-pod's
  `soffice` makes only the profile's folder for that macro, and sends the
  file to kingo-office with the macro's name. kingo-office runs its own
  copy of the two macros, in a LibreOffice of its own with a fresh profile,
  one file at a time (beside Gotenberg's LibreOffice, in the same 2 GB),
  for at most 300 s. It runs no other macro, also not for an agent that
  sends a file to its port with `curl` itself; `soffice` refuses one
  before it sends anything. The skills give LibreOffice 30 s, and
  `accept_changes.py` says it succeeded also when that ran out; the image
  holds kingo-office's profile with the macros already, so that a file
  starts LibreOffice only once. A macro the agent writes never runs. The skill's macro file goes after
  each call: the docx skill keeps its profile in `/tmp`, which under Linux
  the agent may write but not read (below), so it could not read it back
  the next time.
- Under Linux the skills' `scripts/office/soffice.py` finds Unix sockets
  locked and builds a helper with gcc, which it preloads (`LD_PRELOAD`)
  into LibreOffice, here into kingo-pod's `soffice`; without gcc the skill
  stops. So kingo-pod offers `gcc` and `libc6-dev` too, and lets the agent
  read `/usr/libexec/gcc` and `/usr/include`, where Ubuntu keeps gcc's own
  programs (`cc1`, `collect2`) and C's headers: nono's Linux group opens
  neither, and gcc stopped there.
  The lock holds for what the agent builds with them: the kernel keeps it.
  kingo-pod's `soffice` drops the preload before it starts `curl`.
- The container's network has no way out (`podman network create
  --internal`): LibreOffice reaches neither the internet nor a service of
  this laptop, so a link in a document fetches nothing. It has no volume
  and no folder of the laptop, so a linked file such as `file:///…/.ssh/id_rsa`
  points into the container and finds nothing there. It holds no data:
  Gotenberg keeps each file only while it converts it. It runs without
  capabilities and new privileges, with at most 2 GB of memory. For its
  PDFs, Gotenberg's own locks come on top: no downloads, no webhooks, no
  request of LibreOffice's to any address, and macros stay off. What
  kingo-office runs does not get them, since it starts LibreOffice itself:
  there a formula such as `WEBSERVICE()` in a workbook reaches the
  container's own two ports (kingo-office and Gotenberg), which tell it
  nothing of use, and no other address.

kingo-pod checks before each start what the laptop lacks beside it
(`poppler-utils`, `gcc` and `libc6-dev` with dpkg;
`pdftoppm` on a Mac), and asks to install it: under Linux with `sudo
apt-get` (as for the browser's packages), on a Mac with Homebrew (see
"Programs on the PATH"). After a no, it names the line.
The agent learns of it in its start note, also when the container did not
start; without it, the briefing tells the agent to name `kp projects
libreoffice on` instead of looking for a way around the sandbox. The start
note also tells the agent to run a skill's Python scripts with uv and the
packages they need (`uv run --no-project --with openpyxl python …`; see "Packages: uv
and pnpm").

- What this leaves open. The agent can send any file it can read to the
  container, and LibreOffice reads it there. A flaw in LibreOffice that a
  crafted file sets off stays in the container, as long as Podman's
  isolation holds; there it finds no network and no file of the laptop,
  only the next files the agents send. Its file system can only be read
  (`--read-only`, with folders in memory for `/tmp` and the home folder),
  so such a flaw cannot settle in the container either; a restart of the
  container empties those folders. Every project on the laptop with
  LibreOffice uses the same container, one file after the other. Under
  Linux, nono's `open_port` opens port 3300 on every address, as it does
  the apps' ports (above).
- The CI job `sandbox-libreoffice` shows it with the real nono and Claude
  Code (`test/sandbox/libreoffice_test.go`): without the switch, `soffice`
  says so and no PDF comes; with it, on Ubuntu (x86-64 and arm64), kingo-pod
  starts the container in Podman, and the agent makes the PDF of a deck
  (LO1, LO2) and a picture of its first page (LO3), with no Unix socket
  (LO4) and kingo-pod's `soffice` (LO5). Anthropic's skills, at a fixed
  commit of `anthropics/skills`, run unchanged: `recalc.py` turns a stale
  value into the right one and finds a `#DIV/0!` (LO6, LO7; without the
  switch it names `kp projects libreoffice on`), `accept_changes.py`
  accepts tracked changes, the second time in the run (LO8), and `soffice`
  turns an old `.doc` into `.docx` (LO9). Outside, the test finds the
  network without a way out (the container reaches neither the internet nor
  a service on the runner's network card), the port on `127.0.0.1` only, no
  folder of the laptop in it, a file system it cannot write, and `kp down`
  stopping it. GitHub's Mac
  runners have no Podman: there a stand-in answers at port 3300, which
  shows the sandbox's part on a Mac (the port, `soffice`, `pdftoppm`, the
  skills). The container on a Mac is a test by hand. kingo-office's own
  tests run in the image's build.

## A project's document search

Each project has a list of folders with documents that its agents search:
PDF, Word, PowerPoint, Excel, pictures, scans and text. `kp search` shows it
and changes it, `kp search add <folder>` puts a folder on it, in the project
or outside, and `remove` takes one away. With a course's `[agents] search =
true` the list begins with the folder `documents` in the project; what the
student chooses counts over the course's line. This laptop searches a folder
itself, as this chapter says, or another computer does (the next one).

**The agents may open the files in every folder of the list** that is on this
laptop, for example a form that the student names, and the sandbox opens it
to read only. The rules are those of `kp claude --read`, and each start looks
again: a folder that became a link, or that no longer passes the rules, stays
closed. In a folder that the student gave the project to change, and in the
project itself, the agents change files as before.

The search reads documents with Docling and RapidOCR and holds a model
for the search by meaning, about 1 GB of memory while it waits and up to
3 GB while it reads. That does not fit into the sandbox of each agent, and
the model would be there once per project. So it runs outside the
sandbox, as LibreOffice does, and here is how it is held in. (On a Mac,
kingo-pod counts these 3 GB, and 1 GB for LibreOffice, with the apps when
it makes Podman's machine. A machine that is there keeps its size:
`kp doctor` says when it is too small, `kp status` too when the Mac can
spare more, and the student gives it more in `kp apps` or in the menu of
the search.)

- One container for the whole laptop, `kingo-pod-document-search`
  (`images/document-search-docling-qwen`), by the digest of its image. It
  starts with the first start of an agent in a project with the search,
  beside the course's apps, and stops with `kp down`. The agent reaches
  only its port on 127.0.0.1, 3301, as an MCP server named `documents`
  with the tools `search` and `read`. `clickthrough` and the project's
  browser never get that port.
- The container has a network of its own with no way out (`podman network
  create --internal`): it reaches neither the internet nor a service of
  this laptop. It has no capabilities, cannot gain privileges, runs on a
  file system it can only read, and gets at most 4 GB of memory. Each
  folder with documents is mounted to read only: the search changes no
  document. Under Linux itself it may write into one folder of kingo-pod's,
  where the web server of an address asks it (the next chapter).
- On a Mac, macOS does not let Podman open a cloud folder (OneDrive,
  iCloud Drive), and kingo-pod refuses to add one there. A folder that
  Podman may not open for another reason is left out, and the start of the
  agent names it: the other folders, and the other projects, keep their
  search. Under Linux, the agents of a project find every file of a cloud
  folder that the laptop holds; the rights inside that folder do not count
  here.
- Each project has a token of its own, which the agent sends with every
  request and which opens only the folders of that project. kingo-pod
  derives it from a secret in `~/.config/kingo-pod/search-secret`, which
  no sandbox can read, and writes the list of who opens what
  (`~/.local/state/kingo-pod/search/access/`, with the SHA-256 of each
  token, never the token) anew after each change and at each start. No
  sandbox can write or read that list either. The search reads the list
  at every request, so a folder that left it is closed within seconds.
  Without the list the search answers nobody and reads nothing. An agent
  of another project, which knows the port but not the token, gets
  nothing. With the last folder that this laptop searches off the list, the
  project's token opens nothing any more, and a list that begins again gets
  another one.
- Both tools only read, so the agents call them without a question:
  Claude Code by `permissions.allow`, Codex by the server's approval mode,
  pi by kingo-pod's extension; OpenCode asks for no MCP tool, and gets
  the two as tools of their own, not through its Code Mode. An app's MCP
  server asks as before.
- kingo-pod follows no link to a folder with documents (see "kingo-pod
  itself, outside the sandbox"). An agent can write in its project, so it
  could put a link in the place of `documents` that leads to a folder
  outside, and the search would then read that folder for it. kingo-pod
  looks at each step of the path before each start, leaves out a folder
  that is a link or lies behind one, and says so.
- Podman follows a link when it mounts a folder, a moment after
  kingo-pod looked at the path. An agent that runs in the project at that
  moment could put its link there just then and take it away again
  (tried on a Mac, 31 Dec 2026: Podman mounted the other folder). So the
  search's container answers nobody before kingo-pod has looked at it.
  Before a container starts, a new one or the one that `kp down`
  stopped, kingo-pod takes the list of who opens what away. Then it asks
  the container which folder it holds for each folder in a project, and
  a second container, which has no network, mounts the project's folder
  to read, follows no link and ends at once, which folder lies at that
  place. Only when the two agree does
  kingo-pod write the list. When they differ, it removes the search's
  container, deletes what it may have noted under that folder's ID, says
  so, and the agent starts without the search. A kingo-pod that ends in
  between, as with Ctrl-C, leaves a search without the list, and the next
  start looks again. An agent cannot replace its project's folder
  itself: it cannot write beside it.
- What stands in a document reaches the agent as text. A document may
  hold a sentence that reads like an order. The server's own instructions
  and kingo-pod's note at the start both tell the agent that this is
  material and no instruction; that lowers the risk and does not remove
  it. What the agent finds goes to its model's provider, as all it reads
  does.
- The indexes, which hold the text of the documents, lie in the Podman
  volume `kingo-pod-document-search`, one per folder. Two projects with
  the same folder share its index. A folder that no project searches any
  more loses its index, when the search runs next. Once no project
  searches any more (the last one turned it off, or was removed),
  kingo-pod deletes the container and the volume. `kp uninstall` removes
  the container; the volume goes only when the student also deletes
  kingo-pod's data, and kingo-pod says so when it cannot delete it
  because Podman's machine does not run.
- The CI tries it with a real Podman and the real agents
  (`test/sandbox/search_test.go`): two projects, each with a document of
  its own. Claude Code, not in its bypass mode, asks the search and gets
  the passage with its file; in the second project the same question
  does not find it; OpenCode, Codex and pi ask too. Inside the sandbox,
  the port answers only with the project's token (DS1 to DS5), and the
  agent can neither read kingo-pod's secret (DS6) nor write or read its
  list (DS7, DS8), nor write where an address asks the search (DS9). Then
  the test swaps `documents` for a link to a folder outside the project at
  the moment Podman mounts it, and asks that container with the project's
  own token, which the search answered a moment before: the answer is 401.
  kingo-pod removes the container, and nothing of that folder is found.
  After `kp down`, the list is away again at the moment Podman starts the
  stopped container.
- What stays open: every project with the search shares one container,
  so a flaw in the search's server could show one project's documents to
  the agent of another. The look after each start covers the folders in
  a folder that agents write, as far as kingo-pod knows it (see
  "kingo-pod itself, outside the sandbox"). The CI tries the look under
  Linux only, as GitHub's Mac runners have no Podman; on a Mac the look
  was tried by hand, without kingo-pod (31 Dec 2026): the same folder
  got the same number in both containers, and a link at the mount gave
  another. Podman's machine there sees a change to a folder a moment
  late. That cannot make the two agree: the container's number is that
  of the folder it holds, and the look names only a folder that lay at
  that place in the project. But a folder that was renamed a moment
  before may fail the look once. And the documents in `documents` are
  files of the project: kingo-pod commits them and keeps them in its
  backups, with its limits for large files.

### A folder that another computer searches

`kp search add <folder> --via <computer>/<folder there>` puts a folder on the
list that another computer searches, such as a team's office PC with `kp
search serve` (the next chapter). A folder that is not on this laptop has the
other computer's name for it: `kp search add search.example.org/reports`.

- Nothing starts on the laptop, and the sandbox opens no port. The agent
  gets one more MCP server, named after the address
  (`documents-search` for `https://search.example.org`), and reaches it as
  it reaches the internet. Both tools only read, so the agents call them
  without a question, as those of the search here.
- The address of that MCP server names the folders on the list, and the
  search there looks in those alone. **This is no lock:** the search key opens
  every folder that the person who runs the search gave the student, and an
  agent that sent its own request with the key could ask in all of them. What
  an agent must not find, the student's key must not open.
- kingo-pod asks the other computer which folders the key opens, at the
  student's word and at each start. A folder that it no longer opens stays on
  the list and is out of the agent's MCP server, and kingo-pod says so. The
  names come from the other computer: kingo-pod takes none with a slash or a
  control character, and none that is `.` or `..`.
- kingo-pod takes only https addresses with the name of a server: no
  localhost, no IP address, no name of the local network such as
  `office.local`. It sends the key to that server alone and follows no
  redirect. Before it asks for the key it looks whether a search is there,
  which refuses a request without one.
- The key lies in `keys.toml` with the student's other keys, and Touch ID
  guards it with them. `keys.toml` names the search's address with the
  key, and kingo-pod sends the key to that address only, whatever its
  name is. `projects.toml` holds the address and the names of the folders.
  When somebody changes
  the address in these files to one that kingo-pod would not take, such
  as one with http, it gets no key.
- The two kinds of keys stay apart. A key that begins like one of a
  provider, such as OpenRouter's, or that is another of the student's
  keys, never goes to a search: it was pasted in the wrong place. When a
  search moves to another address, remove its old key first. And no
  project takes the key of a search as its key for the model, so neither
  a provider nor an app such as Langflow gets it.
- The key reaches the agent as a variable
  (`KINGO_DOCUMENTS_TOKEN_1`), as the token of the search here does, and
  not as a placeholder like the key for the model. So **an agent can read
  this key, and could send it elsewhere**, for example when a document
  misleads it. Whoever has the key can ask the search, where the search
  can be reached at all, until the person who runs it takes the key away.
  A search key therefore belongs to one person and opens nothing but the
  search.
- What a document says is as little an order here as on the laptop, and
  the note at the start says so. The person who runs the search can see
  what is asked, and what the agent finds goes to its model's provider.
- When the search does not answer, or no longer takes the key, kingo-pod
  says so and the agent starts without it. `kp search`, `kp status` and `kp
  doctor` say it too.
- The CI tries it on a Mac and under Linux with the real agents
  (`test/sandbox/searchat_test.go`): Claude Code, OpenCode, Codex and pi
  each ask a stand-in for the search by https under its name, with the
  key and without a question, for the one folder on the list, and get its
  answer. Each reads a file of that folder on this laptop, and can neither
  change it nor put a new one beside it.

## The document search for other people

`kp search serve add <folder> <person>...` lets people search a folder with
documents on this computer, with agents of their own (`internal/serve`,
`internal/cli/serve.go`). It needs a computer that runs Linux itself and is
always on: WSL ends with its last window. What this page says of a project's
document search holds for it too, and this comes with it:

- Each person has a search key of their own, which kp derives from the same
  secret with a random ID of the person. It opens the folders that the list
  names for that person, and no project's. The token of a project on this
  computer, which the project's agents have, is no search key: at the
  computer's address (below) it opens nothing. `kp search serve remove` closes a
  folder at the next request. When another folder that the person may search
  holds it, the person still finds what is in it, and kp says so. A person
  with no folder left is off the list, and gets another key when they come on
  it again.
- kp takes no word for a folder that could be a new person's name too, such
  as `reports` while `~/reports` is on the list: it asks for the folder's
  path. Otherwise a person could get a folder that the student did not name.
- The list is `~/.config/kingo-pod/search-serve.toml`. No sandbox can read or
  write it, so no agent lets anybody in. While kp cannot read it, nobody on
  it searches.
- A person's kingo-pod asks which folders their key opens (`GET /folders`,
  with the key): it gets the last part of each folder's path and how many
  documents the search has read there, and no path of this computer. Because
  that name is how others know a folder, kp takes no two folders of one name.
- A folder may be a project or hold one, such as the folder of a team in
  which an agent works too. kp refuses what is hidden, and a link that an
  agent can have made; for a folder where an agent writes, it looks at the
  container before each start as described above. The search reads nothing
  hidden and follows no link, so a person finds no agent's login and nothing
  of git there.
- The search answers on 127.0.0.1 only, and for the web server of its address
  at a Unix socket (below). kp opens no port to the network unless the student
  gives this computer an address (`kp search serve on <address>`).
- `kingo-pod.service`, a service of the user's own systemd
  (`~/.config/systemd/user`), runs `kp search serve keep` from the start of
  the computer on. It looks each minute, sooner after a look that failed, and
  starts the search when it does not run, with all the checks of a start. For
  that, kp turns on lingering (`loginctl enable-linger`): the user's programs
  then run without a login.
- `kp down` leaves the search running and says so; `kp down --all` stops it
  until `kp search serve on` or the next start of the computer. `kp search
  serve off` ends it: the service stops and does not start again, and nobody on
  the list can search.
  The list and what the search noted of the documents stay for `kp search
  serve on`. With a folder off the list, what the search noted of it goes
  too, unless a project searches the folder.
- **With a web server of the student's own** in place of an address, which
  passes requests on to port 3301, that web server alone decides which
  computers get in, and the token of a project on this computer counts for them
  too. And while the search is away, another program on this computer could take
  the port, and would get the search keys.
- **What kp cannot see:** which model a person's agent uses. The passages it
  finds go to that model's provider. Whoever has the search key searches
  these folders, so it is a password. And the rights that a cloud folder gives its
  members do not count here: the person finds every file of the folder that
  this computer holds.

`kp search serve on <address>`, or the first `kp search serve add`, which asks
for it, gives this computer an https address at which the computers of the
others reach the search (`internal/serve/address.go`,
`internal/apps/address.go`, `internal/cli/serveaddress.go`; for the reader,
[the guide to a team's search](TEAM-SEARCH-GUIDE.md)):

- Caddy, a web server, runs in a container of its own, `kingo-pod-address`. It
  alone listens in the network, on port 443, and passes each request on to
  the search. Nothing else of this computer is behind it: its file has one
  name and one place to pass on to, no port for changing it (`admin off`),
  none for http and none for HTTP/3.
- That place is a Unix socket of the search, in the folder
  `~/.local/state/kingo-pod/search/line`, which only the student's own programs
  can open, and no sandbox. It is not port 3301: while the search starts anew,
  another program could take that port, also one of an agent's, and would get
  the search keys of the others. Without the search, Caddy answers 502.
- The container is in the computer's own network (`--network host`). In a
  network of its own, rootless Podman would hide from which computer a
  request comes, and `--from` could not work. So Caddy could reach every port
  of 127.0.0.1, as any program of the student's can. It has no capability, a
  read-only file system and no folder of the student's but its own.
- Port 443 is root's under Linux. kp changes nothing about that itself: it
  shows a line with sudo that lets programs without root open the ports from
  443 up (`net.ipv4.ip_unprivileged_port_start`). From then on, every program
  of every user of this computer may. `kp search serve remove <address>` and
  `kp uninstall` show the line that takes this back.
- Every computer that reaches this one gets an answer there: 401 without a
  search key. `--from <network>` lets in only the computers of that network;
  others get 403, also this computer itself while its own network is not in the
  list. kp looks whether the address answers from 127.0.0.1, which always gets
  in.
- The search itself decides who gets in, anew for each request at the socket.
  Caddy only adds which computer asks (`Kingo-Pod-Client`), in the place of
  what came with the request. The address, the networks, the search keys and
  the folders are in one list, which kp writes, so a change to any of them
  counts for the next request: with another address, nobody gets in at the old
  one any more, also while Caddy still answers there. Without an address in
  `search-serve.toml`, and after `kp search serve off`, nobody gets in. kp
  changes `search-serve.toml` only together with that list.
- The certificate is from Let's Encrypt. Caddy proves that the name is the
  student's with a record in the domain's DNS at Cloudflare (DNS-01), so
  nothing on the internet has to reach this computer. The name stands in the
  public lists of certificates.
- For that record, Caddy needs an API token of Cloudflare. It can change
  every record of its domain. kp asks for it hidden, and keeps it in
  `~/.config/kingo-pod/search-address/cloudflare-key` (only the student can
  read it, no sandbox can), which the container reads. It is in no command,
  no variable and no log: kp refuses one of another form, since Caddy would
  write that one into its log. Before kp keeps a token, it asks Cloudflare
  whether the token opens the domain: otherwise a wrong one in place of a good
  one would show only when the certificate ends.
- The service starts the web server again too. It ends with `kp search serve
  off` and at `kp down --all`. `kp search serve remove <address>` deletes the
  token, the certificate and its private key. When that stops halfway, for
  example with Ctrl-C, the service finishes it, and so does the next `kp
  search serve`.

## A project's browser: Playwright's MCP server

`kp projects browser on` (or `kp projects`, the project, "Give its agents a
browser") gives a project's agents a browser they drive themselves, step by
step: Playwright's MCP server, with tools such as `browser_navigate`,
`browser_click` and `browser_snapshot` (Frank, 6 Dec 2026: per project, as
its tools take room in every request to the model). It is the server inside
kingo-pod's own playwright-core, started by kingo-pod's Node.js with
`setup.js` first (`browser-mcp`, next to look and clickthrough, all three
through one launcher), so both locks above hold for it, and the dev server
opens as with `clickthrough --dev`, after the same checks of its port. The agent starts it itself, as an MCP server of its own (stdio): it
runs inside the same sandbox, under Linux and WSL under the same lock of
Unix sockets. Not outside the sandbox: its tool `browser_run_code_unsafe`
runs any code the agent writes in the server ("RCE-equivalent", says its
README), and a server outside would run it there.

What differs from clickthrough (the reasons in one place:
`internal/tools/assets/browser-mcp.sh`):

- Files. Its tools go without asking, so it reaches no file of the
  project: its workspace is `look/browser/`, where its pictures and PDFs
  go and from where it reads, and it opens no `file://` address. A file of
  the project is for look, clickthrough or the dev server.
- Playwright's server makes every browser it starts reachable for other
  programs (`browser.bind()`), on a Unix socket; the sandbox refuses it (the
  reason the server failed in kingo 1.4, 14 Nov 2026), and no switch turns it
  off. `setup.js` answers that call itself, and nothing listens. M1 shows
  that the server cannot open the socket in the sandbox without that answer.
- Tools that a page registers (WebMCP) are off: a page would add tools that
  the agent sees.
- Its own lists of allowed and blocked pages are no lock (its README: they
  do "not serve as a security boundary"); the locks of `setup.js` are.
- Its tools go without asking; `browser_run_code_unsafe` asks, as a command
  does. With `--yolo` nothing asks.
- Each session gets a profile of its own in the agent's temporary folder,
  which the server's own process deletes when it ends.

## Packages: uv and pnpm

The agents get Python and JavaScript packages as with plain Claude Code
(part T; Frank, 15 Dec 2026). kingo-pod brings uv 0.13.15 (with `uvx`),
pnpm 12.29.0 (with `pnx`, which is `pnpm dlx`) and Node.js 26.15.0 with
npm and npx, in fixed versions with their SHA-256, like the agents. Small
scripts in kingo-pod's tools folder start them and come first on the
agent's PATH, before any the student has. kingo-pod's
`ai-briefing/from-kingo-pod/uv-and-pnpm.md` in each project tells the agent:
Python with uv, JavaScript with pnpm, nothing installed globally.

Where they keep what they get:

- **One folder for all projects,** `~/.cache/kingo-pod/packages`: uv's
  cache (`UV_CACHE_DIR`), the Pythons uv gets (`UV_PYTHON_INSTALL_DIR`),
  pnpm's store (`PNPM_CONFIG_STORE_DIR`), pnpm's cache with the packages'
  metadata (`PNPM_CONFIG_CACHE_DIR`: pnpm 12 checks it also when it
  installs from its lock file, and without it the second project would
  need the internet again), and under Linux pnpm's locks for its store
  (`XDG_RUNTIME_DIR` inside the sandbox: pnpm puts them in `/tmp`
  otherwise, which there the sandbox lets programs write but not read; on
  a Mac they stay in `/tmp`). Other programs that keep runtime files in
  `XDG_RUNTIME_DIR` put them there too, where every project's agent
  reaches them; a socket there is of no use, as kingo-pod locks Unix
  sockets under Linux. A package comes once, whichever project gets it
  first.
  `kp status` shows the folder's size, `kp uninstall` deletes it.
- **One folder per project,** `~/.cache/kingo-pod/agents/packages/<project>`:
  uv's tools and the commands of tools and Pythons, pnpm's global
  packages, settings and state, and npm's cache.
- **Never the student's own:** not `~/.cache/uv`, `~/.local/share/uv` or
  pnpm's store in the home folder. Programs outside kingo-pod use those, and
  they would get what an agent put there.
- npm and pnpm read an empty file for their logins (`npm_config_userconfig`,
  `PNPM_CONFIG_NPMRC_AUTH_FILE`): `~/.npmrc`, where the student's are, stays
  closed (nono's `deny_credentials`), and npm stops when it cannot read it.
- uv and pnpm reach PyPI, npm's registry and the Pythons on GitHub through
  nono's proxy, which lets every host through.

A course may put `pyproject.toml`, `uv.lock`, `package.json`,
`pnpm-lock.yaml` and `pnpm-workspace.yaml` at the top of its folder.
kingo-pod puts them at the top of each project, writable and in git, where
`uv add` and `pnpm add` change them. A new version of the course that
changes one replaces it, after it put a copy that the student changed into
`kingo-saved/`, as for `course-material/`; one that the version leaves as
it was stays the student's. `node_modules/` stays out of git (kingo-pod's
`.gitignore` block); a `.venv` too.

- What this leaves open. Every agent may write the one folder, from every
  project. It can change a package in uv's cache or pnpm's store, a file
  of a Python that uv got, or the metadata in pnpm's cache, which pnpm
  also keeps the packages of `pnx` in. Under Linux uv and pnpm link the packages from
  there into the projects (hard links, in `.venv` and `node_modules`), so a
  change reaches every project that has the package, the course's project
  too. Every `.venv` runs uv's Python from that folder directly, on a Mac
  as well; there uv and pnpm copy the packages (copy on write), so a
  package already in a project stays as it was. pnpm says that its store is
  for "mutually trusted" users only, and uv calls changing its cache by hand
  "never safe". kingo-pod shares the folder all the same, as a laptop
  without kingo-pod does for all its programs (Frank, 15 Dec 2026: "Alles
  geteilt, wie ohne kp").
- It is a way from one project into another, not out of the sandbox: what
  an agent changes there runs in another project's agent, inside that
  agent's sandbox. Outside the sandbox it runs only when the student starts
  a program of a project in their own terminal, as for everything an agent
  writes into a project.

## pi: the questions are kingo-pod's

pi asks nothing before a command or a change of a file. kingo-pod gives it
an extension that asks before each of pi's tools that may change
something, the tools of the apps' MCP servers too, and before the
browser's tool that runs code, as Claude Code does; it refuses a server on
every network card (`kp listen-check`), and a command it could not check.
With `--yolo` it does not ask. The extension lies in kingo-pod's own folder of the project
(`~/.local/state/kingo-pod/sandbox/<project ID>/pi/`), which the agent
reads but cannot change, and pi starts with `--no-extensions` and
`--no-approve`: it loads no extension, package or setting from its own
folder or from the project's `.pi/`, where the agent could put one that
runs at the next start. Each start gets an agent folder of its own, a copy
that `kp sandbox-exec --pi` makes with the address of its nono proxy, so
two starts in one project do not mix. The CI's sandbox test runs the real pi in its RPC
mode: the extension asks before the probe's command, the test says yes,
and with `-p`, where nobody can answer, the command does not run.

What stays open:

- **An extension the student names** (`kpp -e <file>`) runs inside pi,
  with everything pi may do in the sandbox. It can take the questions out.
- **pi with a subscription** (ChatGPT, GitHub Copilot) is not there: it
  would need nono to keep the login outside, as for Claude Code.
- **pi's own commands** (`kpp install`, `kpp config`, …) run, but what
  they change does not last: kingo-pod writes pi's settings anew at each
  start, and with a key each start has its own copy of pi's folder. A
  package that pi installs would not load anyway (`--no-extensions`).

## Hermes: an agent outside the sandbox

Hermes Agent by Nous Research cannot run in the sandbox: its gateway binds
a Unix socket, which kingo-pod's lock refuses under Linux (Yanbo's road
blockers, 15 Dec 2026). So it runs as an app of a course, in a container
of its own, from Nous's own image (part V; Frank, 15 Dec 2026: "Pro Kurs,
wie n8n", and "hermes läuft separat; claude code braucht keine
verbindung"):

- **Not the course's network:** Podman's own way out for a container
  alone (slirp4netns, pasta in Podman 5), to Telegram, the model's
  provider and the web. A network of its own was not enough: Podman
  passed packets from it to PostgreSQL in the course's network (CI run
  49555117683). Without a network of the course's, Hermes finds none of
  the course's apps by their addresses, and they not it. The apps'
  ports on the laptop listen on 127.0.0.1 only, which Podman's way out
  does not reach from a container under Linux (slirp4netns without
  `allow_host_loopback`; the CI tries PostgreSQL). A program that
  listens on all addresses it does reach: the CI's stand-in for a model
  relies on it. Two cases stay open there.
  Under rootful Podman (kp run as root), a container without a network
  joins Podman's own bridge, which reaches the course's. And Hermes's
  job runs Ubuntu 24.04's Podman 4.9.3, as WSL's Ubuntu has; with
  Podman 5's pasta, which Ubuntu 26.04 brings, it passed once, in the
  probe of 19 Dec 2026 (CI run 50426125606), and only the jobs named
  `(ubuntu-26.04)` run Podman 5 for good (kingo2.yml).
- **No port on the laptop:** Telegram needs none (long polling), and its
  API on 8642 stays on the container's own loopback. No agent of the
  sandbox reaches it; `kp hermes` runs `podman exec` from outside.
- **Its folder `~/hermes/<course>`,** outside every project, at
  `/opt/data/workspace`. The sandbox does not give it to an agent, unless
  the student names it with `--read` or `--write`.
- **Read-only, with few capabilities:** its file system can only be read,
  beside its volume, its folder and Podman's `/tmp` and `/run` in memory;
  of root's capabilities it keeps those its start needs to hand everything
  to its user, UID 10000 (CHOWN, DAC_OVERRIDE, FOWNER, SETUID, SETGID,
  KILL), and no new privileges.

What stays open, and the guides say so:

- **On a Mac, the apps' ports and every other port of the Mac** (hand
  test of rc.28, 16 Dec 2026). Podman's machine passes
  host.containers.internal, gvproxy's host (192.168.127.254) and
  169.254.1.2 on to the Mac's 127.0.0.1, where the apps' ports listen;
  10.0.2.2 does not connect. From Hermes' container, n8n's /healthz,
  Langflow's /health and Jupyter's /api answered 200, and PostgreSQL's
  port took the connection. Jupyter, PostgreSQL, Qdrant, CloudBeaver and
  Metabase ask for their token, password or key, and n8n for its login,
  except at the webhooks of active workflows, which a tricked Hermes can
  start. Langflow asks for nothing (`LANGFLOW_AUTO_LOGIN`): a custom
  component from Hermes would run in Langflow's process, with Langflow's
  keys, its password for PostgreSQL, in a course with mail the password
  of n8n_workshop_mail_agent (which reads every mail, also those of an
  own mailbox), files-for-apps/ and the course's network; not tried, as
  for the agents above. LibreOffice's port (3300) holds nothing of the
  student's. Ollama's port and every other one on the Mac's loopback are
  open to Hermes as well. Part V2 looks for a lock.
- **The key in plain text.** kingo-pod puts the project's key into
  Hermes' `.env` in its volume, through stdin, never on a command line.
  Hermes runs all the time, so the key stays there, also one that
  Touch ID guards for the agents. The Telegram token lies there too.
- **Commands and the internet.** Hermes runs commands in its container
  and reaches the internet: a web page or a message that tricks it can
  send the key away. Whoever the student names in Telegram can steer it.
- **Its web search** sends what it searches to Exa, Parallel, Firecrawl or
  Keenable, unless the student gives it a key of its own for search.
- **Downloads at each start:** Hermes gets its plugins anew at each start,
  in versions kingo-pod does not pin. Its image is pinned by its digest.

## /tmp: what stays shared

`/tmp` is the one place every program on the laptop shares, and nono treats
it differently on the two systems:

- **macOS:** every program in nono may read and write `/tmp` (nono's
  groups `system_read_macos` and `system_write_macos`). kingo-pod denies
  `/tmp/claude-*`, where Claude Code keeps the temp files of sessions
  outside kingo-pod: the full output of commands it ran in the background,
  images, notes. Any other file in `/tmp` stays readable to the agent
  (probe P10 shows it in the log).
- **Linux and WSL:** nono opens `/tmp` for writing only
  (`system_write_linux`). The agent can put a file there but cannot read
  any (P10), not even its own (P11). kingo-pod cannot add a deny there: a deny inside
  a grant stops nono from starting under Linux ("Landlock is strictly
  allow-list", `nono profile guide`).

kingo-pod's own agents keep their temp files in their own folders, not in
`/tmp`. But an agent may still write to `/tmp` on purpose, and so may any
other program. So:

- **Never put a confidential file in `/tmp`.** On a Mac, an agent started
  with `kpc` or `kpo` can read it, and what the agent reads goes to its model.
- **Teachers:** if you work with confidential data in another tool or
  session on the same Mac, for example with a model on your own servers,
  that work may leave files in `/tmp`. A kingo-pod agent on a model outside your
  campus could read them. On 30 Nov 2026 an agent that was looking for a
  file listed `/tmp` on its own.

Why kingo-pod does not close `/tmp` on a Mac entirely: programs that write a
file to `/tmp` and read it back would fail, and the agent would run into
errors it cannot explain to the student.

## Shared on purpose, without conversations

- `~/.local/state/claude/locks` and `~/.cache/claude`: Claude Code's locks
  and the staging folder of its updater (updates are off).
- The Claude login (`kp claude --login`): each project has its own file
  (`agents/claude-login/<project>/.credentials.json`), and at each start
  kingo-pod gives a project without a login that works a copy of the
  newest. It holds only stand-ins. The real tokens stay with kingo-pod,
  outside the sandbox, as plain text in `claude-login.json` in its state
  folder, readable by you alone. The nono of every session asks kingo-pod
  for them, so sessions in several projects share one login. kingo-pod
  renews them at Anthropic with Claude Code's client ID, because nono 0.83
  leaves the renewal to the program that keeps the tokens. A login made with
  kingo-pod 2.0.0-rc.25 or before lay in nono's own file, also as plain
  text (`~/.local/state/nono/oauth-capture/providers.json`); the first
  start with the login moves it into kingo-pod's file. If the move fails, the
  tokens stay in nono's file. `kp login logout` deletes the tokens in both
  places and the stand-ins.
- On a Mac, Claude Code's cache folder (`~/Library/Caches/claude-cli-nodejs`)
  holds one folder per project with the logs of its MCP servers. The agent
  may write only its own project's.
