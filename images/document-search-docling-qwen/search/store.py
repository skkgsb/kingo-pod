"""The index of one folder: one SQLite file with its documents' text page by
page, and for each passage of a page its words and a vector."""

import json
import os
import sqlite3
import threading
from contextlib import closing, contextmanager
from pathlib import Path

import numpy as np

from . import text as T
from .embedder import TooLong

MAKE = "1"  # another number makes every index anew
VECTORS = 80  # passages of one page at most: of a very long table, the rest has its words only
HEAD = 200_000  # characters that surely hold them
SCHEMA = """
-- looked: whether the folder was looked at since the start. closed: what of it
-- could not be opened, {"rules/": why}, with "" for the folder itself
CREATE TABLE meta(make TEXT NOT NULL, looked INTEGER NOT NULL DEFAULT 0, closed TEXT NOT NULL DEFAULT '{}');
-- One row for each document. live 1: it is searched. 0: a new version that is
-- still to be read, and until then the old one is searched. -1: it is gone,
-- but one that comes may be the same, moved.
-- state: waiting (also while it is read, with its pages up to upto), read (with
-- a note when not all of it could be), closed (it could not be opened, and is
-- tried again), error, or unsupported (the note is its kind).
-- AUTOINCREMENT: the number of one that is gone never comes back.
CREATE TABLE files(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, live INTEGER NOT NULL, mark TEXT NOT NULL,
  changed INTEGER NOT NULL, state TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', sha TEXT, unit TEXT NOT NULL,
  count INTEGER NOT NULL DEFAULT 0, upto INTEGER NOT NULL DEFAULT 0, UNIQUE(name, live));
CREATE INDEX files_sha ON files(sha);
CREATE TABLE pages(id INTEGER PRIMARY KEY AUTOINCREMENT, file INTEGER NOT NULL REFERENCES files ON DELETE CASCADE,
  number INTEGER NOT NULL, body TEXT NOT NULL, UNIQUE(file, number));
CREATE TABLE passages(id INTEGER PRIMARY KEY AUTOINCREMENT, page INTEGER NOT NULL REFERENCES pages ON DELETE CASCADE,
  start INTEGER NOT NULL, stop INTEGER NOT NULL, vector BLOB);
CREATE INDEX passages_page ON passages(page);
CREATE VIRTUAL TABLE words USING fts5(name, body, content='', contentless_delete=1, tokenize='porter unicode61');
CREATE TRIGGER passages_gone AFTER DELETE ON passages BEGIN DELETE FROM words WHERE rowid = old.id; END;
"""
SHOWN = "JOIN pages p ON p.id = s.page JOIN files f ON f.id = p.file AND f.live = 1"


class Store:
    def __init__(self, path):
        self.path, self.id = str(path), Path(path).stem
        self.version, self.lock, self.cached = 0, threading.Lock(), None
        self.broken = False  # the worker makes it anew
        self.seen = None  # the files at the last look
        self.tried = set()  # what could not be opened, until it gets another try: {(its row, changed)}
        self.db = None
        try:
            self.db = self.open()
            made = self.db.execute("SELECT make FROM meta").fetchone()
        except sqlite3.DatabaseError as e:  # new, or broken; not one that is only busy
            if isinstance(e, sqlite3.OperationalError) and "no such table" not in str(e):
                raise
            made = None
        if made != (MAKE,):
            if self.db:
                self.db.close()
            delete(self.path)
            self.db = self.open()
            self.db.execute("PRAGMA journal_mode = WAL")
            self.db.executescript(SCHEMA)
            self.db.execute("INSERT INTO meta(make) VALUES (?)", (MAKE,))
        self.said = None
        self.say(False, {})

    def open(self):
        db = sqlite3.connect(self.path, timeout=30, isolation_level=None, check_same_thread=False)
        try:
            db.execute("PRAGMA foreign_keys = ON")
            db.execute("PRAGMA synchronous = NORMAL")
        except BaseException:
            db.close()
            raise
        return db

    def reader(self):
        """A connection of its own for one question."""
        return closing(self.open())

    @contextmanager
    def change(self):
        """Several steps as one."""
        with self.db:
            self.db.execute("BEGIN IMMEDIATE")
            yield self.db
        self.version += 1

    def write(self, sql, values):
        with self.change() as db:
            db.execute(sql, values)

    def say(self, looked, closed):
        if (looked, closed) != self.said:
            self.db.execute("UPDATE meta SET looked = ?, closed = ?", (looked, json.dumps(closed)))
            self.said = looked, closed

    def check(self):
        """After an error: is it this index that is broken?"""
        try:
            with self.reader() as db:
                self.broken = db.execute("PRAGMA quick_check(1)").fetchone() != ("ok",)
        except sqlite3.DatabaseError as e:
            self.broken = broken(e)

    # ---- writing, by the worker alone

    def add_page(self, file, name, number, body, embedder):
        """Puts a page into the index. One that the old version of the document
        has too brings its vectors along."""
        body = T.nfc(body)
        old = self.db.execute("SELECT p.id FROM pages p JOIN files f ON f.id = p.file WHERE f.name = ? AND f.id != ? AND p.body = ?", (name, file, body)).fetchone()
        self.put(file, name, number, body, self.passages(old[0]) if old else passages(embedder, os.path.basename(name), body))

    def copy_pages(self, source, file, name):
        """The pages of a document that is here already under another name."""
        self.write("DELETE FROM pages WHERE file = ?", (file,))  # of a copy that was stopped
        for page, number, body in self.db.execute("SELECT id, number, body FROM pages WHERE file = ? ORDER BY number", (source,)).fetchall():
            self.put(file, name, number, body, self.passages(page))

    def passages(self, page):
        return self.db.execute("SELECT start, stop, vector FROM passages WHERE page = ? ORDER BY start", (page,)).fetchall()

    def put(self, file, name, number, body, passages):
        name = T.spaced(name)
        with self.change() as db:
            if passages:
                page = db.execute("INSERT INTO pages(file, number, body) VALUES (?, ?, ?)", (file, number, body)).lastrowid
            for start, stop, vector in passages:
                id = db.execute("INSERT INTO passages(page, start, stop, vector) VALUES (?, ?, ?, ?)", (page, start, stop, vector)).lastrowid
                db.execute("INSERT INTO words(rowid, name, body) VALUES (?, ?, ?)", (id, name, T.spaced(body[start:stop])))
            db.execute("UPDATE files SET upto = ? WHERE id = ?", (number, file))

    def finish(self, file, state, note):
        """The document is done; a new version takes the place of the old."""
        with self.change() as db:
            db.execute("DELETE FROM files WHERE live = 1 AND id != ? AND name = (SELECT name FROM files WHERE id = ?)", (file, file))
            db.execute("UPDATE files SET state = ?, note = ?, live = 1 WHERE id = ?", (state, note, file))

    # ---- searching: (rank, page, start, stop) of passages, the best first,
    # until so many pages have one

    def by_meaning(self, db, question, pages):
        places, all = self.vectors(db)
        if not places:
            return []
        close = np.concatenate([all[i : i + 4096].astype(np.float32) @ question for i in range(0, len(all), 4096)])
        return until(pages, ((-float(close[i]), *places[i]) for i in np.argsort(-close)))

    def by_word(self, db, word, pages):
        query = T.match(word)
        return until(pages, db.execute(f"SELECT bm25(words, 2.0, 1.0) AS r, s.page, s.start, s.stop FROM words JOIN passages s ON s.id = words.rowid {SHOWN}"
            " WHERE words MATCH ? ORDER BY r", (query,))) if query else []

    def vectors(self, db):
        """The passages that are searched: their places and vectors."""
        with self.lock:
            version = self.version
            if self.cached is None or self.cached[0] != version:
                # 2 KB for each passage: the old ones go first, and the new
                # ones come one by one, so that they are never here twice
                self.cached, places, all = None, [], bytearray()
                for *place, vector in db.execute(f"SELECT s.page, s.start, s.stop, s.vector FROM passages s {SHOWN} WHERE s.vector IS NOT NULL"):
                    places.append(place)
                    all += vector
                self.cached = (version, places, np.frombuffer(all, np.float16).reshape(len(places), -1) if places else None)
            return self.cached[1:]

    def close(self):
        self.db.close()


def until(pages, rows):
    """The rows of searching up to so many pages. Not so many rows: a long
    table has hundreds, and would take the place of other documents."""
    seen = set()
    for row in rows:
        seen.add(row[1])
        if len(seen) > pages:
            return
        yield row


def passages(embedder, title, body):
    """The passages of a page, (start, stop, vector) each."""
    head = body[:HEAD]
    more = len(body) > HEAD
    cuts = T.cut(head, embedder.lengths(head)) if head.strip() else []
    n = min(VECTORS, max(0, len(cuts) - more))  # the head may end within a word
    out = [p for a, b in cuts[:n] for p in vectors(embedder, title, body, a, b)]
    at = cuts[n][0] if n < len(cuts) else 0 if more else len(body)
    while body[at:].strip():
        stop = len(body)
        if stop > at + 3000:
            stop = body.find("\n", at + 1500, at + 3000) + 1 or body.rfind(" ", at + 1500, at + 3000) + 1 or at + 3000
        out.append((at, stop, None))
        at = stop
    return out


def vectors(embedder, title, body, a, b):
    """The passage with its vector; in halves when it is too long after all."""
    try:
        yield a, b, embedder.vector(f"{title}\n{body[a:b]}").astype(np.float16).tobytes()
    except TooLong:
        middle = (a + b) // 2
        yield from vectors(embedder, title, body, a, middle)
        yield from vectors(embedder, title, body, middle, b)


def broken(e):
    """Whether an error of SQLite says that the file is damaged."""
    return (getattr(e, "sqlite_errorcode", None) or 0) & 0xFF in (sqlite3.SQLITE_CORRUPT, sqlite3.SQLITE_NOTADB)


def delete(path):
    for end in ("", "-wal", "-shm"):
        if os.path.exists(path + end):
            os.unlink(path + end)
