"""A folder with documents, as this container sees it: only to read, and never
through a link. A link in one project's folder could lead to the folder of
another project, which is in this container too."""

import errno
import hashlib
import os
import stat
import unicodedata
from typing import NamedTuple


class File(NamedTuple):
    path: str  # below the folder, as the file system writes it
    size: int
    changed: int  # when, in nanoseconds


def nfc(text):
    """A Mac may write ü and 한 as several characters; here they are one."""
    return unicodedata.normalize("NFC", text)


def look(root):
    """({name: File}, what in it could not be opened: "" for the folder itself,
    "rules/" for one in it). Raises OSError when it is not there."""
    found, closed = {}, set()

    def fail(e):
        raise e

    os.close(os.open(root, os.O_RDONLY | os.O_DIRECTORY))  # one that is gone is no empty one
    for at, folders, files, fd in os.fwalk(root, onerror=fail, follow_symlinks=False):
        below = os.path.relpath(at, root) + "/" if at != str(root) else ""
        folders[:] = sorted(f for f in folders if not f.startswith("."))
        for name in list(folders):
            try:
                os.close(os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd))
            except OSError as e:
                folders.remove(name)
                if e.errno not in (errno.ENOTDIR, errno.ELOOP, errno.ENOENT):  # a link, or gone since
                    closed.add(nfc(f"{below}{name}/"))
        for name in files:
            if name.startswith((".", "~$")):  # ~$: Office has a document open
                continue
            try:
                s = os.stat(name, dir_fd=fd, follow_symlinks=False)
            except OSError as e:
                if e.errno != errno.ENOENT:
                    closed.add(nfc(below))
                continue
            if stat.S_ISREG(s.st_mode):
                found.setdefault(nfc(below + name), File(below + name, s.st_size, s.st_mtime_ns))
    return found, tuple(sorted(closed))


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
