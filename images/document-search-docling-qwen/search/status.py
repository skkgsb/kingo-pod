"""What the indexes hold, for kp: podman exec … python -m search.status
prints {"<id of the folder>": what summary says}."""

import json
import sqlite3
import sys
from contextlib import closing

from .text import ONLY_ONLINE

NOTHING = {"looked": False, "closed": {}, "read": 0, "waiting": 0, "unsupported": {}, "errors": [], "online": [], "pages": 0}


def summary(db):
    """Of one folder's index. looked: whether the folder was looked at since
    the start; until then, what is new in it is not known. closed: what of it
    could not be opened, {"rules/": why}, with "" for the folder itself.
    online: what of it is only online, files, folders and "" for the folder
    itself; it is in neither closed nor errors. What waits in a folder that
    cannot be opened is not named besides it."""
    looked, closed = db.execute("SELECT looked, closed FROM meta").fetchone()
    one = lambda sql: db.execute(f"SELECT count(*) FROM {sql}").fetchone()[0]
    closed, errors, waiting = json.loads(closed), [], 0
    shut = tuple(closed)
    online = [name for name, why in closed.items() if why == ONLY_ONLINE]
    for name in online:
        del closed[name]
    for name, state, note in db.execute("SELECT name, state, note FROM files WHERE live >= 0 AND (state IN ('waiting', 'closed', 'error') OR state = 'read' AND note != '') ORDER BY name"):
        if state in ("waiting", "closed") and name.startswith(shut):
            continue
        if state == "waiting":
            waiting += 1
        elif note.endswith(ONLY_ONLINE):
            online.append(name)
        else:
            errors.append([name, note])
    return {
        **NOTHING,
        "looked": bool(looked),
        "closed": closed,
        "read": one("files WHERE live = 1 AND state = 'read'"),
        "waiting": waiting,
        "unsupported": dict(db.execute("SELECT note, count(*) AS n FROM files WHERE live = 1 AND state = 'unsupported' GROUP BY note ORDER BY n DESC, note")),
        "errors": errors,
        "online": online,
        "pages": one("pages p JOIN files f ON f.id = p.file AND f.live = 1"),
    }


def main():
    from .access import Access
    from .worker import DATA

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
