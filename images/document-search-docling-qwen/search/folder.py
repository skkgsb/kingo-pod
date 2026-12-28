"""A folder with documents, as this container sees it: only to read, and never
through a link. A link in one project's folder could lead to the folder of
another project, which is in this container too."""

import hashlib
import os
import stat
import unicodedata
from typing import NamedTuple


class File(NamedTuple):
    path: str  # below the folder, as the file system writes it
    size: int
    changed: int  # when, in nanoseconds


def look(root):
    """({name: File}, the folders in it that could not be opened)"""
    found, closed = {}, []
    os.close(os.open(root, os.O_RDONLY | os.O_DIRECTORY))  # one that is gone is no empty one
    for at, folders, files, fd in os.fwalk(root, onerror=lambda e: closed.append(os.path.relpath(e.filename, root)), follow_symlinks=False):
        folders[:] = sorted(f for f in folders if not f.startswith("."))
        for name in files:
            if name.startswith((".", "~$")):  # ~$: Office has a document open
                continue
            try:
                s = os.stat(name, dir_fd=fd, follow_symlinks=False)
            except OSError:
                continue
            if stat.S_ISREG(s.st_mode):
                path = os.path.normpath(os.path.join(os.path.relpath(at, root), name))
                # a Mac may write ü and 한 as several characters
                found.setdefault(unicodedata.normalize("NFC", path), File(path, s.st_size, s.st_mtime_ns))
    return found, closed


def copy(root, path, to):
    """Copies a file of the folder and returns its sha256. Each step on the way
    is opened without following a link, however the folder changes meanwhile."""
    *folders, name = path.split("/")
    at = os.open(root, os.O_RDONLY | os.O_DIRECTORY)
    try:
        for folder in folders:
            inner = os.open(folder, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=at)
            os.close(at)
            at = inner
        file = os.open(name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=at)
    finally:
        os.close(at)
    with open(file, "rb") as source, open(to, "wb") as target:
        if not stat.S_ISREG(os.fstat(file).st_mode):
            raise OSError("no regular file")
        sha = hashlib.sha256()
        while piece := source.read(1 << 20):
            sha.update(piece)
            target.write(piece)
    return sha.hexdigest()
