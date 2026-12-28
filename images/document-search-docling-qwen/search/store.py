"""The index of one folder: one SQLite file with its documents' text page by
page, the words of each page, and a vector for each passage."""

import hashlib
import os
import sqlite3
import threading
from contextlib import closing

import numpy as np

from . import text as T
from .embedder import TooLong
from .folder import nfc

MAKE = "1"  # another number makes every index anew
VECTORS = 80  # passages of one page at most; a long table has its words only
TOKENIZE = "tokenize='porter unicode61'"
SCHEMA = f"""
-- away: what of the folder could not be looked at, in words
CREATE TABLE meta(make TEXT, away TEXT);
-- one row for each document. live 1: it is searched. 0: a new version that is
-- still being read, and until it is done the old one is searched. -1: it is
-- gone, but one that comes may be the same, moved
-- AUTOINCREMENT: the number of one that is gone never comes back
CREATE TABLE files(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, live INTEGER NOT NULL, mark TEXT NOT NULL, changed INTEGER NOT NULL,
  state TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', sha TEXT, unit TEXT NOT NULL DEFAULT '', count INTEGER NOT NULL DEFAULT 0,
  upto INTEGER NOT NULL DEFAULT 0, UNIQUE(name, live));
CREATE INDEX files_sha ON files(sha);
CREATE TABLE pages(id INTEGER PRIMARY KEY AUTOINCREMENT, file INTEGER NOT NULL REFERENCES files ON DELETE CASCADE, number INTEGER NOT NULL,
  body TEXT NOT NULL, same BLOB NOT NULL, UNIQUE(file, number));
CREATE TABLE passages(id INTEGER PRIMARY KEY, page INTEGER NOT NULL REFERENCES pages ON DELETE CASCADE, start INTEGER NOT NULL,
  stop INTEGER NOT NULL, vector BLOB);
CREATE INDEX passages_page ON passages(page);
CREATE VIRTUAL TABLE words USING fts5(name, body, content='', contentless_delete=1, {TOKENIZE});
CREATE TRIGGER pages_gone AFTER DELETE ON pages BEGIN DELETE FROM words WHERE rowid = old.id; END;
"""
NEXT = "SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'pages'), 0) + 1"
SHOWN = "JOIN files f ON f.id = p.file AND f.live = 1"


class Store:
    def __init__(self, path):
        self.path, self.version, self.lock, self.cached = str(path), 0, threading.Lock(), None
        self.broken = False  # the worker makes it anew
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
            self.db.execute("INSERT INTO meta VALUES (?, '')", (MAKE,))
        self.away = None
        self.say("it was not looked at yet, so what is new in it is missing")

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

    def write(self, *steps):
        """Several steps, (sql, values) each, as one."""
        self.db.execute("BEGIN IMMEDIATE")
        try:
            for sql, values in steps:
                self.db.execute(sql, values)
            self.db.execute("COMMIT")
        except BaseException:
            if self.db.in_transaction:  # a full disk ends it by itself
                self.db.execute("ROLLBACK")
            raise
        self.version += 1

    def say(self, away):
        if away != self.away:
            self.db.execute("UPDATE meta SET away = ?", (away,))
            self.away = away

    def check(self):
        """After an error: is it this index that is broken?"""
        try:
            with self.reader() as db:
                self.broken = db.execute("PRAGMA quick_check(1)").fetchone() != ("ok",)
        except sqlite3.DatabaseError as e:
            self.broken = broken(e)

    # ---- writing, by the worker alone

    def add_page(self, file, name, number, body, embedder):
        """Puts a page into the index, with its words and vectors, at once."""
        steps, title, body = [], os.path.basename(name), nfc(body)
        if body:
            cuts = T.cut(body, embedder.lengths(body))
            passages = [p for a, b in cuts[:VECTORS] for p in vectors(embedder, title, body, a, b)] + [(a, b, None) for a, b in cuts[VECTORS:]]
            same = hashlib.sha256(" ".join(body.split()).encode()).digest()[:16]
            page = self.db.execute(NEXT).fetchone()[0]
            steps = [
                ("INSERT INTO pages VALUES (?, ?, ?, ?, ?)", (page, file, number, body, same)),
                ("INSERT INTO words(rowid, name, body) VALUES (?, ?, ?)", (page, T.spaced(name.replace("_", " ")), T.spaced(body))),
                *(("INSERT INTO passages(page, start, stop, vector) VALUES (?, ?, ?, ?)", (page, a, b, v if v is None else v.astype(np.float16).tobytes())) for a, b, v in passages),
            ]
        self.write(*steps, ("UPDATE files SET upto = ? WHERE id = ?", (number, file)))

    def copy_pages(self, source, file, name):
        """The pages of a document that is here already under another name."""
        for page, number, body, same in self.db.execute("SELECT id, number, body, same FROM pages WHERE file = ? ORDER BY number", (source,)).fetchall():
            new = self.db.execute(NEXT).fetchone()[0]
            self.write(
                ("INSERT INTO pages VALUES (?, ?, ?, ?, ?)", (new, file, number, body, same)),
                ("INSERT INTO words(rowid, name, body) VALUES (?, ?, ?)", (new, T.spaced(name.replace("_", " ")), T.spaced(body))),
                ("INSERT INTO passages(page, start, stop, vector) SELECT ?, start, stop, vector FROM passages WHERE page = ?", (new, page)),
                ("UPDATE files SET upto = ? WHERE id = ?", (number, file)),
            )

    def finish(self, file, state, note=""):
        """The document is done; a new version takes the place of the old."""
        name, live = self.db.execute("SELECT name, live FROM files WHERE id = ?", (file,)).fetchone()
        old = [] if live else [("DELETE FROM files WHERE name = ? AND live = 1", (name,))]
        self.write(*old, ("UPDATE files SET state = ?, note = ?, live = 1 WHERE id = ?", (state, note, file)))

    # ---- searching

    def vectors(self, db):
        """The passages that are searched: their pages, places and vectors."""
        with self.lock:
            version = self.version
            if self.cached is None or self.cached[0] != version:
                # 2 KB for each passage: the old ones go first, and the new
                # ones come one by one, so that they are never here twice
                self.cached, rows, all = None, [], bytearray()
                for *place, vector in db.execute(f"SELECT s.page, s.start, s.stop, s.vector FROM passages s JOIN pages p ON p.id = s.page {SHOWN} WHERE s.vector IS NOT NULL"):
                    rows.append(place)
                    all += vector
                self.cached = (version, rows, np.frombuffer(all, np.float16).reshape(len(rows), -1) if rows else None)
            return self.cached[1:]

    def by_meaning(self, db, question, limit=50):
        """[(how close, page, start, stop)], the best passage of each page."""
        rows, all = self.vectors(db)
        if not rows:
            return []
        close = np.concatenate([all[i : i + 4096].astype(np.float32) @ question for i in range(0, len(all), 4096)])
        best = {}
        for i in np.argsort(-close)[: 4 * limit]:
            page, start, stop = rows[i]
            best.setdefault(page, (float(close[i]), page, start, stop))
        return list(best.values())[:limit]

    def by_word(self, db, word, limit=50):
        """[(rank, page)], the lowest rank first."""
        query = T.match(word)
        return db.execute(
            f"SELECT bm25(words, 2.0, 1.0) AS r, p.id FROM words JOIN pages p ON p.id = words.rowid {SHOWN} WHERE words MATCH ? ORDER BY r LIMIT ?",
            (query, limit)).fetchall() if query else []

    def close(self):
        self.db.close()


def vectors(embedder, title, body, a, b):
    """The passage with its vector; in halves when it is too long after all."""
    try:
        yield a, b, embedder.vector(f"{title}\n{body[a:b]}")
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
