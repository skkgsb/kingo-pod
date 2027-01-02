"""Who may search which folder: kp writes it, outside of every project, to
/access/access.json, and this container can only read it:

    {"tokens": {"<sha256 of a project's token>": {"<the folder's name for its agent>": "<id>", …}},
     "outside": {"address": "search.example.org", "from": ["192.0.2.0/24", …]}}

The documents of a folder are in /folders/<id>, and its index in /data.
"outside" is for other computers, which ask through kp's web server: they
get an answer at this address alone, and only those of the networks "from",
if there are any. Without "outside", no other computer gets in."""

import hashlib
import json
import re
from ipaddress import ip_address, ip_network
from pathlib import Path

from .text import nfc

FILE, DATA = Path("/access/access.json"), Path("/data")


class Access:
    def __init__(self, file=FILE):
        self.file, self.mark = file, None  # None: the list was never read
        self.tokens, self.folders = {}, set()
        self.address, self.networks = None, None  # no other computer gets in

    def load(self):
        """Reads the list again when it changed. A list that cannot be read
        changes nothing: kp may be writing it."""
        try:
            stat = self.file.stat()
            mark = (stat.st_ino, stat.st_size, stat.st_mtime_ns)
            if mark == self.mark:
                return
            listed = json.loads(self.file.read_text(encoding="utf-8"))
            tokens = {token: {nfc(name): id for name, id in folders.items() if re.fullmatch(r"[a-z0-9]{1,40}", id)} for token, folders in listed["tokens"].items()}
            address, networks = None, None
            if "outside" in listed:
                address = listed["outside"]["address"].lower()
                networks = [ip_network(n) for n in listed["outside"].get("from", ["0.0.0.0/0", "::/0"])]
        except (OSError, ValueError, KeyError, TypeError, AttributeError):
            return
        self.mark, self.tokens, self.address, self.networks = mark, tokens, address, networks
        self.folders = {id for folders in tokens.values() for id in folders.values()}

    def lets_in(self, computer, address):
        """Whether another computer may ask at all: computer is its IP
        address, and address the name at which it asked."""
        self.load()
        if self.address is None or address != self.address:
            return False
        try:
            ip = ip_address(computer)
        except ValueError:
            return False
        return ip.is_loopback or any(ip in n for n in self.networks)

    def of(self, token):
        """The folders a token opens, {name: id}; None for a token nobody has."""
        self.load()
        return self.tokens.get(hashlib.sha256(token.encode()).hexdigest())
