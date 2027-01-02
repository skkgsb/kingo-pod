"""What the indexes hold, for kp: podman exec … python -m search.status
prints {"<id of the folder>": what summary says}."""

import json
import sqlite3
import sys
from contextlib import closing

NOTHING = {"looked": False, "closed": {}, "read": 0, "waiting": 0, "unsupported": {}, "errors": [], "pages": 0}


def summary(db):
    """Of one folder's index. looked: whether the folder was looked at since
    the start; until then, what is new in it is not known. closed: what of it
    could not be opened, {"rules/": why}, with "" for the folder itself."""
    looked, closed = db.execute("SELECT looked, closed FROM meta").fetchone()
    one = lambda sql: db.execute(f"SELECT count(*) FROM {sql}").fetchone()[0]
    return {
        **NOTHING,
        "looked": bool(looked),
        "closed": json.loads(closed),
        "read": one("files WHERE live = 1 AND state = 'read'"),
        "waiting": one("files WHERE live >= 0 AND state = 'waiting'"),
        "unsupported": dict(db.execute("SELECT note, count(*) AS n FROM files WHERE live = 1 AND state = 'unsupported' GROUP BY note ORDER BY n DESC, note")),
        "errors": [list(r) for r in db.execute("SELECT name, note FROM files WHERE live >= 0 AND (state IN ('error', 'closed') OR state = 'read' AND note != '') ORDER BY name")],
        "pages": one("pages p JOIN files f ON f.id = p.file AND f.live = 1"),
    }


def main():
    from .access import DATA, Access  # not the worker: loading numpy takes longer than all this

    access, out = Access(), {}
    access.load()
    if access.mark is None:
        sys.exit("the list of the folders cannot be read")
    for id in sorted(access.folders):
        try:
            with closing(sqlite3.connect(f"file:{DATA / id}.sqlite?mode=ro", uri=True, timeout=30)) as db:
                out[id] = summary(db)
        except sqlite3.DatabaseError:  # not made yet, or damaged and soon made anew
            out[id] = NOTHING
    print(json.dumps(out, ensure_ascii=False))


if __name__ == "__main__":
    main()
