"""A folder with documents, as this container sees it: only to read, and never
through a link. A link in one project's folder could lead to the folder of
another project, which is in this container too."""

import errno
import hashlib
import os
import stat
from typing import NamedTuple

from .reader import KINDS, kind_of
from .text import ONLY_ONLINE, decoded, nfc

FOLDER = os.O_RDONLY | os.O_DIRECTORY
GONE = {errno.ENOTDIR, errno.ELOOP, errno.ENOENT}  # since the look, or a link now
DEEP = 40  # folders in each other


class File(NamedTuple):
    path: str  # below the folder, as the file system writes it
    size: int = 0
    changed: int = 0  # when, in nanoseconds


def why(e):
    """Why something could not be opened, for people. A Mac knows the name and
    the size of a cloud file that it did not download; whoever reads it gets
    it downloaded, but a container gets EDEADLK (lima issue 4123)."""
    return ONLY_ONLINE if e.errno == errno.EDEADLK else e.strerror or str(e)


def look(root):
    """({name: File}, {what could not be opened: why}), with "" for the folder
    itself and "rules/" for one in it."""
    found, closed = {}, {}

    def walk(fd, path_below, below):
        for entry in sorted(os.scandir(fd), key=lambda e: e.name):
            if entry.name.startswith((".", "~$")):  # ~$: Office has a document open
                continue
            path = path_below + entry.name
            name = below + nfc(decoded(os.fsencode(entry.name)))  # an old ZIP brings names that are not UTF-8
            try:
                if entry.is_dir(follow_symlinks=False):
                    name += "/"
                    if below.count("/") == DEEP:
                        raise OSError("too many folders in each other")
                    inner = os.open(entry.name, FOLDER | os.O_NOFOLLOW, dir_fd=fd)
                    try:
                        walk(inner, path + "/", name)
                    finally:
                        os.close(inner)
                elif entry.is_file(follow_symlinks=False):
                    if kind_of(name) in KINDS:
                        s = entry.stat(follow_symlinks=False)
                        found.setdefault(name, File(path, s.st_size, min(s.st_mtime_ns, 2**63 - 1)))
                    else:  # only counted: no need to ask a slow shared folder
                        found.setdefault(name, File(path))
            except OSError as e:
                if e.errno not in GONE:
                    closed[name] = why(e)

    try:
        top = os.open(root, FOLDER)
        try:
            walk(top, "", "")
        finally:
            os.close(top)
    except OSError as e:
        return {}, {"": why(e)}
    return found, closed


def copy(root, path, to):
    """Copies a file of the folder and returns its sha256. Each step on the way
    is opened without following a link, however the folder changes meanwhile."""
    *folders, name = path.split("/")
    at = os.open(root, FOLDER)
    try:
        for folder in folders:
            inner = os.open(folder, FOLDER | os.O_NOFOLLOW, dir_fd=at)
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
