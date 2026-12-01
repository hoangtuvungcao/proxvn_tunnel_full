#!/usr/bin/env python3
"""Build a deterministic web tar.gz without relying on GNU-specific tar options."""

import argparse
import gzip
import os
from pathlib import Path
import tarfile
import tempfile


def package(source, output, epoch=0):
    if epoch < 0 or epoch > 2**32 - 1:
        raise ValueError("SOURCE_DATE_EPOCH must be between 0 and 4294967295")
    source = Path(source).resolve()
    output = Path(output).absolute()
    if not source.is_dir():
        raise ValueError(f"web source is not a directory: {source}")
    if not (source / "index.html").is_file():
        raise ValueError(f"web source is missing root index.html: {source}")
    if output.resolve().is_relative_to(source):
        raise ValueError("web archive must be outside the source directory")
    paths = [source, *sorted(source.rglob("*"), key=lambda path: path.relative_to(source).as_posix())]
    for path in paths:
        if path.is_symlink() or not (path.is_file() or path.is_dir()):
            raise ValueError(f"web source contains a link or special file: {path}")
    output.parent.mkdir(parents=True, exist_ok=True)
    descriptor, temporary = tempfile.mkstemp(prefix=".web-", suffix=".tar.gz", dir=output.parent)
    staged = Path(temporary)
    try:
        with os.fdopen(descriptor, "wb") as raw:
            with gzip.GzipFile(filename="", mode="wb", fileobj=raw, mtime=epoch, compresslevel=9) as compressed:
                with tarfile.open(fileobj=compressed, mode="w", format=tarfile.GNU_FORMAT) as archive:
                    for path in paths:
                        relative = path.relative_to(source).as_posix()
                        info = tarfile.TarInfo("." if relative == "." else f"./{relative}")
                        info.mtime = epoch
                        info.uid = info.gid = 0
                        info.uname = info.gname = ""
                        info.mode = 0o755 if path.is_dir() else 0o644
                        if path.is_dir():
                            info.type = tarfile.DIRTYPE
                            archive.addfile(info)
                        else:
                            info.size = path.stat().st_size
                            with path.open("rb") as contents:
                                archive.addfile(info, contents)
            staged.chmod(0o644)
            raw.flush()
            os.fsync(raw.fileno())
        os.replace(staged, output)
    finally:
        staged.unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--epoch", type=int, help="fixed timestamp; defaults to SOURCE_DATE_EPOCH or 0")
    args = parser.parse_args()
    try:
        epoch = args.epoch if args.epoch is not None else int(os.environ.get("SOURCE_DATE_EPOCH", "0"))
        package(args.source, args.output, epoch)
    except (OSError, ValueError, tarfile.TarError) as error:
        parser.exit(1, f"Web packaging failed: {error}\n")


if __name__ == "__main__":
    main()
