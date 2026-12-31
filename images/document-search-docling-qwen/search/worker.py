"""Keeps the indexes as the folders are: looks at them every few seconds,
reads what is new, the newest first, and drops what is gone. One thread does
all of it, in small steps, so that a new document never waits for a book."""

import sqlite3
import threading
import time
from collections import deque
from pathlib import Path

from . import folder as F
from .embedder import Refused
from .reader import KINDS, READER, Kind, Reader, kind_of
from .store import Store, broken, delete

FOLDERS, DATA = Path("/folders"), Path("/data")
LOOK = 5  # seconds between two looks
AGAIN = 300  # seconds until a document that could not be opened gets another try
BAD = 5  # pages in a row that cannot be read end a document
OTHER = Kind("part", 0, 0)  # a kind that it cannot read


class Now:
    """The document that is being read."""

    def __init__(self, store, row, kind, copy):
        self.store, self.row, self.kind, self.copy = store, row, kind, copy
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
        self.stores, self.now, self.said = {}, None, set()
        self.again = 0  # when what could not be opened gets another try
        self.done = threading.Event()

    def run(self):
        while not self.done.is_set():
            began = looked = time.monotonic()
            pause = LOOK
            try:
                self.look()
                looked = time.monotonic()  # many files take long: there is always time to read, too
                pause = max(LOOK, 10 * (looked - began))
                self.work(looked + pause)
            except Exception as e:  # tried again at the next look
                self.say(e)
            self.done.wait(max(0, looked + pause - time.monotonic()))

    def say(self, e):
        """Each error once."""
        if (say := f"! {type(e).__name__}: {e}") not in self.said:
            print(say, flush=True)
            self.said.add(say)

    def work(self, until=float("inf")):
        """Reads what waits, until it is time for the next look."""
        while task := self.next():
            self.on(self.step, *task)
            if self.done.is_set() or time.monotonic() > until:
                return
        # nothing waits: what is gone goes for good
        self.reader.rest()
        self.drop()
        for store in self.stores.values():
            self.on(self.sweep, store)

    def sweep(self, store):
        if store.db.execute("SELECT 1 FROM files WHERE live = -1").fetchone():
            store.write("DELETE FROM files WHERE live = -1", ())

    def on(self, do, store, *args):
        """Does something with one index. A damaged one holds up no other: the
        next look makes it anew."""
        try:
            return do(store, *args)
        except sqlite3.DatabaseError as e:
            if not broken(e):
                raise
            store.broken = True

    def drop(self):
        if self.now:
            self.now.copy.unlink(missing_ok=True)
            self.now = None

    # ---- looking

    def look(self):
        self.access.load()
        if self.access.mark is None:
            return
        for store in [s for s in self.stores.values() if s.broken]:
            print(f"the index of the folder {store.id} is damaged and is made anew", flush=True)
            self.forget(store.id)
        for id in self.access.folders - self.stores.keys():
            self.stores[id] = Store(self.data / f"{id}.sqlite")
        # a folder that no project searches any more
        for id in {p.stem for p in self.data.glob("*.sqlite")} - self.access.folders:
            self.forget(id)
        again = time.monotonic() > self.again
        if again:
            self.again = time.monotonic() + AGAIN
        for store in self.stores.values():
            try:
                self.on(self.compare, store, again)
            except Exception as e:  # the other folders do not wait for it
                self.say(e)

    def forget(self, id):
        if self.now and self.now.store.id == id:
            self.drop()
        if store := self.stores.pop(id, None):
            store.close()
        delete(str(self.data / f"{id}.sqlite"))

    def compare(self, store, again):
        found, closed = F.look(self.folders / store.id)
        if "" in closed:  # not there now; its index stays
            store.seen = None
            return store.say(True, closed)
        if again:
            store.tried.clear()
        before, store.seen = store.seen, found
        if before is None:
            return
        known = {}  # name -> {live: (mark, state)}
        for name, *row, live in store.db.execute("SELECT name, mark, state, live FROM files WHERE live >= 0"):
            known.setdefault(name, {})[live] = row
        for name, file in found.items():
            if before.get(name) != file:  # new, or somebody is still writing it
                continue
            mark = f"{READER} {file.size} {file.changed}"
            old, new = (known.get(name, {}).get(live, ("", "")) for live in (1, 0))
            if old[0] == mark:
                if new[0]:
                    store.write("DELETE FROM files WHERE name = ? AND live = 0", (name,))
                continue
            if new[0] == mark:
                continue
            kind = kind_of(name)
            unit, _, most = KINDS.get(kind, OTHER)
            state, note = ("waiting", "") if kind in KINDS else ("unsupported", kind)
            if state == "waiting" and file.size > most << 20:
                state, note = "error", f"it is larger than {most} MB"
            # an old version is searched until the new one is read
            live = 0 if state == "waiting" and old[1] in ("read", "error", "unsupported") else 1
            with store.change() as db:
                db.execute("DELETE FROM files WHERE name = ? AND live IN (0, ?)", (name, live))
                db.execute("INSERT INTO files(name, live, mark, changed, state, note, unit) VALUES (?, ?, ?, ?, ?, ?, ?)",
                    (name, live, mark, file.changed, state, note, unit))
        gone = [(n,) for n in known if n not in found and n not in before and not n.startswith(tuple(closed))]
        if gone:
            with store.change() as db:
                db.executemany("DELETE FROM files WHERE name = ? AND live != 1", gone)
                db.executemany("UPDATE files SET live = -1 WHERE name = ?", gone)
        store.say(True, closed)

    # ---- reading

    def next(self):
        """The newest document that waits, (its store, its row). One that could
        not be opened comes after those, and stays closed until it is open."""
        waiting = [(store, row) for store in self.stores.values() if not store.broken and (row := self.on(self.newest, store))]
        return max(waiting, key=lambda w: w[1][:2], default=None)

    def newest(self, store):
        rows = store.db.execute("SELECT state = 'waiting', changed, id, name, sha, upto FROM files WHERE live >= 0 AND state IN ('waiting', 'closed') ORDER BY 1 DESC, changed DESC, name")
        return next((row for row in rows if (row[2], row[1]) not in store.tried and row[3] in (store.seen or {})), None)

    def step(self, store, row):
        *_, file, name, _, upto = row
        now = self.now
        if now is None or now.store is not store or now.row != file:
            self.drop()
            return self.begin(store, row)
        if now.pages:
            number, body = now.pages[0]
            try:
                store.add_page(file, name, number, body, self.embedder)
            except (Refused, ValueError):  # another error, such as a full disk, is not the page's: it waits
                now.tried += 1
                if now.tried < 3:
                    raise
                self.failed(now, number)
            now.pages.popleft()
            upto, now.tried = number, 0
        elif now.of is None or upto < now.of:
            self.read(now, upto)
        if self.now and now.of is not None and not now.pages and upto >= now.of:
            self.finish(now)

    def begin(self, store, row):
        """Copies the document, so that it stays the same while it is read."""
        _, changed, file, name, before, _ = row
        kind = kind_of(name)
        to = self.data / f"reading{kind}"
        try:
            sha = f"{READER} {kind} {F.copy(self.folders / store.id, store.seen[name].path, to)}"
        except OSError as e:
            to.unlink(missing_ok=True)
            store.tried.add((file, changed))
            note = f"it could not be opened: {F.why(e)}"
            if store.db.execute("SELECT 1 FROM files WHERE id = ? AND state = 'closed' AND note = ?", (file, note)).fetchone():
                return None  # as before: many files of a cloud may be only online
            return store.write("UPDATE files SET state = 'closed', note = ?, sha = NULL WHERE id = ?", (note, file))
        if sha != before:  # not the one that it began to read before a stop
            with store.change() as db:
                db.execute("DELETE FROM pages WHERE file = ?", (file,))
                db.execute("UPDATE files SET state = 'waiting', sha = ?, upto = 0, note = '' WHERE id = ?", (sha, file))
        if same := store.db.execute("SELECT id, note, count FROM files WHERE sha = ? AND id != ? AND live != 0 AND state = 'read'", (sha, file)).fetchone():
            to.unlink()
            source, note, count = same
            store.write("UPDATE files SET note = ?, count = ? WHERE id = ?", (note, count, file))
            store.copy_pages(source, file, name)
            return store.finish(file, "read", note)
        print(f"reading {name}", flush=True)
        self.now = Now(store, file, kind, to)

    def read(self, now, upto):
        store, count = now.store, KINDS[now.kind].at_once
        if upto < now.one_by_one:
            count = 1
        answer = self.reader.read(120 if count == 1 else 900, path=str(now.copy), kind=now.kind, first=upto + 1, count=count)
        if "pages" in answer:
            now.of, now.bad = answer["of"], 0
            now.pages.extend(sorted((int(n), body) for n, body in answer["pages"].items() if int(n) > upto))
            store.write("UPDATE files SET count = ?, note = CASE WHEN ? = '' THEN note ELSE ? END WHERE id = ?", (now.of, note := answer.get("note", ""), note, now.row))
        elif "broken" in answer or not count:
            store.finish(now.row, "error", answer.get("broken") or answer["error"])
            self.drop()
        elif count > 1:
            now.one_by_one = upto + count  # to find the page it is
        else:
            now.bad += 1
            self.failed(now, upto + 1)
            if now.bad == BAD:
                self.finish(now, " and all after it")

    def failed(self, now, page):
        """Names a page that is not in the index, and goes past it."""
        note = self.note(now)
        note = f"{note}, {page}" if note else f"not read: {KINDS[now.kind].unit} {page}"
        now.store.write("UPDATE files SET note = ?, upto = ? WHERE id = ?", (note, page, now.row))

    def finish(self, now, more=""):
        some = now.store.db.execute("SELECT 1 FROM pages WHERE file = ?", (now.row,)).fetchone()
        note = self.note(now) + more
        now.store.finish(now.row, "read" if some else "error", note if some else note or "no text was found in it")
        self.drop()

    def note(self, now):
        return now.store.db.execute("SELECT note FROM files WHERE id = ?", (now.row,)).fetchone()[0]
