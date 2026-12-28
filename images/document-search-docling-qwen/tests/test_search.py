"""The search without its models: the build runs this (Dockerfile). The
vectors are made of the words' letters, and the reader is a stand-in."""

import hashlib
import json
import os
import random
import tempfile
import unittest
from pathlib import Path

import numpy as np

from search import find, server, text, worker
from search.access import Access
from search.status import summary


class Words:
    """Texts with the same words get close vectors."""

    asked = 0

    def lengths(self, body):
        return [len(c.encode()) for c in body]

    def vector(self, body):
        self.asked += 1
        if "UNSPEAKABLE" in body:
            raise RuntimeError("the model for the search answered 500")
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
        self.asked.append((first, count))
        pages = json.loads(Path(path).read_text())
        if pages == "broken":
            return {"broken": "it needs a password"}
        piece = {str(n): pages[n - 1] for n in range(first, min(first + count, len(pages) + 1))}
        return {"error": "bad page"} if "BAD" in piece.values() else {"pages": piece, "of": len(pages)}

    def stop(self):
        pass


class Search(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.addCleanup(lambda: [s.close() for s in self.worker.stores.values()])
        self.root = Path(self.tmp.name)
        for d in ("folders/a", "folders/b", "data"):
            (self.root / d).mkdir(parents=True)
        self.allow({"a": "Chair", "b": "Course"}, {"one": ["a"], "both": ["a", "b"], "none": []})
        self.access = Access(self.root / "access.json")
        self.reader = Pages()
        self.worker = self.new()

    def new(self):
        for s in self.worker.stores.values() if hasattr(self, "worker") else ():
            s.close()
        w = worker.Worker(self.access, Words(), self.root / "folders", self.root / "data", self.reader)
        server.access, server.embedder, server.worker = self.access, w.embedder, w
        return w

    def allow(self, folders, tokens):
        tokens = {hashlib.sha256(t.encode()).hexdigest(): ids for t, ids in tokens.items()}
        (self.root / "access.new").write_text(json.dumps({"folders": folders, "tokens": tokens}))
        os.replace(self.root / "access.new", self.root / "access.json")

    def put(self, name, content, folder="a"):
        p = self.root / "folders" / folder / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(content if isinstance(content, str) else json.dumps(content))
        return p

    def settle(self, looks=2):
        for _ in range(looks):
            self.worker.look()
        while task := self.worker.next():
            self.worker.step(*task)
        self.worker.rest()

    def ask(self, question, token="one", folder=""):
        class Ctx:
            headers = {"authorization": f"Bearer {token}"}

        chosen, problem = server.places(Ctx, folder)
        return problem or server.find(chosen, question, 8)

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
        self.assertIn("Trains", server.show([("Chair", self.worker.stores["a"])], "rules/Travel.pdf", "3"))

    def test_rights(self):
        self.put("open.md", "The guests park in lot C")
        self.put("secret.md", "The guests pay a secret price", "b")
        self.settle()
        self.assertNotIn("secret", self.ask("guests secret price"))
        self.assertIn("secret.md", self.ask("guests secret price", "both"))
        self.assertNotIn("open.md", self.ask("guests", "both", "Course"))
        # a folder of somebody else looks like one that does not exist
        self.assertEqual(self.ask("guests", "one", "Course"), "There is no folder 'Course'. The folders are: Chair")
        self.assertIn("no folder with documents", self.ask("guests", "none"))
        self.assertIsNone(self.access.of("nobody"))
        self.assertIsNone(self.access.of(""))
        # taken away: at once, and the index goes when nobody uses it
        self.allow({"a": "Chair"}, {"one": ["a"], "both": ["a"]})
        self.assertNotIn("secret.md", self.ask("guests secret price", "both"))
        self.worker.look()
        self.assertEqual([p.name for p in (self.root / "data").glob("b.*")], [])
        # a list that cannot be read changes nothing
        (self.root / "access.json").write_text("{")
        self.worker.look()
        self.assertIn("open.md", self.ask("guests"))

    def test_changes(self):
        old = self.put("Prices.pdf", ["The caterer costs 500 won", "Second page"])
        self.put("Gone.md", "The old barrier code")
        self.settle()
        self.assertIn("500 won", self.ask("caterer costs"))
        # the old text is found until the new one is read
        old.write_text(json.dumps(["The caterer costs 700 won", "Second page"]))
        (self.root / "folders/a/Gone.md").unlink()
        self.worker.look()
        self.worker.look()
        self.assertIn("500 won", self.ask("caterer costs"))
        self.assertIn("1 documents are not read yet", self.ask("caterer costs"))
        self.settle(0)
        self.assertIn("700 won", self.ask("caterer costs"))
        self.assertNotIn("500 won", self.ask("caterer costs"))
        self.assertNotIn("Gone.md", self.ask("old barrier code"))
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

    def test_bad_pages(self):
        self.put("Book.pdf", [*[f"Chapter {i}" for i in range(1, 13)], "BAD", *[f"Chapter {i}" for i in range(14, 31)]])
        self.put("Locked.pdf", '"broken"')
        self.put("Hopeless.pdf", ["Start", *["BAD"] * 40])
        self.put("Letter.hwp", "x")
        self.put("Empty.pdf", ["", ""])
        self.settle()
        s = self.state()
        self.assertEqual(s["unsupported"], {".hwp": 1})
        self.assertEqual(dict(s["errors"]), {
            "Book.pdf": "not read: page 13",
            "Empty.pdf": "no text was found in it",
            "Hopeless.pdf": "not read: page 2, 3, 4, 5, 6 and all after it",
            "Locked.pdf": "it needs a password",
        })
        self.assertIn("page 30", self.ask("chapter 30"))
        self.assertIn(".hwp 1", self.ask("chapter 30"))

    def test_a_page_the_model_refuses(self):
        """It holds up nothing: tried three times, then named."""
        self.put("Odd.pdf", ["Start", "UNSPEAKABLE", "End of it"])
        self.put("Other.md", "The guests park in lot C")
        for _ in range(2):
            self.worker.look()
        tries = 0
        while task := self.worker.next():
            try:
                self.worker.step(*task)
            except RuntimeError:
                tries += 1
        self.assertEqual((tries, self.state()["errors"]), (2, [["Odd.pdf", "not read: page 2"]]))
        self.assertIn("Odd.pdf, page 3", self.ask("end of it"))
        self.assertIn("Other.md", self.ask("guests"))

    def test_a_long_table(self):
        """Its words are all found, and the model does not work for hours."""
        rows = "\n".join(f"| Customer {i} | Street {i} | code{i}x |" for i in range(3000))
        self.put("Customers.pdf", [rows])
        self.settle()
        self.assertLess(self.worker.embedder.asked, 90)
        self.assertIn("code2987x", self.ask("code2987x"))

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
        for _ in range(2):
            self.worker.look()
        for _ in range(16):  # the copy, the first ten pages, five of the next
            self.worker.step(*self.worker.next())
        self.assertIn("page 3", self.ask("chapter 3"))  # what is read is found already
        self.reader.asked.clear()
        self.worker = self.new()
        self.settle()
        self.assertGreater(self.reader.asked[0][0], 10)
        self.assertEqual(self.state()["pages"], 30)

    def test_the_newest_first(self):
        self.put("Book.pdf", [f"Chapter {i}" for i in range(1, 31)])
        os.utime(self.root / "folders/a/Book.pdf", (1, 1))
        for _ in range(2):
            self.worker.look()
        for _ in range(4):
            self.worker.step(*self.worker.next())
        self.put("Today.md", "The meeting is in room 9B112")
        for _ in range(2):
            self.worker.look()
        for _ in range(4):
            self.worker.step(*self.worker.next())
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
        for _ in range(2):
            self.worker.look()
        (a / "real").rename(a / ".away")
        (a / "real").symlink_to("../b")
        self.worker.step(*self.worker.next())
        self.assertIn("could not be opened", self.state()["errors"][0][1])
        self.assertNotIn("price", self.ask("secret price"))

    def test_a_folder_that_is_away(self):
        self.put("open.md", "The guests park in lot C")
        self.settle()
        self.assertEqual(self.ask("guests", "both", "Course"), "Nothing was found.")  # nothing in it yet
        (self.root / "folders/a").rename(self.root / "folders/away")
        self.settle(3)
        self.assertIn("open.md", self.ask("guests"))

    def test_a_folder_that_is_closed(self):
        self.put("in/open.md", "The guests park in lot C")
        self.settle()
        look = worker.F.look
        worker.F.look = lambda root: ({}, ["in"])
        try:
            self.settle(3)
        finally:
            worker.F.look = look
        self.assertIn("open.md", self.ask("guests"))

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

    def test_words(self):
        self.assertEqual(text.words("Was kostet das Hotel in Busan? 안국 매장의 월세는"), ["kostet", "Hotel", "Busan", "안국", "매장", "월세"])
        self.assertEqual(text.words("Who gets 120,000 won, and why?"), ["120,000", "gets", "won"])
        self.assertEqual([text.match(w) for w in ("Busan", "월세", "DEC-0054", "--")], ['"Busan"*', '"월 세"', '"DEC 0054"', None])
        rows = "\n".join(["| Day | Cakes |", "|---|---|", *[f"| {i} | {2 * i} |" for i in range(500)], "", "End"])
        self.assertIn("(471 more rows of numbers are not in the index.)\n\nEnd", text.without_long_numbers(rows))

    def test_pages_of(self):
        self.assertEqual([server.pages_of(p) for p in ("3", "3-7", "3-", "-4", "")], [(3, 3), (3, 7), (3, 10**9), (1, 4), (1, 10**9)])


if __name__ == "__main__":
    unittest.main()
