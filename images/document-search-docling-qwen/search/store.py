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

MAKE = "1"  # another number makes every index anew
VECTORS = 80  # passages of one page at most; a long table has its words only
SCHEMA = """
CREATE TABLE meta(make TEXT);
-- one row for each document. live 1: it is searched. 0: a new version that is
-- still being read, and until it is done the old one is searched. -1: it is
-- gone, but one that comes may be the same, moved
CREATE TABLE files(id INTEGER PRIMARY KEY, name TEXT NOT NULL, live INTEGER NOT NULL, mark TEXT NOT NULL, changed INTEGER NOT NULL,
  state TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', sha TEXT, unit TEXT NOT NULL DEFAULT '', count INTEGER NOT NULL DEFAULT 0,
  upto INTEGER NOT NULL DEFAULT 0, UNIQUE(name, live));
CREATE INDEX files_sha ON files(sha);
CREATE TABLE pages(id INTEGER PRIMARY KEY, file INTEGER NOT NULL REFERENCES files ON DELETE CASCADE, number INTEGER NOT NULL,
  body TEXT NOT NULL, same BLOB NOT NULL, UNIQUE(file, number));
CREATE TABLE passages(id INTEGER PRIMARY KEY, page INTEGER NOT NULL REFERENCES pages ON DELETE CASCADE, start INTEGER NOT NULL,
  stop INTEGER NOT NULL, vector BLOB);
CREATE INDEX passages_page ON passages(page);
CREATE VIRTUAL TABLE words USING fts5(name, body, content='', contentless_delete=1, tokenize='porter unicode61');
CREATE TRIGGER pages_gone AFTER DELETE ON pages BEGIN DELETE FROM words WHERE rowid = old.id; END;
"""
SHOWN = "JOIN files f ON f.id = p.file AND f.live = 1"


class Store:
    def __init__(self, path):
        self.path, self.version, self.lock, self.cached = str(path), 0, threading.Lock(), None
        try:
            self.db = self.open()
            made = self.db.execute("SELECT make FROM meta").fetchone()
        except sqlite3.DatabaseError as e:  # new, or broken; not one that is only busy
            if isinstance(e, sqlite3.OperationalError) and "no such table" not in str(e):
                raise
            made = None
        if made != (MAKE,):
            delete(self.path)
            self.db = self.open()
            self.db.execute("PRAGMA journal_mode = WAL")
            self.db.executescript(SCHEMA)
            self.db.execute("INSERT INTO meta VALUES (?)", (MAKE,))

    def open(self):
        db = sqlite3.connect(self.path, timeout=30, isolation_level=None, check_same_thread=False)
        db.row_factory = None
        db.execute("PRAGMA foreign_keys = ON")
        db.execute("PRAGMA synchronous = NORMAL")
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
            self.db.execute("ROLLBACK")
            raise
        self.version += 1

    # ---- writing, by the worker alone

    def add_page(self, file, name, number, body, embedder):
        """Puts a page into the index, with its words and vectors, at once."""
        steps, title = [], os.path.basename(name)
        if body:
            cuts = T.cut(body, embedder.lengths(body))
            passages = [p for a, b in cuts[:VECTORS] for p in vectors(embedder, title, body, a, b)] + [(a, b, None) for a, b in cuts[VECTORS:]]
            same = hashlib.sha256(" ".join(body.split()).encode()).digest()[:16]
            page = self.db.execute("SELECT COALESCE(MAX(id), 0) + 1 FROM pages").fetchone()[0]
            steps = [
                ("INSERT INTO pages VALUES (?, ?, ?, ?, ?)", (page, file, number, body, same)),
                ("INSERT INTO words(rowid, name, body) VALUES (?, ?, ?)", (page, T.spaced(name.replace("_", " ")), T.spaced(body))),
                *(("INSERT INTO passages(page, start, stop, vector) VALUES (?, ?, ?, ?)", (page, a, b, v if v is None else v.astype(np.float16).tobytes())) for a, b, v in passages),
            ]
        self.write(*steps, ("UPDATE files SET upto = ? WHERE id = ?", (number, file)))

    def copy_pages(self, source, file, name):
        """The pages of a document that is here already under another name."""
        for page, number, body, same in self.db.execute("SELECT id, number, body, same FROM pages WHERE file = ? ORDER BY number", (source,)).fetchall():
            new = self.db.execute("SELECT COALESCE(MAX(id), 0) + 1 FROM pages").fetchone()[0]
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
                rows = db.execute(f"SELECT s.page, s.start, s.stop, s.vector FROM passages s JOIN pages p ON p.id = s.page {SHOWN} WHERE s.vector IS NOT NULL").fetchall()
                all = np.frombuffer(b"".join(r[3] for r in rows), np.float16).reshape(len(rows), -1).astype(np.float32) if rows else None
                self.cached = (version, [r[:3] for r in rows], all)
            return self.cached[1:]

    def by_meaning(self, db, question, limit=50):
        """[(how close, page, start, stop)], the best passage of each page."""
        rows, all = self.vectors(db)
        if not rows:
            return []
        close, best = all @ question, {}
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


def delete(path):
    for end in ("", "-wal", "-shm"):
        if os.path.exists(path + end):
            os.unlink(path + end)
