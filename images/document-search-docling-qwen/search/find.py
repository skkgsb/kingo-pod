"""Searches the indexes of several folders at once: by meaning and by words,
in turns."""

from itertools import zip_longest
from typing import NamedTuple

from .text import words


class Hit(NamedTuple):
    folder: str
    file: str
    unit: str
    number: int
    text: str
    also: list  # other documents with the very same page


def search(places, embedder, question, limit):
    """places: [(the folder's name, its Store)]. Meaning finds what a question
    asks in other words, words find a number or a name; no weight suits both
    (measured), so the hits come from the two lists in turns."""
    vector = embedder.question(question[:1500])  # more than the model takes at once is no question
    asked = words(question)
    dbs = [store.open() for _, store in places]
    try:
        close = sorted((hit, i) for i, (_, store) in enumerate(places) for hit in ((-c, p, a, b) for c, p, a, b in store.by_meaning(dbs[i], vector)))[:50]
        meaning = {(i, page): (start, stop) for (_, page, start, stop), i in close}
        # each word on its own: a page counts more the more of the words it
        # has, and the higher they put it
        points = {}
        for word in asked:
            ranked = sorted((r, i, page) for i, (_, store) in enumerate(places) for r, page in store.by_word(dbs[i], word))[:50]
            for n, (_, i, page) in enumerate(ranked):
                points[i, page] = points.get((i, page), 0) + 1 / (61 + n)
        return pick(places, dbs, meaning, sorted(points, key=points.get, reverse=True), asked, limit)
    finally:
        for db in dbs:
            db.close()


def pick(places, dbs, meaning, named, asked, limit):
    turns = (page for pair in zip_longest(meaning, named) for page in pair if page)
    named, hits = set(named), {}
    for i, page in dict.fromkeys(turns):
        row = dbs[i].execute("SELECT f.name, f.unit, p.number, p.body, p.same FROM pages p JOIN files f ON f.id = p.file WHERE p.id = ?", (page,)).fetchone()
        if row is None:  # gone since
            continue
        file, unit, number, body, same = row
        if same in hits:
            hits[same].also.append(file)
            continue
        if len(hits) == limit:
            break
        # what fits by meaning and what has the words may be far apart in a
        # long page: both are shown
        spans = [meaning[i, page]] if (i, page) in meaning else []
        if (i, page) in named:
            spans.append(passage(dbs[i], page, body, asked))
        hits[same] = Hit(places[i][0], file, unit, number, shown(body, spans), [])
    return list(hits.values())


def passage(db, page, body, asked):
    """The passage of a page with the most of the words."""
    low, wanted = body.lower(), [w.lower() for w in asked]
    cuts = db.execute("SELECT start, stop FROM passages WHERE page = ? ORDER BY start", (page,)).fetchall() or [(0, len(body))]
    return max(cuts, key=lambda c: sum(w in low[c[0] : c[1]] for w in wanted))


def shown(body, spans):
    (a, b), *more = sorted(spans)
    for c, d in more:
        if c > b:
            return f"{body[a:b].strip()}\n…\n{body[c:d].strip()}"
        b = max(b, d)
    return body[a:b].strip()
