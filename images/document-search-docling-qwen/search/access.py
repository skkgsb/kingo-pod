"""Who may search which folder: kp writes it, outside of every project, to
/access/access.json, and this container can only read it:

    {"folders": {"<id>": "<its name for the agent>"},
     "tokens": {"<sha256 of a project's token>": ["<id>", …]}}

The documents of a folder are in /folders/<id>."""

import hashlib
import json
import re
from pathlib import Path

from .folder import nfc

FILE = Path("/access/access.json")


class Access:
    def __init__(self, file=FILE):
        self.file, self.mark = file, None
        self.known = False  # whether the list was ever read
        self.folders, self.tokens = {}, {}

    def load(self):
        """Reads the list again when it changed. A list that cannot be read
        changes nothing: kp may be writing it."""
        try:
            stat = self.file.stat()
            mark = (stat.st_ino, stat.st_size, stat.st_mtime_ns)
            if mark == self.mark:
                return
            new = json.loads(self.file.read_text(encoding="utf-8"))
            folders = {id: nfc(name) for id, name in new["folders"].items() if re.fullmatch(r"[a-z0-9]{1,40}", id) and isinstance(name, str)}
            tokens = {t: [id for id in ids if id in folders] for t, ids in new["tokens"].items()}
        except (OSError, ValueError, KeyError, TypeError, AttributeError):
            return
        self.mark, self.known, self.folders, self.tokens = mark, True, folders, tokens

    def of(self, token):
        """The folders a token opens, {id: name}; None for a token nobody has."""
        self.load()
        ids = self.tokens.get(hashlib.sha256(token.encode()).hexdigest())
        return None if ids is None else {id: self.folders[id] for id in ids if id in self.folders}
