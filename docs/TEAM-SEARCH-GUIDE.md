# kingo-pod: a document search for your team

A computer that is always on, such as an office PC, can search folders for
several people: RAG (retrieval-augmented generation) for a team. Each person
asks with an agent on their own laptop, in their own words, and gets the
passage, the file and the page. This guide is for the person who sets it up
on that computer.

> **Jump to:** [What you need](#what-you-need) ·
> [Prepare the address](#prepare-the-address) ·
> [Let people search a folder](#let-people-search-a-folder) ·
> [What each person does](#what-each-person-does) ·
> [Change your list](#change-your-list) ·
> [Day to day](#day-to-day) ·
> [When something does not work](#when-something-does-not-work) ·
> [Stop](#stop)

## What you need

- **A computer that runs Linux itself and is always on,** for example an
  office PC with Ubuntu 24.04 or newer. Ubuntu inside Windows (WSL) does not
  work for this, because it ends with its last window.
- **3 GB on its disk, and up to 4 GB of memory** while the search reads. The
  download is about 1.6 GB.
- **The documents, in folders on that computer.** A folder that OneDrive or
  another cloud keeps up to date works too, if the files themselves are on
  the disk.
- **A domain whose DNS is at Cloudflare,** so that other computers reach the
  search by https.

Type the commands of this guide on that computer, in a terminal or over SSH.

**Install Podman,** which runs the search:

```sh
sudo apt-get install -y podman
```

**Install kingo-pod,** and then open a new terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
```

## Prepare the address

Other computers reach the search by https at an address such as
`search.example.org`. For this, kingo-pod runs a web server next to the
search, in a container of its own:
[Caddy](IMAGES-GUIDE.md#the-address-of-a-teams-document-search). It gets a
certificate from Let's Encrypt and renews it by itself.

**The computer does not have to be reachable from the internet.** Let's
Encrypt only looks for a record in the DNS of your domain
([DNS-01 challenge](https://letsencrypt.org/docs/challenge-types/#dns-01-challenge)).

**The name becomes public.** Let's Encrypt puts every certificate into
[public lists](https://letsencrypt.org/docs/ct-logs/). Take a name that
says nothing about your documents.

### 1. Put the name into the DNS

**At Cloudflare, add a record** to the DNS of your domain:

| Field | What to enter |
|---|---|
| Type | `A` |
| Name | the first part of the name, such as `search` |
| IPv4 address | the address of the computer in your network, such as `192.0.2.80` |
| Proxy status | DNS only |

**The computer needs a fixed address.** If you do not know whether it has
one, ask the people who run your network.

### 2. Make an API token

**Make an API token at Cloudflare,** as
[Cloudflare's guide](https://developers.cloudflare.com/fundamentals/api/get-started/create-token/)
describes. The web server needs it to write the record that Let's Encrypt
looks for. Give the token two permissions, and only for your domain:

- Zone: Read
- DNS: Edit (some of Cloudflare's lists call it DNS Write)

**Take a domain that you use for nothing else.** The token can change every
record of its domain, also those of a website or of mail. kingo-pod keeps it
in a file on the computer that only you can read. Whoever gets into your
account there has the token too.

### 3. Open the firewall

**Run `sudo ufw status`.** If it says `Status: active`, let the port of https
in:

```sh
sudo ufw allow 443/tcp
```

## Let people search a folder

**Name the folder and the people:**

```sh
kp search serve add ~/reports kim lee
```

**The first time, kingo-pod asks for the address and the API token.** It asks
Cloudflare whether the token is good, downloads the search, and waits for the
certificate, 3 minutes at most. It also says when the name does not lead to
this computer yet, and which address the record needs.

**If kingo-pod shows a line with `sudo`,** type that line first, and then your
command again. An https address needs port 443, and Linux lets only root open
it. The line lets all programs on the computer open the ports from 443 up.

**Send each person the message that kingo-pod writes for them.** It looks
like this:

```text
Your agent can search our folder reports now.
1. In your project, type:  kp search add search.example.org/reports
2. Paste your search key:  0000000000000000000000000000000000000000000000000000000000000000
```

Each person has a search key of their own. **It is a password,** so send the
message in a way you would send a password.

**Name only people who may read everything in the folder.** They find every
document in it and in the folders inside it. The rights that a cloud gives its
members do not count here.

**The search leaves out** hidden files and links.
[The guide for students](STUDENT-GUIDE.md#search-your-documents) says which
kinds of documents it reads.

**What an agent finds goes to the provider of its model.** This computer
cannot see which provider that is. Agree on it with each person before you
let them search documents that must not go to just any provider.

## What each person does

**With kingo-pod,** a person types the line of your message in the folder of a
project, and pastes the search key when kingo-pod asks for it. From its next
start, the agent of that project can search.

**With the same folder on their laptop too,** for example over OneDrive, they
name both. Their agent can then open the files there, for example a form to
fill in:

```sh
kp search add ~/OneDrive/reports --via search.example.org/reports
```

[The guide for students](STUDENT-GUIDE.md#a-folder-that-another-computer-searches)
has this part for them.

**With another agent or program,** the person adds an MCP server over HTTP:

- its address: `https://search.example.org/mcp?folder=reports`. For one more
  folder, add `&folder=rules`. Without `?folder=`, it searches every folder
  that the search key opens.
- a header: `Authorization: Bearer` and then the search key

## Change your list

**To see your list, and to change it, run `kp search serve`.** It shows each
folder, how many documents the search has read, and who may search it. Pick a
line with ↑, ↓ and Enter.

**Each change is a line too:**

| What you want | The command |
|---|---|
| Let one more person search a folder | `kp search serve add ~/reports park` |
| Let people search one more folder | `kp search serve add ~/rules kim lee` |
| Take a folder away from a person | `kp search serve remove ~/reports kim` |
| Take a folder off the list | `kp search serve remove ~/reports` |
| Take a person off the list | `kp search serve remove kim` |

The documents stay as they are.

**A person adds a new folder on their side too.** kingo-pod shows the line for
it. Their search key stays the same.

**To see a person's message again, or to give them a new search key,** pick
**People and their search keys** in the list.

### Let in only one network

**Every computer that reaches yours reaches the address too,** but without a
search key it gets no answer. To let in only the computers of one network,
name that network:

```sh
kp search serve on --from 192.0.2.0/24
```

Repeat `--from` for one more network. `--from all` lets in every computer
again.

### With a web server of your own

**Press Enter alone when kingo-pod asks for the address,** if a web server
already runs on the computer. Set that web server up to pass every path of an
https address on to `http://127.0.0.1:3301`, with the header `Authorization`
unchanged. Which networks get in, you set there too, not with `--from`.
kingo-pod then shows only the search key of each person: give them the line
`kp search add <your address>/reports` yourself.

## Day to day

**After a restart, the search starts by itself,** also when nobody logs in.
If the computer's disk is encrypted, somebody has to type its password first.

**`kp down` leaves the search running** and says so. `kp down --all` stops it
too, until the next start of the computer or `kp search serve on`.

**`kp update`** gets a new kingo-pod, and the search goes on with it.

## When something does not work

| What you see | What to do |
|---|---|
| `kp search serve` says that the search does not run | Run `kp search serve on`. `kp search serve` also names the log that says what went wrong |
| kingo-pod does not take the API token | Check at Cloudflare that the token has both permissions, for this domain |
| `kp search serve` says that no new certificate came | The token may be gone at Cloudflare, or changed. Make a new one, and run `kp search serve on search.example.org` with your address |
| A laptop gets no answer | The laptop has to be in your network, for example over its VPN. Check the record in the DNS and the firewall |
| A laptop is refused (HTTP 403) | Its network is not in your list: run `kp search serve on` with its network after `--from`, and repeat the networks you had |
| A laptop's search key is not accepted | Compare it with the one in the person's message: `kp search serve`, then **People and their search keys** |

## Stop

**To stop for a while,** run `kp search serve off`. Nobody else can search,
and the address does not answer. Your list, the search keys and the address
stay, and `kp search serve on` goes on with them.

**To delete the address,** run `kp search serve remove search.example.org`. It
deletes the certificate and the token on your computer, and shows the line
that closes the ports from 443 up again. Then delete the record and the token
at Cloudflare too.

**To end it for good,** delete the address, and then take each folder off the
list. With the last one, kingo-pod stops the search and deletes what the
search noted of the documents, unless a project of yours searches them too.
