# kingo-pod: share a document search

A computer that is always on, such as an office PC, can run one document
search for several people. Each person asks with an agent on their own
laptop, in their own words, and gets the passage, the file and the page. The
documents stay on that computer. This guide is for the person who sets it up.

> **Jump to:** [What you need](#what-you-need) ·
> [Let people search a folder](#let-people-search-a-folder) ·
> [Give the search an address](#give-the-search-an-address) ·
> [What each person does](#what-each-person-does) ·
> [Day to day](#day-to-day) ·
> [When something does not work](#when-something-does-not-work) ·
> [Stop sharing](#stop-sharing)

## What you need

- **A computer that runs Linux itself and is always on,** for example an
  office PC with Ubuntu 24.04 or newer. Ubuntu inside Windows (WSL) does not
  work for this, because it ends with its last window.
- **3 GB on its disk, and up to 4 GB of memory** while the search reads. The
  download is about 1.6 GB.
- **The documents, in folders on that computer.** A folder that OneDrive or
  another cloud keeps up to date works too, if the files themselves are on
  the disk.
- **For people on other computers, a domain** whose DNS is at Cloudflare.

Type the commands of this guide on that computer, in a terminal or over SSH.

**Install Podman,** which runs the search:

```sh
sudo apt-get install -y podman
```

**Install kingo-pod,** and then open a new terminal:

```sh
curl -fsSL https://raw.githubusercontent.com/skkgsb/kingo-pod/main/install.sh | sh
```

## Let people search a folder

**Name the person and the folder:**

```sh
kp share add kim ~/papers
```

kingo-pod downloads the search the first time and starts it. Then it shows
what kim needs: an address and a search key. Each person has a search key of
their own.

**Give a folder only to people who may read everything in it.** They find
every document in the folder and in the folders inside it. The rights that a
cloud gives its members do not count here.

**The search leaves out** hidden files and links.
[The guide for students](STUDENT-GUIDE.md#search-your-documents) says which
kinds of documents it reads.

**For one more folder,** run the line again with that folder. kim's search
key stays the same.

**To see who can search what,** and how many documents the search has read,
run `kp share`.

**To see a person's search key again,** run `kp share show kim`.

**To take a folder away,** run `kp share remove kim ~/papers`. Without a
folder, `kp share remove kim` takes kim off the list. Either works at once,
and the documents stay as they are.

**What an agent finds goes to the provider of its model.** Your computer
cannot see which provider that is. Agree on it with each person before you
share documents that must not go to just any provider.

## Give the search an address

At first the search answers only on the computer it runs on. With an address
such as `search.example.org`, other computers in your network reach it by
https. For this, kingo-pod runs a web server next to the search, in a
container of its own: [Caddy](IMAGES-GUIDE.md#the-address-of-a-shared-document-search).
It gets a certificate from Let's Encrypt and renews it by itself.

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

### 3. Start the address

**Run this line with your name,** and paste the token when kingo-pod asks for
it:

```sh
kp share address search.example.org
```

**If kingo-pod shows a line with `sudo`,** run that line first, then
`kp share address` again. An https address needs port 443, and Linux lets only
root open it. The line lets all programs on the computer open the ports from
443 up.

kingo-pod asks Cloudflare whether the token is good. Then it waits for the
certificate, 3 minutes at most, and says when the search answers at the
address. It also says when the name does not lead to this computer yet, and
which address the record needs.

### 4. Open the firewall

**Run `sudo ufw status`.** If it says `Status: active`, let the port in:

```sh
sudo ufw allow 443/tcp
```

### Who can reach the address

**Every computer that reaches yours reaches the address too,** but without a
search key it gets no answer. To let in only the computers of one network,
name that network:

```sh
kp share address search.example.org --from 192.0.2.0/24
```

Repeat `--from` for one more network. `--from all` lets in every computer
again. When kingo-pod asks for the token, Enter keeps the one it has.

### With a web server of your own

**You do not need `kp share address`** if a web server already runs on the
computer. Let it pass an https address on to `http://127.0.0.1:3301`, with
the header `Authorization` unchanged, and give people that https address.

## What each person does

**With kingo-pod,** a person adds the address to a project, and pastes the
search key when kingo-pod asks for it:

```sh
kp projects search add https://search.example.org ~/projects/kp-playground
```

From its next start, the agent of that project can search.
[The guide for students](STUDENT-GUIDE.md#a-search-on-another-computer) has
this part for them.

**With another agent or program,** the person adds an MCP server over HTTP:

- its address: `https://search.example.org/mcp`
- a header: `Authorization: Bearer` and then the search key

**The search key is a password.** Send it in a way you would send a password.

## Day to day

**After a restart, the search starts by itself,** also when nobody logs in.
If the computer's disk is encrypted, somebody has to type its password first.

**`kp share` shows** whether the search and its address answer.

**`kp down` leaves the shared search running** and says so. `kp down --all`
stops it too, until the next start of the computer or `kp share on`.

**`kp update`** gets a new kingo-pod, and the search goes on with it.

## When something does not work

| What you see | What to do |
|---|---|
| `kp share` says that the search does not run | Run `kp share on`. `kp share` also names the log that says what went wrong |
| `kp share address` does not take the token | Check at Cloudflare that the token has both permissions, for this domain |
| `kp share` says that no new certificate came | The token may be gone at Cloudflare, or changed. Make a new one, and run `kp share address` with your name again |
| A laptop gets no answer | The laptop has to be in your network, for example over its VPN. Check the record in the DNS and the firewall |
| A laptop is refused (HTTP 403) | Its network is not in your list: run `kp share address` with its network after `--from`, and repeat the networks you had |
| A laptop's search key is not accepted | Compare it with `kp share show kim` |

## Stop sharing

**To stop for a while,** run `kp share off`. Nobody can search, and the
address does not answer. Your list of people stays. `kp share on` starts all
of it again, with the same search keys.

**To take only the address away,** run `kp share address off`. It deletes the
certificate and the token on your computer, and shows the line that closes
the ports from 443 up again. Then delete the record and the token at
Cloudflare too.

**To end it for good,** take the address away first, and then each person off
the list. With the last one, kingo-pod stops the search and deletes what the
search noted of the documents, unless a project of yours searches them too.
