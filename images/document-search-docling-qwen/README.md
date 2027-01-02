# The document search for the agents

One container for the whole laptop. It reads the documents of the folders
that kp gives it, keeps an index of each, and lets an agent search them over
MCP: by meaning, also in another language, and by words. The agent gets the
passage, the file and the page.

## What kp gives the container

| Place | What |
|---|---|
| `/folders/<id>`, only to read | a folder with documents; the id is of small letters and digits |
| `/access/access.json`, only to read | who may search what (below). Mount the folder, not the file: kp writes a new file and renames it |
| `/data`, a volume | the indexes, one SQLite file for each folder. They can be made again from the documents, so nobody backs them up |
| port 8080 | for the programs of this computer: `/mcp` for the agents, `/folders` for kp, `/health` |
| `/line`, where other computers can ask too | the same for them: the search makes the Unix socket `/line/search.sock` in it, for kp's web server |

```json
{"tokens": {"<sha256 of a token>": {"Chair": "k3x9", "Course": "p2m7"}}}
```

A token is the one of a project, or the search key of a person on another
computer (`Authorization: Bearer …`). An address may name folders,
`/mcp?folder=Chair&folder=Course`: then the agent searches only in those of
the folders that its token opens. `/folders` says what a token opens, and how
far each folder is read:

```json
{"folders": [{"name": "Chair", "looked": true, "closed": false, "read": 412, "waiting": 3}]}
```

Other computers ask through a web server, which passes their requests on to
the socket. A port would not do: while the container is away, another program
could take the port, and the search keys with it. The web server adds the
header `Kingo-Pod-Client` with the IP address of the computer that asks, in
place of one that came with the request. They get an answer only at the
address that the list names, and with `from` only the computers of these
networks do, and 127.0.0.1, where this computer looks whether the address
answers; everybody else gets HTTP 403. And only the search keys in `keys`
count there: a project's token opens its folders on this computer alone.
Without `outside` in the list, no other computer gets in:

```json
{"tokens": {…}, "outside": {"address": "search.example.org", "from": ["192.0.2.0/24"], "keys": ["<sha256 of a token>"]}}
```

The server looks at the list at every request, so a change counts within
seconds (a Mac hands it on after about one). For each project it has the names
under which its agent knows the folders, and their ids. A folder that a token
does not open is, for its agent, one that does not exist. An index whose folder
is no longer in the list is deleted. A new folder needs a new container, because Podman cannot mount
one into a container that runs; the indexes stay.

It needs no capability, no way out of its network, and writes only to `/data`
and `/tmp`. `tests/whole.py` starts it as kp does. What the indexes hold, for
kp: `podman exec … python -m search.status`.

## How it works

- **`worker.py` keeps the indexes as the folders are.** It looks every 5
  seconds, because a Mac's folders send no message into a container. It reads
  a document once it stayed the same between two looks, the newest first, ten
  pages at a time, and goes on there after a stop. A changed document is
  found with its old text until the new one is read. A document that was only
  moved or copied is not read again. One that could not be opened, such as a
  cloud file that is not there yet, gets another try every 5 minutes. In a
  folder where one look takes long, the looks are further apart.
- **`folder.py` follows no link.** Every folder is in the same container, so a
  link in one project's folder could lead to another project's. It opens each
  step of a path without following one, and copies the document before it is
  read.
- **`reader.py` runs Docling in a process of its own,** which ends after a
  minute without work. A document that breaks it, takes too long or takes too
  much memory costs that process, and the pages it could not read are named.
  Its table `KINDS` says which kinds of documents there are. In Korean scans
  the words often run together (59 of 100 are apart as they should be); 97 of
  100 letters are right.
- **`store.py` puts each page into the index on its own,** cut into passages of
  at most 450 tokens. With whole documents the passage that was found began on
  the right page in only 55 of 100 questions.
- **`find.py` takes the hits by meaning and by words in turns.** Meaning finds
  what a question asks in other words, words find a number or a name. No fixed
  weight suited both. Meaning begins, unless somebody looks up one to three
  words, such as a room's number: then the right document came first in 95 of
  100 cases, and in 20 when meaning began. Chinese, Japanese and Korean
  characters are words of their own in the index, so that 월세 is found in
  월세는.
- **An agent chooses how many hits it gets:** 8 if it does not say, at most 50.
  The first 20 come with their passage, the others as a file and a page
  (with the passage too, if the page is too long for `read`): 20
  passages are about 12,000 tokens, and Claude Code puts an answer of more than
  25,000 into a file.
- **`server.py` says what is missing:** documents that wait, folders that cannot
  be opened, kinds it cannot read and documents with an error, so that an agent
  does not claim that something is in none of them.

It reads PDF, Word, PowerPoint, Excel, pictures, web pages, CSV, Markdown and
text, and scans in Korean and English. Not yet: HWP, the old formats of Office
(`.doc`, `.xls`, `.ppt`), pictures inside Word, PowerPoint and Excel, pages
that are upside down, and files above 300 MB (a text, a web page or a CSV:
20 MB). Of a long table's rows without any letter, only the first 30 are in the
index; its text says so.

## Trying it

`tests/test_search.py` runs in the build, without the models.
`tests/whole.py` checks the whole container with made-up documents
(`tests/samples.py`); the CI runs it on both kinds of processors
(`.github/workflows/kingo2-search.yml`).
