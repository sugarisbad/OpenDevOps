"""Seal, verify or explicitly expire an offline audit export in a trusted directory."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import time

from audit_copy import HEADER, snapshot

MAGIC = b"OpenDevOps sealed audit v1\n"


def read(path):
    if not path.is_absolute() or path.is_symlink():
        raise ValueError
    flags = os.O_RDONLY | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    fd = os.open(path, flags)
    try:
        return snapshot(fd), os.fstat(fd)
    finally:
        os.close(fd)


def verify(raw):
    if not raw.startswith(HEADER) or not raw.endswith(b"\n"):
        raise ValueError
    last = HEADER
    for line in raw[len(HEADER):].splitlines():
        checksum, sep, data = line.partition(b" ")
        if not sep or len(line) > 1024 or hashlib.sha256(last + data).hexdigest().encode() != checksum:
            raise ValueError
        last = checksum


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("file", type=Path)
    cli.add_argument("--seal-from", type=Path)
    cli.add_argument("--days", type=int)
    cli.add_argument("--expect")
    cli.add_argument("--delete-expired", action="store_true")
    args = cli.parse_args()
    path = args.file
    if not path.is_absolute() or path.suffix != ".odexport":
        raise ValueError
    if args.seal_from:
        if args.expect or args.delete_expired or not 1 <= (args.days or 0) <= 3650:
            raise ValueError
        data, _ = read(args.seal_from)
        verify(data)
        expiry = int(time.time()) + 86400 * args.days
        sealed = MAGIC + str(expiry).encode() + b"\n" + data
        if len(sealed) > 8 << 20:
            raise ValueError
        with os.fdopen(os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY | getattr(os,"O_BINARY",0), 0o600),"wb") as out:
            out.write(sealed)
            out.flush()
            os.fsync(out.fileno())
    elif not args.expect or args.days:
        raise ValueError
    raw, st = read(path)
    checksum = hashlib.sha256(raw).hexdigest()
    if not raw.startswith(MAGIC) or args.expect and args.expect != checksum:
        raise ValueError
    until, data = raw[len(MAGIC):].split(b"\n", 1)
    verify(data)
    expired = int(until) <= time.time()
    if args.delete_expired:
        if not expired or not os.path.samestat(st, path.lstat()):
            raise ValueError
        path.unlink()
    print(json.dumps(dict(sha256=checksum, expires=int(until), deleted=args.delete_expired)))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError):
        raise SystemExit("Audit export refused. Check format, integrity, permissions and retention.")
