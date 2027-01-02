"""Who may search which folder: kp writes it, outside of every project, to
/access/access.json, and this container can only read it:

    {"tokens": {"<sha256 of a project's token>": {"<the folder's name for its agent>": "<id>", …}}}

The documents of a folder are in /folders/<id>, and its index in /data."""

import hashlib
import json
import re
from pathlib import Path

from .text import nfc

FILE, DATA = Path("/access/access.json"), Path("/data")


class Access:
    def __init__(self, file=FILE):
        self.file, self.mark = file, None  # None: the list was never read
        self.tokens, self.folders = {}, set()

    def load(self):
        """Reads the list again when it changed. A list that cannot be read
        changes nothing: kp may be writing it."""
        try:
            stat = self.file.stat()
            mark = (stat.st_ino, stat.st_size, stat.st_mtime_ns)
            if mark == self.mark:
                return
            listed = json.loads(self.file.read_text(encoding="utf-8"))["tokens"]
            tokens = {token: {nfc(name): id for name, id in folders.items() if re.fullmatch(r"[a-z0-9]{1,40}", id)} for token, folders in listed.items()}
        except (OSError, ValueError, KeyError, TypeError, AttributeError):
            return
        self.mark, self.tokens, self.folders = mark, tokens, {id for folders in tokens.values() for id in folders.values()}

    def of(self, token):
        """The folders a token opens, {name: id}; None for a token nobody has."""
        self.load()
        return self.tokens.get(hashlib.sha256(token.encode()).hexdigest())
