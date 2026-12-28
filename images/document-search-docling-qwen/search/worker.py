"""Keeps the indexes as the folders are: looks at them every few seconds,
reads what is new, the newest first, and drops what is gone. One thread does
all of it, in small steps, so that a new document never waits for a book."""

import json
import os
import select
import sqlite3
import subprocess
import sys
import threading
import time
from collections import deque
from pathlib import Path

from . import folder as F
from .embedder import Refused
from .reader import PAGED, UNIT, WITH_DOCLING
from .store import Store, broken, delete
from .text import decoded, parts, without_long_numbers

FOLDERS, DATA = Path("/folders"), Path("/data")
READER = "1"  # another number reads every document again
PLAIN = {".md", ".txt"}
LOOK = 5  # seconds between two looks
AGAIN = 300  # seconds until a document that could not be opened gets another try
PAGES = 10  # of a PDF or a picture at a time
BIG = 300 << 20  # bytes; a larger file is not read
BIG_TEXT = 20 << 20  # nor is a larger text, which is read in this process
MEMORY = 2 << 30  # above it, the reader starts anew
BAD = 5  # pages in a row that cannot be read end a document


class Reader:
    """The process that runs Docling (reader.py), there only while there is
    something to read."""

    def __init__(self):
        self.child = None

    def read(self, seconds, **piece):
        if self.child is None:
            # a session of its own: when the container stops, everybody else in
            # it gets the signal, and a document whose reader ends counts as broken
            self.child = subprocess.Popen([sys.executable, "-m", "search.reader"], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                text=True, encoding="utf-8", start_new_session=True)
        try:
            self.child.stdin.write(json.dumps(piece) + "\n")
            self.child.stdin.flush()
            if not select.select([self.child.stdout], [], [], seconds)[0]:
                self.stop()
                return {"error": f"it took longer than {seconds // 60} minutes"}
            answer = json.loads(self.child.stdout.readline())
        except (OSError, ValueError):
            self.stop()
            return {"error": "reading it took too much memory, or it is broken"}
        if self.memory() > MEMORY:
            self.stop()
        return answer

    def memory(self):
        try:
            return int(Path(f"/proc/{self.child.pid}/statm").read_text().split()[1]) * os.sysconf("SC_PAGE_SIZE")
        except OSError:
            return 0

    def stop(self):
        if self.child:
            self.child.kill()
            self.child.communicate()
            self.child = None


class Now:
    """The document that is being read."""

    def __init__(self, store, row, name, kind, copy):
        self.store, self.row, self.name, self.kind, self.copy = store, row, name, kind, copy
        self.pages = deque()  # read, and not yet in the index
        self.of = None  # how many it has
        self.one_by_one = 0  # up to this page: a piece of several failed
        self.bad = 0  # pages in a row that failed
        self.tried = 0  # how often the page at hand did not get into the index


class Worker(threading.Thread):
    def __init__(self, access, embedder, folders=FOLDERS, data=DATA, reader=None):
        super().__init__(daemon=True)
        self.access, self.embedder, self.folders, self.data = access, embedder, folders, data
        self.reader = reader or Reader()
        self.stores, self.seen, self.now, self.said = {}, {}, None, ""
        self.again = 0  # when what could not be opened gets another try
        self.done = threading.Event()

    def run(self):
        while not self.done.is_set():
            looked = time.monotonic()
            try:
                self.look()
                looked = time.monotonic()  # many files take long: there is always time to read, too
                while not self.done.is_set() and (task := self.next()):
                    self.on(task[1], self.step, *task)
                    if time.monotonic() > looked + LOOK:
                        break
                else:
                    self.rest()
            except Exception as e:  # tried again at the next look
                if (say := f"! {type(e).__name__}: {e}") != self.said:
                    print(say, flush=True)
                    self.said = say
            self.done.wait(max(0, looked + LOOK - time.monotonic()))

    def rest(self):
        """Nothing to read: Docling gives its memory back, and what is gone
        goes for good."""
        self.reader.stop()
        self.drop()
        for id, store in self.stores.items():
            self.on(id, self.sweep, store)

    def sweep(self, store):
        if store.db.execute("SELECT 1 FROM files WHERE live = -1").fetchone():
            store.write(("DELETE FROM files WHERE live = -1", ()))

    def on(self, id, do, *args):
        """Does something with one index. A damaged one holds up no other: the
        next look makes it anew."""
        try:
            return do(*args)
        except sqlite3.DatabaseError as e:
            if not broken(e):
                raise
            self.stores[id].broken = True

    def drop(self):
        if self.now:
            self.now.copy.unlink(missing_ok=True)
            self.now = None

    # ---- looking

    def look(self):
        self.access.load()
        if not self.access.known:
            return
        for id in [id for id, store in self.stores.items() if store.broken]:
            print(f"the index of {self.access.folders.get(id, id)} is damaged and is made anew", flush=True)
            self.forget(id)
        for id in self.access.folders:
            if id not in self.stores:
                self.stores[id] = Store(self.data / f"{id}.sqlite")
        # a folder that no project searches any more
        for id in [p.stem for p in self.data.glob("*.sqlite") if p.stem not in self.access.folders]:
            self.forget(id)
        again = time.monotonic() > self.again
        if again:
            self.again = time.monotonic() + AGAIN
        for id, store in self.stores.items():
            self.on(id, self.compare, id, store, again)

    def forget(self, id):
        if self.now and self.now.store is self.stores.get(id):
            self.drop()
        if store := self.stores.pop(id, None):
            store.close()
        self.seen.pop(id, None)
        delete(str(self.data / f"{id}.sqlite"))

    def compare(self, id, store, again):
        try:
            found, closed = F.look(self.folders / id)
        except OSError as e:  # not there now; its index stays
            self.seen.pop(id, None)
            return store.say(f"it cannot be opened now ({e.strerror or e}), so what is new in it is missing")
        if again:
            store.db.execute("UPDATE files SET state = 'waiting' WHERE state = 'closed'")
        before, self.seen[id] = self.seen.get(id), found
        if before is None:
            return
        known = {}  # name -> {live: (id, mark, state)}
        for row, name, live, mark, state in store.db.execute("SELECT id, name, live, mark, state FROM files WHERE live >= 0"):
            known.setdefault(name, {})[live] = (row, mark, state)
        for name, file in found.items():
            if before.get(name) != file:  # new, or somebody is still writing it
                continue
            rows, mark = known.get(name, {}), f"{READER} {file.size} {file.changed}"
            steps, live = [], rows.get(1)
            if live and live[1] == mark:
                if 0 in rows:
                    store.write(("DELETE FROM files WHERE id = ?", (rows[0][0],)))
                continue
            if 0 in rows and rows[0][1] == mark:
                continue
            # an old version is searched until the new one is read
            keep = live and live[2] not in ("waiting", "reading", "closed")
            for at, row in rows.items():
                if not (at and keep):
                    steps.append(("DELETE FROM files WHERE id = ?", (row[0],)))
            kind = kind_of(name)
            state, note = ("waiting", "") if kind in WITH_DOCLING | PLAIN else ("unsupported", kind)
            most = BIG_TEXT if kind in PLAIN else BIG
            if state == "waiting" and file.size > most:
                state, note = "error", f"it is larger than {most >> 20} MB"
            if state != "waiting" and keep:
                steps, keep = [("DELETE FROM files WHERE name = ? AND live >= 0", (name,))], False
            steps.append(("INSERT INTO files(name, live, mark, changed, state, note, unit) VALUES (?, ?, ?, ?, ?, ?, ?)",
                (name, 0 if keep else 1, mark, file.changed, state, note, UNIT.get(kind, "part"))))
            store.write(*steps)
        gone = [n for n in known if n not in found and n not in before and not n.startswith(closed)]
        if gone:
            store.write(*(step for n in gone for step in (
                ("DELETE FROM files WHERE name = ? AND live != 1", (n,)), ("UPDATE files SET live = -1 WHERE name = ?", (n,)))))
        names = ", ".join(c.rstrip("/") or "the folder itself" for c in closed[:5]) + (", …" if len(closed) > 5 else "")
        store.say(f"these folders in it cannot be opened, so what is new in them is missing: {names}" if closed else "")

    # ---- reading

    def next(self):
        """The newest document that waits, (store, folder, its row)."""
        best = None
        for id, store in self.stores.items():
            row = None if store.broken else self.on(id, self.newest, id, store)
            if row and (best is None or row[0] > best[2][0]):
                best = (store, id, row)
        return best

    def newest(self, id, store):
        rows = store.db.execute("SELECT changed, id, name, state, sha, upto FROM files WHERE live >= 0 AND state IN ('waiting', 'reading') ORDER BY changed DESC, name")
        return next((row for row in rows if row[2] in self.seen.get(id, {})), None)

    def step(self, store, folder, row):
        _, file, name, _, _, upto = row
        if self.now is None or self.now.store is not store or self.now.row != file:
            self.drop()
            self.begin(store, folder, row)
            return
        now = self.now
        if now.pages:
            number, body = now.pages[0]
            try:
                store.add_page(file, name, number, body, self.embedder)
            except Refused:  # another error, such as a full disk, is not the page's: it waits
                now.tried += 1
                if now.tried < 3:
                    raise
                self.failed(now, number)
            now.pages.popleft()
            upto, now.tried = number, 0
        elif now.of is None or upto < now.of:
            self.read(now, upto)
        if now.of is not None and not now.pages and upto >= now.of:
            self.finish(now)

    def begin(self, store, folder, row):
        """Copies the document, so that it stays the same while it is read."""
        _, file, name, state, sha, _ = row
        kind = kind_of(name)
        to = self.data / f"reading{kind}"
        try:
            new = F.copy(self.folders / folder, self.seen[folder][name].path, to)
        except OSError as e:
            to.unlink(missing_ok=True)
            return store.write(("UPDATE files SET state = 'closed', note = ? WHERE id = ?", (f"it could not be opened: {e.strerror or e}", file)))
        if state == "reading" and sha != new:  # another one than before the stop
            store.write(("DELETE FROM pages WHERE file = ?", (file,)), ("UPDATE files SET upto = 0, note = '' WHERE id = ?", (file,)))
        store.write(("UPDATE files SET state = 'reading', sha = ? WHERE id = ?", (new, file)))
        same = store.db.execute("SELECT id, state, note, count FROM files WHERE sha = ? AND id != ? AND live != 0 AND state IN ('read', 'partly')"
            " AND substr(mark, 1, instr(mark, ' ')) = ?", (new, file, READER + " ")).fetchone()
        if same and kind_of(name) == kind_of(store.db.execute("SELECT name FROM files WHERE id = ?", (same[0],)).fetchone()[0]):
            to.unlink()
            store.write(("DELETE FROM pages WHERE file = ?", (file,)), ("UPDATE files SET count = ? WHERE id = ?", (same[3], file)))
            store.copy_pages(same[0], file, name)
            return store.finish(file, same[1], same[2])
        print(f"reading {name}", flush=True)
        self.now = Now(store, file, name, kind, to)

    def read(self, now, upto):
        store, paged = now.store, now.kind in PAGED
        if now.kind in PLAIN:
            answer = plain(now.copy)
        else:
            count = 1 if upto < now.one_by_one else PAGES
            answer = self.reader.read(120 if count == 1 else 900, path=str(now.copy), kind=now.kind, first=upto + 1, count=count)
        if "pages" in answer:
            now.of, now.bad = answer["of"], 0
            now.pages.extend(sorted((int(n), body) for n, body in answer["pages"].items() if int(n) > upto))
            store.write(("UPDATE files SET count = ? WHERE id = ?", (now.of, now.row)))
            if answer.get("note"):
                store.write(("UPDATE files SET note = ? WHERE id = ?", (answer["note"], now.row)))
        elif "broken" in answer or not paged:
            now.store.finish(now.row, "error", answer.get("broken") or answer["error"])
            self.drop()
        elif count > 1:
            now.one_by_one = upto + PAGES  # to find the page it is
        else:
            now.bad += 1
            self.failed(now, upto + 1)
            if now.bad == BAD:
                now.of = 0  # finish what there is

    def failed(self, now, page):
        """Names a page that is not in the index, and goes past it."""
        note = now.store.db.execute("SELECT note FROM files WHERE id = ?", (now.row,)).fetchone()[0]
        note = f"{note}, {page}" if note else f"not read: {UNIT.get(now.kind, 'part')} {page}"
        now.store.write(("UPDATE files SET note = ?, upto = ? WHERE id = ?", (note, page, now.row)))

    def finish(self, now):
        note = now.store.db.execute("SELECT note FROM files WHERE id = ?", (now.row,)).fetchone()[0]
        if now.bad == BAD:
            note += " and all after it"
        if not now.store.db.execute("SELECT 1 FROM pages WHERE file = ?", (now.row,)).fetchone():
            now.store.finish(now.row, "error", note or "no text was found in it")
        else:
            now.store.finish(now.row, "partly" if note else "read", note)
        self.drop()


def kind_of(name):
    return os.path.splitext(name)[1].lower()


def plain(path):
    """A text file, in the form of the reader's answer."""
    pages = dict(enumerate(parts(without_long_numbers(decoded(path.read_bytes()))), 1))
    return {"pages": pages, "of": len(pages)}
