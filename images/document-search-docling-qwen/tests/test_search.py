"""The search without its models: the build runs this (Dockerfile). The
vectors are made of the words' letters, and the reader is a stand-in."""

import asyncio
import hashlib
import http.client
import json
import os
import random
import re
import socket
import sqlite3
import tempfile
import threading
import time
import unicodedata
import unittest
from contextlib import closing
from pathlib import Path
from types import SimpleNamespace
from urllib.parse import urlencode

import numpy as np
import pypdfium2
from PIL import Image
from starlette.requests import Request

from search import find, reader, server, store, text, worker
from search.access import Access
from search.embedder import Refused
from search.status import summary


class Words:
    """Texts with the same words get close vectors."""

    asked, away = 0, False

    def lengths(self, body):
        if self.away:
            raise RuntimeError("the model for the search did not start")
        return [len(c.encode()) for c in body]

    def vector(self, body):
        self.asked += 1
        if "UNSPEAKABLE" in body:
            raise Refused("the model for the search answered 500")
        v = np.full(64, 1e-3, np.float32)
        for w in body.lower().split():
            v[hashlib.sha256(w.strip(".,?:").encode()).digest()[0] % 64] += 1
        return v / np.linalg.norm(v)

    question = vector


class Pages:
    """Reads a "PDF" that is a list of pages; one that says BAD fails."""

    def __init__(self):
        self.asked = []

    def read(self, seconds, path, kind, first, count):
        if not count:
            return reader.read(path, kind, first, count)
        self.asked.append((first, count))
        pages = json.loads(Path(path).read_text())
        if pages == "broken":
            return {"broken": "it needs a password"}
        piece = {str(n): pages[n - 1] for n in range(first, min(first + count, len(pages) + 1))}
        return {"error": "bad page"} if "BAD" in piece.values() else {"pages": piece, "of": len(pages)}

    def rest(self):
        pass


class Search(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.addCleanup(lambda: [s.close() for s in self.worker.stores.values()])
        self.root = Path(self.tmp.name)
        for d in ("folders/a", "folders/b", "data"):
            (self.root / d).mkdir(parents=True)
        self.allow({"one": {"Chair": "a"}, "both": {"Chair": "a", "Course": "b"}, "none": {}})
        self.access = Access(self.root / "access.json")
        self.reader = Pages()
        self.worker = self.new()

    def new(self):
        for s in self.worker.stores.values() if hasattr(self, "worker") else ():
            s.close()
        w = worker.Worker(self.access, Words(), self.root / "folders", self.root / "data", self.reader)
        server.access, server.embedder, server.worker = self.access, w.embedder, w
        return w

    def sums(self, *tokens):
        return [hashlib.sha256(t.encode()).hexdigest() for t in tokens]

    def allow(self, tokens, **more):
        tokens = dict(zip(self.sums(*tokens), tokens.values()))
        (self.root / "access.new").write_text(json.dumps({"tokens": tokens, **more}))
        os.replace(self.root / "access.new", self.root / "access.json")

    def put(self, name, content, folder="a"):
        p = self.root / "folders" / folder / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(content if isinstance(content, str) else json.dumps(content))
        return p

    def look(self, times=2):
        for _ in range(times):
            self.worker.look()

    def steps(self, times):
        for _ in range(times):
            self.worker.step(*self.worker.next())

    def settle(self, looks=2):
        self.look(looks)
        self.worker.work()

    def places(self, token, folder="", only=()):
        """only: the folders that the address names, /mcp?folder=…"""
        query = urlencode([("folder", name) for name in only]).encode()
        request = Request({"type": "http", "headers": [(b"authorization", f"Bearer {token}".encode())], "query_string": query})
        return server.places(SimpleNamespace(request_context=SimpleNamespace(request=request)), folder)

    def door(self, computer, token="one", path="/mcp", at="search.example.org"):
        """The status that another computer gets, which asks at the address at;
        200: its request gets in. None for computer: a program here asks."""
        headers, said = [(b"authorization", f"Bearer {token}".encode()), (b"host", at.encode())], []
        if computer is not None:
            headers.append((b"kingo-pod-client", computer.encode()))

        async def app(*_):
            said.append(200)

        async def send(message):
            said.append(message.get("status"))

        scope = {"type": "http", "path": path, "headers": headers, "query_string": b"", "client": ("10.89.0.1", 50000) if computer is None else None}
        asyncio.run(server.Door(app)(scope, None, send))
        return said[0]

    def ask(self, question, token="one", folder="", results=8, only=()):
        chosen, problem = self.places(token, folder, only)
        return problem or server.careful(server.find, chosen, question, results)

    def read(self, file, pages="", token="both"):
        return server.careful(server.show, self.places(token)[0], file, pages)

    def state(self, folder="a"):
        with self.worker.stores[folder].reader() as db:
            return summary(db)

    def test_page_and_words(self):
        self.put("rules/Travel.pdf", ["Approval before a trip", "A night in Busan 120,000 won", "Trains"])
        self.put("Notes.md", "# Parking\n\nGuests park in lot C. Ticket DEC-0054.")
        self.put("한글.txt", "안국 매장의 월세는 삼백만원이다.")
        self.settle()
        self.assertIn("[1] Chair / rules/Travel.pdf, page 2\nA night in Busan", self.ask("night busan won"))
        self.assertIn("[1] Chair / Notes.md, part 1", self.ask("DEC-0054"))
        self.assertIn("한글.txt, part 1", self.ask("월세").split("[3]")[0])
        self.assertIn("Trains", self.read("rules/Travel.pdf", "3"))
        # two folders have it: nobody gets the wrong one without a word
        self.put("Notes.md", "The notes of the course", "b")
        self.settle()
        self.assertEqual(self.read("Notes.md"), "Several folders have it. Give the name with its folder: Chair / Notes.md, Course / Notes.md")
        self.assertIn("notes of the course", self.read("Course / Notes.md"))
        self.assertIn("lot C", self.read("Notes.md", token="one"))
        self.assertIn("no document", self.read("Course / Notes.md", token="one"))

    def test_written_another_way(self):
        """As a Mac takes characters apart, and as Windows writes a text."""
        self.put(unicodedata.normalize("NFD", "출장 안내.md"), unicodedata.normalize("NFD", "숙박비는 부산에서 만원이다."))
        self.settle()
        self.assertIn("[1] Chair / 출장 안내.md, part 1\n숙박비는 부산에서", self.ask("숙박비"))
        self.assertIn("숙박비는", self.read("출장 안내.md"))
        for said, code in {"방문객 주차는 C구역입니다.\n정기권은": "cp949", "it’s the dean’s office – café": "cp1252", "Größe über": "cp1252", "한글 dean’s": "utf-8", "주차 C": "utf-16"}.items():
            self.assertEqual(text.decoded(said.replace("\n", "\r\n").encode(code)), said)
        self.assertEqual(text.decoded("한글로 쓴 문장".encode() * 20 + b"\xff"), "한글로 쓴 문장" * 20 + "\ufffd")

    def test_names_and_texts_that_are_not_utf8(self):
        """As in an old ZIP and in a broken PDF. They hold up nothing."""
        old = os.path.join(os.fsencode(self.root / "folders/a"), "주차.md".encode("cp949"))
        Path(os.fsdecode(old)).write_text("The guests park in lot C")
        os.utime(old, ns=(0, 2**63 + 10**9))  # the year 2262
        self.put("Half.pdf", ["A night in Busan \ud800 costs 500"])
        self.put("Course.md", "The course", "b")
        self.settle()
        self.assertIn("[1] Chair / 주차.md", self.ask("guests"))
        self.assertIn("night in Busan ? costs", self.ask("Busan"))
        self.assertIn("Course.md", self.ask("course", "both"))

    def test_rights(self):
        self.put("open.md", "The guests park in lot C")
        self.put("secret.md", "The guests pay a secret price", "b")
        self.settle()
        self.assertNotIn("secret", self.ask("guests secret price"))
        self.assertIn("secret.md", self.ask("guests secret price", "both"))
        self.assertNotIn("open.md", self.ask("guests", "both", "Course"))
        # a folder of somebody else looks like one that does not exist
        self.assertEqual(self.ask("guests", "one", "Course"), "There is no folder 'Course'. The folders are: Chair")
        self.assertIn("no folder with documents to search now", self.ask("guests", "none"))
        self.assertIsNone(self.access.of("nobody"))
        self.assertIsNone(self.access.of(""))
        # taken away: at once, and the index goes when nobody uses it
        self.allow({"one": {"Chair": "a"}, "both": {"Chair": "a"}})
        self.assertNotIn("secret.md", self.ask("guests secret price", "both"))
        self.look(1)
        self.assertEqual([p.name for p in (self.root / "data").glob("b.*")], [])
        # a list that cannot be read changes nothing
        (self.root / "access.json").write_text("{")
        self.worker.look()
        self.assertIn("open.md", self.ask("guests"))

    def test_other_computers(self):
        """They get in at the address of the list alone, with a search key of
        "keys" alone, and with networks on it, only theirs. A change counts for
        the next request."""
        at, tokens, keys = "search.example.org", {"one": {"Chair": "a"}, "project": {"Chair": "a"}}, self.sums("one", "gone")
        here, theirs = ("127.0.0.1", "127.3.2.1", "::1"), ("192.0.2.7", "2001:db8::7")
        others, nobody = ("192.0.3.7", "198.51.100.7", "2001:db9::7", "::ffff:198.51.100.7"), ("", "nobody", "192.0.2.7, 198.51.100.7")
        every = here + theirs + others
        all, nets = {"address": at, "keys": keys}, {"address": at, "from": ["192.0.2.0/24", "2001:db8::/32"], "keys": keys}
        for outside, may in ((None, ()), (all, every), (nets, here + theirs), ({**all, "from": ["0.0.0.0/0", "::/0"]}, every), (None, ())):
            self.allow(tokens, **({} if outside is None else {"outside": outside}))
            for computer in every + nobody:
                for path in ("/mcp", "/folders", "/health"):
                    self.assertEqual(self.door(computer, path=path), 200 if computer in may else 403, (outside, computer, path))
                    self.assertEqual(self.door(computer, path=path, at="old.example.org"), 403, (outside, computer, path))
                for no in ("nobody", "", "gone", "project"):
                    self.assertEqual(self.door(computer, no), 401 if computer in may else 403, (outside, computer, no))
                self.assertEqual(self.door(computer, at="Search.Example.ORG:443"), 200 if computer in may else 403, (outside, computer))
            self.assertEqual((self.door(None), self.door(None, "project"), self.door(None, "nobody"), self.door(None, "nobody", "/health")), (200, 200, 401, 200), outside)
        # a search key that the list takes back counts here alone
        self.allow(tokens, outside={**all, "keys": []})
        self.assertEqual((self.door("192.0.2.7"), self.door(None)), (401, 200))
        # a list that cannot be read changes nothing, and lets nobody in who was out
        self.allow(tokens, outside={**all, "from": ["192.0.2.0/24"]})
        self.assertEqual(self.door("198.51.100.7"), 403)
        for broken in ({**all, "from": ["192.0.2.7/24"]}, {**all, "from": 7}, {**all, "from": None}, {"from": [], "keys": keys}, {**all, "address": None}, {"address": at}, {**all, "keys": None}, at, 7, None):
            self.allow(tokens, outside=broken)
            self.assertEqual((self.door("198.51.100.7"), self.door("192.0.2.7"), self.door("192.0.2.7", "project")), (403, 200, 401), broken)
        self.access = server.access = Access(self.root / "access.json")  # from the start
        self.assertEqual((self.door("192.0.2.7"), self.door(None)), (403, 401))

    def test_the_line(self):
        """The port is for the programs of this computer and the line for the
        others, whatever a request says of itself."""
        def doors():
            opened = server.doors(0, line)
            for s in opened:
                self.addCleanup(s.close)
            return opened

        line = self.root / "line" / "search.sock"
        self.assertEqual([s.family for s in doors()], [socket.AF_INET])  # no folder, no line
        line.parent.mkdir()
        doors()
        port, outside = doors()  # the socket of the time before is still there
        self.allow({"one": {"Chair": "a"}, "project": {"Chair": "a"}}, outside={"address": "search.example.org", "from": ["192.0.2.0/24"], "keys": self.sums("one")})

        async def app(_, __, send):
            await send({"type": "http.response.start", "status": 200, "headers": []})
            await send({"type": "http.response.body", "body": b""})

        serving = server.serving(app)
        thread = threading.Thread(target=serving.run, args=([port, outside],), daemon=True)
        thread.start()
        self.addCleanup(thread.join, 10)
        self.addCleanup(setattr, serving, "should_exit", True)
        while not serving.started and thread.is_alive():
            time.sleep(0.01)

        def ask(at, headers):
            c = http.client.HTTPConnection("search.example.org", timeout=10)
            with closing(c):
                c.sock = socket.socket(at.family)
                c.sock.connect(at.getsockname())
                c.request("GET", "/mcp", headers={"Authorization": "Bearer one", **headers})
                return c.getresponse().status

        asks, theirs = "Kingo-Pod-Client", "192.0.2.7"
        for says, status in (({}, 403), ({asks: theirs}, 200), ({asks: "198.51.100.7"}, 403), ({asks: theirs, "Host": "old.example.org"}, 403)):
            for more in ({}, {"X-Forwarded-For": "127.0.0.1"}, {"X-Forwarded-For": theirs, "Forwarded": f"for={theirs}", "X-Real-IP": theirs}):
                self.assertEqual((ask(outside, says | more), ask(port, says | more)), (status, 200), (says, more))
        project = {asks: theirs, "Authorization": "Bearer project"}
        self.assertEqual((ask(outside, project), ask(port, project)), (401, 200))

    def test_the_folders_of_an_address(self):
        """An address that names folders leaves out the others that its key
        opens, and never adds one."""
        self.allow({"one": {"Chair": "a"}, "both": {"Chair": "a", "출장 안내": "b"}})
        self.put("open.md", "The guests park in lot C")
        self.put("trip.md", "The guests pay for the trip", "b")
        self.settle()
        for only, found in {(): "ab", ("Chair",): "a", ("출장 안내",): "b", (unicodedata.normalize("NFD", "출장 안내"),): "b", ("Chair", "출장 안내", "Nothing"): "ab"}.items():
            answer = self.ask("guests", "both", only=only)
            self.assertEqual(("open.md" in answer, "trip.md" in answer), ("a" in found, "b" in found), only)
        self.assertEqual(self.ask("guests", "both", "Chair", only=["출장 안내"]), "There is no folder 'Chair'. The folders are: 출장 안내")
        for only in (["출장 안내"], ["Nothing"], [""]):  # not its own, or not there
            self.assertIn("no folder with documents to search now", self.ask("guests", "one", only=only))

    def test_what_a_key_opens(self):
        """kp on another computer shows it, with how far each folder is."""
        self.put("open.md", "The guests park in lot C")
        self.put("Two.pdf", ["A", "B"])
        nothing = {"looked": False, "closed": False, "read": 0, "waiting": 0}
        self.assertEqual(server.opened_by("one"), [{"name": "Chair", **nothing}])  # before the first look
        self.look()
        self.assertEqual(server.opened_by("one"), [{"name": "Chair", **nothing, "looked": True, "waiting": 2}])
        self.settle()
        both = server.opened_by("both")
        self.assertEqual(both, [{"name": "Chair", **nothing, "looked": True, "read": 2}, {"name": "Course", **nothing, "looked": True}])
        self.assertEqual((server.opened_by("none"), server.opened_by("nobody")), ([], []))
        (self.root / "folders/b").rmdir()
        self.look(3)
        self.assertEqual([f["closed"] for f in server.opened_by("both")], [False, True])
        for s in self.worker.stores.values():
            s.close()
        for p in (self.root / "data").glob("a.sqlite*"):
            p.write_bytes(b"no database at all" * 100)
        self.assertEqual(server.opened_by("one"), [{"name": "Chair", **nothing}])

    def test_changes(self):
        old = self.put("Prices.pdf", ["The caterer costs 500 won", "Second page"])
        self.put("Gone.md", "The old barrier code")
        self.settle()
        self.assertIn("500 won", self.ask("caterer costs"))
        # the old text is found until the new one is read
        old.write_text(json.dumps(["The caterer costs 700 won", "Second page"]))
        (self.root / "folders/a/Gone.md").unlink()
        self.look()
        self.assertIn("500 won", self.ask("caterer costs"))
        self.assertIn("1 documents are not read yet", self.ask("caterer costs"))
        asked = self.worker.embedder.asked
        self.settle(0)
        self.assertEqual(self.worker.embedder.asked, asked + 1)  # the second page is the same
        self.assertIn("700 won", self.ask("caterer costs"))
        self.assertNotIn("500 won", self.ask("caterer costs"))
        self.assertNotIn("Gone.md", self.ask("old barrier code"))
        db = self.worker.stores["a"].db
        self.assertEqual(*(db.execute(f"SELECT count(*) FROM {t}").fetchone() for t in ("passages", "words_docsize")))
        # nothing changed: nothing is read again, also after a new start
        self.reader.asked.clear()
        self.settle()
        self.worker = self.new()
        self.settle()
        self.assertEqual(self.reader.asked, [])
        self.assertIn("700 won", self.ask("caterer costs"))

    def test_still_being_written(self):
        p = self.put("Big.md", "first half")
        self.worker.look()
        p.write_text("first half and the second")
        self.worker.look()
        self.assertIsNone(self.worker.next())
        self.settle(1)
        self.assertIn("the second", self.ask("half"))

    def test_moved_and_copied(self):
        p = self.put("Rules.pdf", ["A night in Busan", "Trains to Seoul"])
        self.settle()
        n, asked = len(self.reader.asked), self.worker.embedder.asked
        (self.root / "folders/a/old").mkdir()
        p.rename(self.root / "folders/a/old/Rules 2025.pdf")
        self.put("Copy.pdf", ["A night in Busan", "Trains to Seoul"])
        self.settle(3)
        self.assertEqual((len(self.reader.asked), self.worker.embedder.asked), (n, asked))  # nothing read or put into vectors again
        answer = self.ask("night Busan")
        self.assertEqual(answer.count("A night in Busan"), 1)
        self.assertIn("the same page is in", answer)
        self.assertNotIn("/ Rules.pdf", answer)

    def test_a_copy_that_was_stopped(self):
        """It keeps the word of what is missing."""
        self.put("Book.pdf", [*[f"Chapter {i}" for i in range(1, 13)], "BAD", *[f"Chapter {i}" for i in range(14, 31)]])
        self.settle()
        self.put("Copy.pdf", (self.root / "folders/a/Book.pdf").read_text())
        a, left = self.worker.stores["a"], [None] * 20
        put = a.put
        a.put = lambda *page: (left.pop(), put(*page))
        self.look()
        with self.assertRaises(IndexError):
            self.worker.work()
        self.worker = self.new()
        self.put("Book.pdf", ["Another one"])
        os.utime(self.root / "folders/a/Book.pdf", (2e9, 2e9))
        self.settle()
        self.assertEqual((self.state()["pages"], self.state()["errors"]), (30, [["Copy.pdf", "not read: page 13"]]))

    def test_the_reader(self):
        """The process itself: it may end while it waits."""
        r, p = reader.Reader(), self.put("Notes.txt", "Guests park in lot C")
        self.addCleanup(r.stop)
        read = lambda: r.read(60, path=str(p), kind=".txt", first=1, count=0)
        self.assertEqual(read(), {"pages": {"1": "Guests park in lot C"}, "of": 1})
        r.child.kill()
        r.child.wait()
        self.assertEqual(read()["of"], 1)

    def test_pictures(self):
        grey = np.full((900, 600), 30000, np.uint16)  # 16 bits for each point
        grey[100:200] = 3000
        page = Image.fromarray(grey)
        file = self.root / "scan.tif"
        page.save(file, save_all=True, append_images=[page, page], compression="tiff_adobe_deflate")
        pdf, of = reader.as_pdf(file, 1, 2)
        with closing(pypdfium2.PdfDocument(pdf)) as pdf:
            shown = pdf[1].render().to_numpy()
            self.assertEqual((len(pdf), of, shown.max() > 250, shown.min() < 40), (2, 3, True, True))
        self.assertEqual(reader.as_pdf(file, 4, 2), (None, 3))
        # a damaged page is not the end of the others
        with Image.open(file) as picture:
            picture.seek(1)
            at = picture.tag_v2[273][0]
        with open(file, "r+b") as f:
            f.seek(at)
            f.write(b"\xee" * 40)
        with self.assertRaises(OSError):
            reader.as_pdf(file, 2, 1)
        self.assertEqual(reader.as_pdf(file, 3, 1)[1], 3)

    def test_bad_pages(self):
        self.put("Book.pdf", [*[f"Chapter {i}" for i in range(1, 13)], "BAD", *[f"Chapter {i}" for i in range(14, 31)]])
        self.put("Locked.pdf", '"broken"')
        self.put("Hopeless.pdf", ["Start", *["BAD"] * 40])
        self.put("Letter.hwp", "x")
        self.put("Empty.pdf", ["", ""])
        self.put("One.pdf", ["BAD"])
        self.settle()
        s = self.state()
        self.assertEqual(s["unsupported"], {".hwp": 1})
        self.assertEqual(dict(s["errors"]), {
            "Book.pdf": "not read: page 13",
            "Empty.pdf": "no text was found in it",
            "Hopeless.pdf": "not read: page 2, 3, 4, 5, 6 and all after it",
            "Locked.pdf": "it needs a password",
            "One.pdf": "not read: page 1",
        })
        self.assertIn("Not all of the document is here: not read: page 13", self.read("Book.pdf", "12-14"))
        self.assertIn("no text there. It has 30 pages.\n\nNot all", self.read("Book.pdf", "13"))
        self.assertEqual(self.read("Letter.hwp"), "Letter.hwp is not in the index: it cannot read .hwp")
        self.assertIn("page 30", self.ask("chapter 30"))
        self.assertIn(".hwp 1", self.ask("chapter 30"))

    def test_a_page_the_model_refuses(self):
        """It holds up nothing: tried three times, then named."""
        self.put("Odd.pdf", ["Start", "UNSPEAKABLE", "End of it"])
        self.put("Other.md", "The guests park in lot C")
        self.look()
        tries = 0
        while task := self.worker.next():
            try:
                self.worker.step(*task)
            except Refused:
                tries += 1
        self.assertEqual((tries, self.state()["errors"]), (2, [["Odd.pdf", "not read: page 2"]]))
        self.assertIn("Odd.pdf, page 3", self.ask("end of it"))
        self.assertIn("Other.md", self.ask("guests"))

    def test_the_model_is_away(self):
        """No page is given up for it."""
        self.put("Rules.pdf", ["A night in Busan", "Trains to Seoul"])
        self.worker.embedder.away = True
        for _ in range(8):
            self.look(1)
            while task := self.worker.next():
                try:
                    self.worker.step(*task)
                except RuntimeError:
                    break
        self.assertEqual((self.state()["waiting"], self.state()["errors"]), (1, []))
        self.worker.embedder.away = False
        self.settle()
        self.assertEqual((self.state()["pages"], self.state()["errors"]), (2, []))

    def test_changed_while_it_is_read(self):
        """The old pages do not go into the index as the new ones."""
        self.put("Report.pdf", [f"old {i}" for i in range(1, 11)])
        self.look()
        self.steps(4)
        self.put("Report.pdf", [f"corrected {i}" for i in range(1, 11)])
        self.settle()
        self.assertEqual(self.state()["pages"], 10)
        self.assertNotIn("old", self.read("Report.pdf"))
        # and each look finds the same new version: it does not begin anew
        self.put("Report.pdf", [f"new {i}" for i in range(1, 31)])
        self.reader.asked.clear()
        self.look()
        for _ in range(35):
            if task := self.worker.next():
                self.worker.step(*task)
            self.look(1)
        self.assertEqual(self.reader.asked, [(1, 10), (11, 10), (21, 10)])
        self.assertEqual(self.state()["waiting"], 0)

    def test_a_long_table(self):
        """Its words are all found, and the model does not work for hours."""
        rows = "\n".join(f"| Customer {i} | Street {i} | code{i}x |" for i in range(3000))
        self.put("Customers.pdf", [rows])
        self.settle()
        self.assertLess(self.worker.embedder.asked, 90)
        self.assertIn("code2987x", self.ask("code2987x"))

    def test_the_passage_with_the_words(self):
        """It is shown also when the page has another form of the word."""
        filler = "\n".join(f"Row {i} of a page about nothing at all" for i in range(60))
        self.put("Long.pdf", [f"{filler}\nThe policy of the café is in here\n{filler}"])
        self.settle()
        (hit,) = find.search([("Chair", self.worker.stores["a"])], self.worker.embedder, "policies cafe", 8)
        self.assertIn("policy of the café", hit.text)

    def test_meaning_or_words_first(self):
        self.put("Room.md", "9B112-west has a projector")
        self.put("Desk.md", "desk")
        self.settle()
        self.assertIn("[1] Chair / Room.md", self.ask("9B112 desk"))
        self.assertIn("[1] Chair / Desk.md", self.ask("Where is the desk of 9B112?"))

    def test_a_long_list(self):
        """The later ones come as a file and a page."""
        self.put("Lamps.pdf", [f"lamp {n}, bulb {n * n + 1000}" for n in range(60)])
        self.settle()
        for asked, given in ((0, 1), (8, 8), (20, 20), (30, 30), (99, 50)):
            answer = self.ask("lamp", results=asked)
            self.assertEqual(answer.count("Chair / Lamps.pdf, page"), given)
            self.assertEqual(answer.count(", bulb"), min(given, 20))
            self.assertEqual("More pages" in answer, given > 20)
        self.assertRegex(answer, r"bulb \d+\n\nMore pages, [^\n]*:\n\[21\] Chair / Lamps.pdf, page \d+\n\[22\]")

    def test_a_long_list_of_long_pages(self):
        """Each has many passages that fit, and still 50 of them come."""
        for n in range(55):
            self.put(f"Lamp {n}.md", " ".join("lamp" if k * 7 % 60 >= n else "bulb" for k in range(1190)))
        self.settle()
        self.assertEqual(len(re.findall(r"^\[\d+\] ", self.ask("lamp", results=50), re.M)), 50)

    def test_long_tables(self):
        """Pages with hundreds of passages that fit do not take the place of
        other documents."""
        self.put("Stock.pdf", ["".join(f"lamp {k} of shelf {n}\n" for k in range(20000)) for n in range(3)])
        for n in range(5):
            self.put(f"Note {n}.md", f"In room {n} there is a lamp, " + "and it stays there until the end of the term, " * 9)
        self.settle()
        self.assertEqual(len(re.findall(r"^\[\d\] ", self.ask("lamp"), re.M)), 8)

    def test_a_long_list_with_a_long_table(self):
        """read cannot give all of such a page, so its passage comes along."""
        self.put("Stock.pdf", ["".join("the lamp\n" if k == 9000 else f"chair {k} of the hall\n" for k in range(20000))])
        self.put("Lamps.pdf", [f"lamp {n}" for n in range(29)])
        self.settle()
        answer = self.ask("lamp", results=30)
        self.assertRegex(answer, r"\n\[30\] Chair / Stock.pdf, page 1\n(chair.*\n|…\n)*the lamp\n")
        self.assertIn("More pages", answer)

    def test_a_long_list_with_copies(self):
        """Each page is there three times, and still 50 come."""
        for copy in "abc":
            self.put(f"Lamps {copy}.pdf", ["lamp" + " bulb" * n for n in range(60)])
        self.settle()
        self.assertEqual(len(re.findall(r"^\[\d+\] ", self.ask("lamp", results=50), re.M)), 50)

    def test_a_damaged_index(self):
        """It is made anew, and the other folders do not wait for it."""
        self.put("open.md", "The guests park in lot C")
        self.settle()
        for damaged, found in (("files", "worker"), ("pages", "question")):
            path = str(self.root / "data/a.sqlite")
            self.worker.stores["a"].db.execute("PRAGMA wal_checkpoint(TRUNCATE)")
            with closing(sqlite3.connect(path)) as db:
                at = db.execute("SELECT rootpage FROM sqlite_master WHERE name = ?", (damaged,)).fetchone()[0]
                size = db.execute("PRAGMA page_size").fetchone()[0]
            with open(path, "r+b") as f:
                f.seek((at - 1) * size)
                f.write(b"\xee" * size)
            self.worker = self.new()
            self.put("Course.md", f"The course after {damaged}", "b")
            if found == "question":
                self.worker.look()
                self.assertIn("damaged", self.ask("guests"))
            self.settle(3)
            self.assertIn("Course.md", self.ask(f"after {damaged}", "both"))
            self.assertIn("open.md", self.ask("guests"))

    def test_a_broken_index(self):
        self.put("open.md", "The guests park in lot C")
        self.settle()
        for s in self.worker.stores.values():
            s.close()
        for p in (self.root / "data").glob("a.sqlite*"):
            p.write_bytes(b"no database at all" * 100)
        self.worker = self.new()
        self.settle()
        self.assertIn("open.md", self.ask("guests"))

    def test_goes_on_after_a_stop(self):
        self.put("Book.pdf", [f"Chapter {i}" for i in range(1, 31)])
        self.look()
        self.steps(16)  # the copy, the first ten pages, five of the next
        self.assertIn("page 3", self.ask("chapter 3"))  # what is read is found already
        self.assertIn("Not all of the document is here: only pages 1 to 13 are read so far", self.read("Book.pdf"))
        self.reader.asked.clear()
        self.worker = self.new()
        self.settle()
        self.assertGreater(self.reader.asked[0][0], 10)
        self.assertEqual(self.state()["pages"], 30)

    def test_the_newest_first(self):
        self.put("Book.pdf", [f"Chapter {i}" for i in range(1, 31)])
        os.utime(self.root / "folders/a/Book.pdf", (1, 1))
        self.look()
        self.steps(4)
        self.put("Today.md", "The meeting is in room 9B112")
        self.look()
        self.steps(4)
        self.assertIn("Today.md", self.ask("room 9B112"))
        self.settle(0)
        self.assertEqual(self.state()["pages"], 31)

    def test_links_lead_nowhere(self):
        """A program in one project cannot reach another project's folder."""
        self.put("secret.md", "The secret price is 5", "b")
        a = self.root / "folders/a"
        (a / "link.md").symlink_to("../b/secret.md")
        (a / "linked").symlink_to("../b")
        self.put("real/secret.md", "nothing here")
        self.settle()
        self.assertEqual(self.state()["read"], 1)
        self.assertNotIn("price", self.ask("secret price"))
        # the folder becomes a link after the look and before the copy
        self.put("real/secret.md", "something new here")
        self.look()
        (a / "real").rename(a / ".away")
        (a / "real").symlink_to("../b")
        self.worker.step(*self.worker.next())
        self.assertIsNone(self.worker.next())
        self.assertNotIn("price", self.ask("secret price"))
        self.assertIn("nothing here", self.read("real/secret.md", token="one"))

    def test_it_could_not_be_opened(self):
        """Later it is tried again, though the document is the same."""
        self.put("open.md", "The guests park in lot C")
        copy = worker.F.copy
        self.addCleanup(setattr, worker.F, "copy", copy)

        def no(*_):
            raise PermissionError(13, "Permission denied")

        worker.F.copy = no
        self.settle()
        self.assertEqual(self.state()["errors"], [["open.md", "it could not be opened: Permission denied"]])
        worker.F.copy = copy
        self.settle()
        self.assertNotIn("[1]", self.ask("guests"))  # not at every look
        self.worker.again = 0
        self.settle()
        self.assertIn("[1] Chair / open.md", self.ask("guests"))
        self.assertNotIn("Not in the index", self.ask("guests"))
        # a new version: the old one answers, and the agent hears of it
        self.put("open.md", "The guests park in the new lot D")
        worker.F.copy = no
        self.settle()
        self.assertIn("lot C", self.ask("guests"))
        self.assertIn("1 with a problem: open.md (it could not be opened: Permission denied)", self.ask("guests"))
        # half of it is read, and after a stop it cannot be opened for a while
        worker.F.copy = copy
        self.put("Book.pdf", [f"Chapter {i}" for i in range(1, 31)])
        self.look()
        self.steps(5)
        self.worker = self.new()
        worker.F.copy = no
        self.settle()
        worker.F.copy = copy
        self.worker.again = 0
        self.settle()
        self.assertEqual((self.state()["pages"], self.state()["errors"]), (31, []))

    def test_a_folder_that_is_away(self):
        self.put("open.md", "The guests park in lot C")
        self.settle()
        self.assertEqual(self.ask("guests", "both", "Course"), "Nothing was found.")  # nothing in it yet
        (self.root / "folders/a").rename(self.root / "folders/away")
        self.settle(3)
        self.assertIn("open.md", self.ask("guests"))
        self.assertIn("it cannot be opened now (No such file or directory)", self.ask("guests"))
        # after a new start, nobody says that nothing new is there before the look
        (self.root / "folders/away").rename(self.root / "folders/a")
        self.worker = self.new()
        self.worker.look()
        self.assertIn("not looked at yet", self.ask("guests"))
        self.settle()
        self.assertNotIn("Not in the index", self.ask("guests"))

    def test_a_folder_that_is_closed(self):
        self.put("in/deep/open.md", "The guests park in lot C")
        self.put("in/other.md", "Something else")
        self.settle()
        self.put("in/deep/new.md", "waits")
        self.look()
        real = os.open  # the build is root, and chmod does not stop root

        def no(path, *args, **more):
            if path == "deep":
                raise PermissionError(13, "Permission denied", path)
            return real(path, *args, **more)

        os.open = no
        try:
            self.settle(3)
            self.put("late.md", "What waits in there does not hold this up")
            self.settle()
        finally:
            os.open = real
        self.assertIn("open.md", self.ask("guests"))
        self.assertIn("cannot be opened now, so what is new in them is missing: in/deep/", self.ask("guests"))
        self.assertIn("late.md", self.ask("hold this up"))
        self.settle()
        self.assertIn("new.md", self.ask("waits"))
        self.assertNotIn("Not in the index", self.ask("guests"))

    def test_cut(self):
        random.seed(1)
        for _ in range(200):
            t = "".join(random.choice(["word ", "월세는 ", "\n", "\n\n", "\n## Head ", "12345 ", "é"]) for _ in range(random.randint(1, 1200)))
            left, lengths = len(t.encode()), []
            while left:
                lengths.append(min(random.randint(1, 5), left))
                left -= lengths[-1]
            pieces, covered = text.cut(t, lengths, 100, 15), set()
            for a, b in pieces:
                covered.update(range(a, b))
                self.assertLessEqual(len(t[a:b].encode()), 5 * 103)
            self.assertEqual("".join(c for i, c in enumerate(t) if i not in covered).strip(), "")
            self.assertEqual("".join("".join(text.parts(t, 300)).split()), "".join(t.split()))

    def test_no_word_is_cut(self):
        """In a long line, a number at a cut is whole in the next passage."""
        model = Words()
        for n, long in ((300, 1), (3000, 1), (60000, 1), (60000, 9)):  # also more passages than get a vector, and long tokens
            model.lengths = lambda t: [min(long, len(t) - i) for i in range(0, len(t), long)]
            for sep in (" ", " | ", "\n"):
                body = sep.join(f"DEC-{i:05}" for i in range(n))
                there = {w for a, b, _ in store.passages(model, "", body) for w in body[a:b].split()}
                self.assertEqual([w for w in body.split() if w not in there], [])

    def test_words(self):
        self.assertEqual(text.words("Was kostet das Hotel in Busan? 안국 매장의 월세는"), ["kostet", "Hotel", "Busan", "안국", "매장", "월세"])
        self.assertEqual(text.words("Who gets 120,000 won, and why?"), ["120,000", "gets", "won"])
        self.assertEqual(text.words("KTX는 9B112에서 DEC-0054의 2026년에 120,000원은"), ["DEC-0054", "120,000원", "9B112", "2026년", "KTX"])
        self.assertEqual([text.match(w) for w in ("Busan", "월세", "DEC-0054", "--")], ['"Busan"*', '"월 세"', '"DEC 0054"', None])
        rows = "\n".join(["| Day | Cakes |", "|---|---|", *[f"| {i} | {2 * i} |" for i in range(500)], "", "End"])
        grades = "\n".join(f"| 2023{i:04} | 남 | A+ |" for i in range(80))
        self.assertEqual(text.without_long_numbers(grades), grades)
        self.assertIn("(70 more", text.without_long_numbers("\n".join(f"| {i} | 1.5E-0{i % 10} |" for i in range(100))))
        self.assertIn("(471 more rows of numbers are not in the index.)\n\nEnd", text.without_long_numbers(rows))

    def test_pages_of(self):
        self.assertEqual([server.pages_of(p) for p in ("3", "3-7", "3-", "-4", "")], [(3, 3), (3, 7), (3, 10**9), (1, 4), (1, 10**9)])


if __name__ == "__main__":
    unittest.main()
