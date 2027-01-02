"""Who may search which folder: kp writes it, outside of every project, to
/access/access.json, and this container can only read it:

    {"tokens": {"<sha256 of a token>": {"<the folder's name for its agent>": "<id>", …}},
     "outside": {"address": "search.example.org", "from": ["192.0.2.0/24", …], "keys": ["<sha256 of a token>", …]}}

The documents of a folder are in /folders/<id>, and its index in /data. A
token is a project's, or the search key of a person.
"outside" is for other computers, which ask through kp's web server: they
get an answer at this address alone, with one of these search keys alone,
and only those of the networks "from", if there are any. Without "outside",
no other computer gets in."""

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
        self.address, self.networks, self.keys = None, None, set()  # no other computer gets in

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
            address, networks, keys = None, None, set()
            if "outside" in listed:
                outside = listed["outside"]
                address, keys = outside["address"].lower(), set(outside["keys"])
                networks = [ip_network(n) for n in outside.get("from", ["0.0.0.0/0", "::/0"])]
        except (OSError, ValueError, KeyError, TypeError, AttributeError):
            return
        self.mark, self.tokens = mark, tokens
        self.address, self.networks, self.keys = address, networks, keys
        self.folders = {id for folders in tokens.values() for id in folders.values()}

    def lets_in(self, computer, address):
        """Whether another computer may ask at all: computer is its IP
        address, and address the name at which it asked. 127.0.0.1 may too:
        kp looks from there whether the address answers."""
        self.load()
        if self.address is None or address != self.address:
            return False
        try:
            ip = ip_address(computer)
        except ValueError:
            return False
        return ip.is_loopback or any(ip in n for n in self.networks)

    def of(self, token, outside=False):
        """The folders a token opens, {name: id}; None for a token nobody
        has, and, for another computer (outside), for one that is no search
        key: a project's counts on this computer alone."""
        self.load()
        known = hashlib.sha256(token.encode()).hexdigest()
        return None if outside and known not in self.keys else self.tokens.get(known)
