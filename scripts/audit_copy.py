"""Single-writer local audit collector. Run under a separate trusted account."""
import argparse
import hashlib
import os
import stat
import sys

LIMIT = 8 << 20
HEADER = b"OpenDevOps audit v1\n"


def snapshot(fd):
    st = os.fstat(fd)
    if not stat.S_ISREG(st.st_mode) or st.st_size > LIMIT or st.st_nlink != 1:
        raise ValueError
    data = bytearray()
    while len(data) < st.st_size:
        chunk = os.read(fd, min(65536, st.st_size - len(data)))
        if not chunk:
            raise ValueError
        data.extend(chunk)
    return bytes(data)


def collect(source, archive, init):
    flags = getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    if not all(os.path.isabs(path) and not os.path.islink(path) for path in (source, archive)):
        raise ValueError
    src = os.open(source, os.O_RDONLY | flags)
    try:
        data = snapshot(src)
        if not data.startswith(HEADER) or not data.endswith(b"\n"):
            raise ValueError
        previous = HEADER
        for line in data[len(HEADER):].splitlines():
            checksum, sep, record = line.partition(b" ")
            if not sep or len(line) > 1024 or hashlib.sha256(previous + record).hexdigest().encode() != checksum:
                raise ValueError
            previous = checksum
        fd = os.open(archive, os.O_APPEND | os.O_RDWR | flags |
                     (os.O_CREAT | os.O_EXCL if init else 0), 0o600)
        try:
            if os.path.samestat(os.fstat(fd), os.fstat(src)):
                raise ValueError
            if os.name == "posix":
                import fcntl
                fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
            os.lseek(fd, 0, os.SEEK_SET)
            old = snapshot(fd)
            if not data.startswith(old) or not init and (not old.startswith(HEADER) or not old.endswith(b"\n")):
                raise ValueError
            tail = data[len(old):]
            if tail and os.write(fd, tail) != len(tail):
                raise OSError
            os.fsync(fd)
            print("Verified bytes", len(data), "appended", len(tail))
        finally:
            os.close(fd)
    finally:
        os.close(src)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("source")
    cli.add_argument("archive")
    cli.add_argument("--init", action="store_true")
    args = cli.parse_args()
    try:
        collect(args.source, args.archive, args.init)
    except (OSError, ValueError):
        sys.exit("Audit copy refused. Check access, chain, prefix, file type and size.")
