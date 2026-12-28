"""What the indexes hold, for kp: podman exec … python -m search.status"""

import json
import sqlite3
from contextlib import closing


def summary(db):
    """Of one folder's index."""
    states = dict(db.execute("SELECT state, count(*) FROM files WHERE live = 1 GROUP BY state"))
    # a new version that is being read; the old one is searched meanwhile
    newer = db.execute("SELECT count(*) FROM files WHERE live = 0").fetchone()[0]
    return {
        "away": db.execute("SELECT away FROM meta").fetchone()[0],
        "read": states.get("read", 0) + states.get("partly", 0),
        "waiting": states.get("waiting", 0) + states.get("reading", 0) + newer,
        "unsupported": dict(db.execute("SELECT note, count(*) AS n FROM files WHERE live = 1 AND state = 'unsupported' GROUP BY note ORDER BY n DESC, note")),
        "errors": [list(r) for r in db.execute("SELECT name, note FROM files WHERE live = 1 AND state IN ('error', 'partly', 'closed') ORDER BY name")],
        "pages": db.execute("SELECT count(*) FROM pages p JOIN files f ON f.id = p.file AND f.live = 1").fetchone()[0],
    }


def main():
    from .access import Access
    from .worker import DATA

    access, out = Access(), {}
    access.load()
    for id, name in access.folders.items():
        try:
            with closing(sqlite3.connect(f"file:{DATA / id}.sqlite?mode=ro", uri=True, timeout=30)) as db:
                out[id] = {"name": name, **summary(db)}
        except sqlite3.DatabaseError:  # not made yet, or damaged and soon made anew
            out[id] = {"name": name, "away": "its index is not made yet", "read": 0, "waiting": 0, "unsupported": {}, "errors": [], "pages": 0}
    print(json.dumps(out, ensure_ascii=False))


if __name__ == "__main__":
    main()
