"""Searches the indexes of several folders at once: by meaning and by words,
in turns."""

from collections import Counter, defaultdict
from itertools import zip_longest
from typing import NamedTuple

from .text import words

PAGES = 50  # of each list, and more for a long one: copies of a page count as one


class Hit(NamedTuple):
    folder: str
    file: str
    unit: str
    number: int
    text: str
    size: int  # of the page, in characters
    also: list  # other documents with the very same page


def search(places, embedder, question, limit):
    """places: [(the folder's name, its Store)]. Meaning finds what a question
    asks in other words, words find a number or a name; no weight suits both
    (measured), so the hits come from the two lists in turns. Meaning begins,
    unless somebody looks up one to three words, such as 9B112."""
    vector = embedder.question(question)
    asked = words(question)
    dbs = [store.open() for _, store in places]
    most = max(PAGES, 3 * limit)

    def ranked(rows):
        """The passages of all folders, the best first: (folder, page), place."""
        found = sorted((rank, i, page, *place) for i, (_, store) in enumerate(places) for rank, page, *place in rows(store, dbs[i]))
        return [((i, page), tuple(place)) for _, i, page, *place in found]

    try:
        meaning = {}  # page -> its best passage
        for page, place in ranked(lambda store, db: store.by_meaning(db, vector, most)):
            meaning.setdefault(page, place)
        # each word on its own: a page counts more the more of the words it
        # has, and the higher they put it
        points, has = Counter(), defaultdict(Counter)
        for word in asked:
            passages = ranked(lambda store, db: store.by_word(db, word, most))
            for page, place in passages:
                has[page][place] += 1
            for n, page in enumerate(list(dict.fromkeys(page for page, _ in passages))[:most]):
                points[page] += 1 / (61 + n)
        lists = [list(meaning)[:most], [page for page, _ in points.most_common()]]
        if len(question.split()) == len(asked) <= 3:
            lists.reverse()

        hits = {}
        for i, page in dict.fromkeys(page for pair in zip_longest(*lists) for page in pair if page):
            row = dbs[i].execute("SELECT f.name, f.unit, p.number, p.body FROM pages p JOIN files f ON f.id = p.file WHERE p.id = ?", (page,)).fetchone()
            if row is None:  # gone since
                continue
            file, unit, number, body = row
            same = " ".join(body.split())
            if same in hits:
                hits[same].also.append(file)
                continue
            if len(hits) == limit:
                break
            # what fits by meaning and what has the most of the words may be far
            # apart in a long page: both are shown
            spans = [meaning[i, page]] if (i, page) in meaning else []
            spans += [place for place, _ in has[i, page].most_common(1)]
            hits[same] = Hit(places[i][0], file, unit, number, shown(body, spans), len(body), [])
        return list(hits.values())
    finally:
        for db in dbs:
            db.close()


def shown(body, spans):
    (a, b), *more = sorted(spans)
    for c, d in more:
        if c > b:
            return f"{body[a:b].strip()}\n…\n{body[c:d].strip()}"
        b = max(b, d)
    return body[a:b].strip()
