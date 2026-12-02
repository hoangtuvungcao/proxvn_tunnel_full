#!/usr/bin/env python3
"""Build the ProxVN client .deb/.rpm packages and the signed APT/RPM repositories.

    python3 scripts/linux-packages.py [--version X.Y.Z] [--bin-dir bin]

Inputs are the release binaries bin/client/proxvn-linux-{amd64,arm64}. Output:

    bin/apt/pool/main/p/proxvn/proxvn_<ver>_<arch>.deb    (immutable)
    bin/apt/dists/stable/{InRelease,Release,Release.gpg}
    bin/apt/dists/stable/main/binary-<arch>/{Packages,Packages.gz,by-hash/SHA256/*}
    bin/apt/proxvn-archive-keyring.{gpg,asc}
    bin/rpm/<rpmarch>/proxvn-<ver>-1.<rpmarch>.rpm         (immutable, signed)
    bin/rpm/<rpmarch>/repodata/{repomd.xml,repomd.xml.asc,<sha>-*.xml.gz}
    bin/rpm/{proxvn.repo,proxvn-archive-keyring.asc}

They are served under https://<site>/bin/, which the Cloudflare skip rule for
CLI downloads already covers. Index files are addressed by content hash, so a
CDN edge that caches an older index cannot produce a checksum mismatch.

Signing uses a GnuPG home that must never be committed: PROXVN_SIGNING_GNUPGHOME
(default ~/.config/proxvn/package-signing, created by --init-key) and optionally
PROXVN_SIGNING_KEY (fingerprint). nfpm comes from NFPM or the pinned tool cache.
"""
from __future__ import annotations

import argparse
import email.utils
import gzip
import hashlib
import io
import os
import re
import shutil
import struct
import subprocess
import sys
import tarfile
import tempfile
import time
from pathlib import Path
from xml.sax.saxutils import escape, quoteattr

ROOT = Path(__file__).resolve().parent.parent
NFPM_VERSION = "v2.49.0"
ARCHES = {"amd64": "x86_64", "arm64": "aarch64"}  # Debian arch -> RPM arch
SUITE, COMPONENT = "stable", "main"
SIGNING_UID = "ProxVN Packages <packages@proxvn.io.vn>"
VERSION_RE = re.compile(r"^\d+\.\d+\.\d+$")


def die(message: str) -> None:
    sys.exit(f"linux-packages: {message}")


def sha256(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def write_atomic(path: Path, data: bytes, mode: int = 0o644) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    tmp = path.with_name(f".{path.name}.tmp{os.getpid()}")
    tmp.write_bytes(data)
    tmp.chmod(mode)
    os.replace(tmp, path)


def gzip_bytes(data: bytes) -> bytes:
    return gzip.compress(data, compresslevel=9, mtime=0)


# --------------------------------------------------------------------------
# Signing


def gnupg_home() -> Path:
    return Path(os.environ.get("PROXVN_SIGNING_GNUPGHOME") or Path.home() / ".config/proxvn/package-signing")


def gpg(home: Path, *args: str, data: bytes | None = None) -> bytes:
    cmd = ["gpg", "--homedir", str(home), "--batch", "--yes", "--quiet", *args]
    result = subprocess.run(cmd, input=data, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)
    if result.returncode != 0:
        die(f"gpg {' '.join(args[:2])} failed: {result.stderr.decode(errors='replace').strip()}")
    return result.stdout


def signing_key(home: Path) -> str:
    if not home.is_dir():
        die(f"no signing key in {home}; create it once with --init-key and back that directory up")
    wanted = os.environ.get("PROXVN_SIGNING_KEY", "").strip()
    listing = gpg(home, "--with-colons", "--list-secret-keys").decode()
    fingerprints = [line.split(":")[9] for line in listing.splitlines() if line.startswith("fpr:")]
    if wanted:
        matches = [f for f in fingerprints if f.endswith(wanted.upper().replace(" ", ""))]
        if len(matches) != 1:
            die(f"PROXVN_SIGNING_KEY {wanted} not found in {home}")
        return matches[0]
    if not fingerprints:
        die(f"no secret key in {home}; run with --init-key")
    return fingerprints[0]


def init_key(home: Path) -> None:
    home.mkdir(parents=True, exist_ok=True)
    home.chmod(0o700)
    if gpg(home, "--with-colons", "--list-secret-keys").strip():
        print(f"signing key already present in {home}")
        return
    # RSA keeps RHEL/CentOS-era rpm and older apt able to verify signatures.
    gpg(home, "--passphrase", "", "--quick-generate-key", SIGNING_UID, "rsa4096", "sign", "never")
    print(f"created signing key {signing_key(home)} in {home}")
    print("Back this directory up offline: losing it means existing installs cannot verify new releases.")


# --------------------------------------------------------------------------
# Package building


def nfpm_binary() -> str:
    explicit = os.environ.get("NFPM")
    if explicit:
        return explicit
    cache = Path(os.environ.get("XDG_CACHE_HOME") or Path.home() / ".cache")
    binary = cache / "proxvn/quality-tools/nfpm" / NFPM_VERSION / "nfpm"
    if not binary.exists():
        print(f"Installing nfpm {NFPM_VERSION}...", file=sys.stderr)
        binary.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(["go", "install", f"github.com/goreleaser/nfpm/v2/cmd/nfpm@{NFPM_VERSION}"],
                       env={**os.environ, "GOBIN": str(binary.parent)}, check=True)
    return str(binary)


def build_packages(version: str, bin_dir: Path, work: Path, keys: dict[str, Path]) -> None:
    nfpm = nfpm_binary()
    pool = bin_dir / "apt/pool/main/p/proxvn"
    for deb_arch, rpm_arch in ARCHES.items():
        binary = bin_dir / "client" / f"proxvn-linux-{deb_arch}"
        if not binary.is_file():
            die(f"missing {binary}; run ./build-all.sh first")
        outputs = {
            "deb": pool / f"proxvn_{version}_{deb_arch}.deb",
            "rpm": bin_dir / "rpm" / rpm_arch / f"proxvn-{version}-1.{rpm_arch}.rpm",
        }
        env = {
            **os.environ,
            "PROXVN_VERSION": version, "PROXVN_ARCH": deb_arch, "PROXVN_BINARY": str(binary),
            "PROXVN_KEYRING_GPG": str(keys["gpg"]), "PROXVN_KEYRING_ASC": str(keys["asc"]),
            "PROXVN_RPM_SIGNING_KEY": str(keys["secret"]), "NFPM_RPM_PASSPHRASE": "",
        }
        for packager, dest in outputs.items():
            if dest.exists():
                print(f"  keep   {dest.relative_to(bin_dir)} (published versions are immutable)")
                continue
            target = work / f"out-{packager}-{deb_arch}"
            target.mkdir()
            subprocess.run([nfpm, "package", "--config", "packaging/linux/nfpm.yaml", "--packager", packager,
                            "--target", str(target)], cwd=ROOT, env=env, check=True, stdout=subprocess.DEVNULL)
            built = list(target.iterdir())
            if len(built) != 1:
                die(f"nfpm produced {built}")
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(built[0], dest.with_suffix(".partial"))
            os.replace(dest.with_suffix(".partial"), dest)
            dest.chmod(0o644)
            print(f"  built  {dest.relative_to(bin_dir)}")
        # Stable download links for people who install a package file by hand;
        # the package then registers the repository and keeps itself updated.
        latest = {
            "deb": bin_dir / "apt" / f"proxvn_latest_{deb_arch}.deb",
            "rpm": bin_dir / "rpm" / f"proxvn-latest.{rpm_arch}.rpm",
        }
        for packager, alias in latest.items():
            write_atomic(alias, outputs[packager].read_bytes())


# --------------------------------------------------------------------------
# APT repository


def deb_control(path: Path) -> str:
    data = path.read_bytes()
    if not data.startswith(b"!<arch>\n"):
        die(f"{path} is not a Debian package")
    offset = 8
    while offset + 60 <= len(data):
        header = data[offset:offset + 60]
        name = header[:16].decode().strip().rstrip("/")
        size = int(header[48:58].decode().strip())
        body = data[offset + 60:offset + 60 + size]
        if name.startswith("control.tar"):
            if name.endswith(".zst"):
                die("zstd control archives are not supported")
            with tarfile.open(fileobj=io.BytesIO(body), mode="r:*") as tar:
                for member in tar.getmembers():
                    if member.name.lstrip("./") == "control":
                        return tar.extractfile(member).read().decode().strip("\n")
        offset += 60 + size + (size & 1)
    die(f"{path} has no control file")
    return ""


def deb_version_key(version: str) -> tuple:
    return tuple(int(part) if part.isdigit() else part for part in re.split(r"[.\-+~]", version))


def build_apt(bin_dir: Path, home: Path, key: str) -> None:
    apt = bin_dir / "apt"
    dist = apt / "dists" / SUITE
    pool = apt / "pool"
    entries: dict[str, list[tuple[tuple, str]]] = {arch: [] for arch in ARCHES}
    for deb in sorted(pool.rglob("*.deb")):
        control = deb_control(deb)
        fields = dict(re.findall(r"^([A-Za-z-]+): ?(.*)$", control, re.M))
        arch = fields.get("Architecture")
        if arch not in entries:
            die(f"{deb}: unexpected architecture {arch}")
        data = deb.read_bytes()
        stanza = control + "\n" + "\n".join([
            f"Filename: {deb.relative_to(apt).as_posix()}",
            f"Size: {len(data)}",
            f"MD5sum: {hashlib.md5(data).hexdigest()}",  # nosec - APT index field, not security
            f"SHA1: {hashlib.sha1(data).hexdigest()}",  # nosec - APT index field, not security
            f"SHA256: {sha256(data)}",
        ])
        entries[arch].append((deb_version_key(fields.get("Version", "0")), stanza))

    index_lines = []
    for arch in ARCHES:
        stanzas = [s for _, s in sorted(entries[arch], key=lambda e: e[0], reverse=True)]
        packages = ("\n\n".join(stanzas) + "\n").encode() if stanzas else b""
        directory = dist / COMPONENT / f"binary-{arch}"
        for name, payload in (("Packages", packages), ("Packages.gz", gzip_bytes(packages))):
            digest = sha256(payload)
            # by-hash copies first: clients that already read the new InRelease
            # fetch exactly these bytes, whatever a CDN cached for "Packages".
            write_atomic(directory / "by-hash/SHA256" / digest, payload)
            write_atomic(directory / name, payload)
            index_lines.append(f" {digest} {len(payload):>8} {COMPONENT}/binary-{arch}/{name}")

    release = "\n".join([
        "Origin: ProxVN",
        "Label: ProxVN",
        f"Suite: {SUITE}",
        f"Codename: {SUITE}",
        f"Date: {email.utils.formatdate(usegmt=True)}",
        f"Architectures: {' '.join(ARCHES)}",
        f"Components: {COMPONENT}",
        "Description: ProxVN tunnel client packages",
        "Acquire-By-Hash: yes",
        "SHA256:",
        *index_lines,
    ]) + "\n"
    release_bytes = release.encode()
    signer = ["--local-user", key, "--digest-algo", "SHA512"]
    write_atomic(dist / "Release.gpg", gpg(home, *signer, "--armor", "--detach-sign", data=release_bytes))
    write_atomic(dist / "Release", release_bytes)
    # InRelease last: it is what apt reads first and what makes the update visible.
    write_atomic(dist / "InRelease", gpg(home, *signer, "--clearsign", data=release_bytes))
    print(f"  apt    {sum(len(v) for v in entries.values())} package(s) indexed, InRelease signed")


# --------------------------------------------------------------------------
# RPM repository

RPM_TAGS = {
    "name": 1000, "version": 1001, "release": 1002, "epoch": 1003, "summary": 1004,
    "description": 1005, "buildtime": 1006, "buildhost": 1007, "size": 1009, "vendor": 1011,
    "license": 1014, "packager": 1015, "group": 1016, "url": 1020, "arch": 1022,
    "filemodes": 1030, "filesizes": 1028, "sourcerpm": 1044, "archivesize": 1046,
    "providename": 1047, "requireflags": 1048, "requirename": 1049, "requireversion": 1050,
    "provideflags": 1112, "provideversion": 1113, "dirindexes": 1116, "basenames": 1117,
    "dirnames": 1118, "recommendname": 5046, "recommendversion": 5047, "recommendflags": 5048,
    "fileflags": 1037,
}


def parse_rpm_header(data: bytes, offset: int) -> tuple[dict[int, object], int]:
    if data[offset:offset + 3] != b"\x8e\xad\xe8":
        die("bad RPM header magic")
    count, store_size = struct.unpack(">II", data[offset + 8:offset + 16])
    index_start = offset + 16
    store = index_start + count * 16
    values: dict[int, object] = {}
    for i in range(count):
        tag, kind, where, n = struct.unpack(">IIiI", data[index_start + i * 16:index_start + i * 16 + 16])
        pos = store + where
        if kind in (6, 8, 9):  # STRING, STRING_ARRAY, I18NSTRING
            items, cursor = [], pos
            for _ in range(1 if kind == 6 else n):
                end = data.index(b"\0", cursor)
                items.append(data[cursor:end].decode("utf-8", errors="replace"))
                cursor = end + 1
            values[tag] = items[0] if kind == 6 else items
        elif kind == 4:
            values[tag] = list(struct.unpack(f">{n}i", data[pos:pos + 4 * n]))
        elif kind == 3:
            values[tag] = list(struct.unpack(f">{n}H", data[pos:pos + 2 * n]))
        elif kind == 5:
            values[tag] = list(struct.unpack(f">{n}q", data[pos:pos + 8 * n]))
    return values, store + store_size


def rpm_info(path: Path) -> dict:
    data = path.read_bytes()
    if data[:4] != b"\xed\xab\xee\xdb":
        die(f"{path} is not an RPM package")
    _, sig_end = parse_rpm_header(data, 96)
    start = sig_end + (-sig_end % 8)
    header, end = parse_rpm_header(data, start)

    def get(name, default=None):
        value = header.get(RPM_TAGS[name], default)
        if isinstance(value, list) and name in ("summary", "description", "group"):
            return value[0] if value else ""
        return value

    def deps(prefix):
        names = get(f"{prefix}name", []) or []
        versions = get(f"{prefix}version", [""] * len(names)) or [""] * len(names)
        flags = get(f"{prefix}flags", [0] * len(names)) or [0] * len(names)
        return [(n, v, f) for n, v, f in zip(names, versions, flags) if not n.startswith("rpmlib(")]

    dirnames, basenames = get("dirnames", []) or [], get("basenames", []) or []
    dirindexes, modes = get("dirindexes", []) or [], get("filemodes", []) or []
    files = []
    for i, base in enumerate(basenames):
        mode = modes[i] if i < len(modes) else 0
        files.append((dirnames[dirindexes[i]] + base, (mode & 0o170000) == 0o040000))
    epoch = (get("epoch") or [0])[0]
    return {
        "name": get("name"), "version": get("version"), "release": get("release"), "epoch": epoch,
        "arch": get("arch"), "summary": get("summary", ""), "description": get("description", ""),
        "packager": get("packager", ""), "url": get("url", ""), "license": get("license", ""),
        "vendor": get("vendor", ""), "group": get("group", ""), "buildhost": get("buildhost", ""),
        "sourcerpm": get("sourcerpm", ""), "buildtime": (get("buildtime") or [0])[0],
        "installed": (get("size") or [0])[0], "archive": (get("archivesize") or [0])[0],
        "provides": deps("provide"), "requires": deps("require"), "recommends": deps("recommend"),
        "files": files, "header_range": (start, end), "sha256": sha256(data), "size": len(data),
        "mtime": int(path.stat().st_mtime), "href": path.name,
    }


def evr_attrs(evr: str) -> str:
    if not evr:
        return ""
    epoch, _, rest = evr.rpartition(":") if ":" in evr else ("0", "", evr)
    ver, _, rel = rest.partition("-")
    attrs = f' epoch={quoteattr(epoch or "0")} ver={quoteattr(ver)}'
    return attrs + (f" rel={quoteattr(rel)}" if rel else "")


def dep_xml(tag: str, items: list) -> str:
    if not items:
        return ""
    ops = {8: "EQ", 2: "LT", 4: "GT", 10: "LE", 12: "GE"}
    rows = []
    for name, version, flags in items:
        op = ops.get(flags & 0xE)
        pre = ' pre="1"' if tag == "requires" and flags & (0x40 | 0x200 | 0x400) else ""
        extra = f' flags="{op}"{evr_attrs(version)}' if op and version else ""
        rows.append(f"      <rpm:entry name={quoteattr(name)}{extra}{pre}/>")
    return f"    <rpm:{tag}>\n" + "\n".join(rows) + f"\n    </rpm:{tag}>\n"


DIR_ATTR = ' type="dir"'  # outside f-strings: Python < 3.12 forbids backslashes there


def primary_file(path: str) -> bool:
    return path.startswith("/etc/") or "/bin/" in path or path == "/usr/lib/sendmail"


def build_rpm_arch(arch_dir: Path, home: Path, key: str) -> None:
    packages = [rpm_info(p) for p in sorted(arch_dir.glob("*.rpm"))]
    primary, filelists, other = [], [], []
    for p in packages:
        version = f'<version epoch="{p["epoch"]}" ver={quoteattr(p["version"])} rel={quoteattr(p["release"])}/>'
        ident = f'pkgid="{p["sha256"]}" name={quoteattr(p["name"])} arch={quoteattr(p["arch"])}'
        files_xml = "".join(
            f'    <file{DIR_ATTR if is_dir else ""}>{escape(f)}</file>\n'
            for f, is_dir in p["files"] if primary_file(f))
        start, end = p["header_range"]
        primary.append(
            f'<package type="rpm">\n  <name>{escape(p["name"])}</name>\n  <arch>{escape(p["arch"])}</arch>\n'
            f'  {version}\n  <checksum type="sha256" pkgid="YES">{p["sha256"]}</checksum>\n'
            f'  <summary>{escape(p["summary"])}</summary>\n  <description>{escape(p["description"])}</description>\n'
            f'  <packager>{escape(p["packager"])}</packager>\n  <url>{escape(p["url"])}</url>\n'
            f'  <time file="{p["mtime"]}" build="{p["buildtime"]}"/>\n'
            f'  <size package="{p["size"]}" installed="{p["installed"]}" archive="{p["archive"]}"/>\n'
            f'  <location href={quoteattr(p["href"])}/>\n'
            f'  <format>\n    <rpm:license>{escape(p["license"])}</rpm:license>\n'
            f'    <rpm:vendor>{escape(p["vendor"])}</rpm:vendor>\n    <rpm:group>{escape(p["group"])}</rpm:group>\n'
            f'    <rpm:buildhost>{escape(p["buildhost"])}</rpm:buildhost>\n'
            f'    <rpm:sourcerpm>{escape(p["sourcerpm"])}</rpm:sourcerpm>\n'
            f'    <rpm:header-range start="{start}" end="{end}"/>\n'
            + dep_xml("provides", p["provides"]) + dep_xml("requires", p["requires"])
            + dep_xml("recommends", p["recommends"]) + files_xml + "  </format>\n</package>\n")
        filelists.append(f"<package {ident}>\n  {version}\n" + "".join(
            f'  <file{DIR_ATTR if is_dir else ""}>{escape(f)}</file>\n' for f, is_dir in p["files"])
            + "</package>\n")
        other.append(f"<package {ident}>\n  {version}\n</package>\n")

    n = len(packages)
    documents = {
        "primary": '<?xml version="1.0" encoding="UTF-8"?>\n<metadata xmlns="http://linux.duke.edu/metadata/common" '
                   f'xmlns:rpm="http://linux.duke.edu/metadata/rpm" packages="{n}">\n' + "".join(primary) + "</metadata>\n",
        "filelists": '<?xml version="1.0" encoding="UTF-8"?>\n<filelists xmlns="http://linux.duke.edu/metadata/filelists" '
                     f'packages="{n}">\n' + "".join(filelists) + "</filelists>\n",
        "other": '<?xml version="1.0" encoding="UTF-8"?>\n<otherdata xmlns="http://linux.duke.edu/metadata/other" '
                 f'packages="{n}">\n' + "".join(other) + "</otherdata>\n",
    }
    now = int(time.time())
    repodata = arch_dir / "repodata"
    data_xml = []
    for kind, text in documents.items():
        raw = text.encode()
        packed = gzip_bytes(raw)
        digest = sha256(packed)
        write_atomic(repodata / f"{digest}-{kind}.xml.gz", packed)
        data_xml.append(
            f'  <data type="{kind}">\n    <checksum type="sha256">{digest}</checksum>\n'
            f'    <open-checksum type="sha256">{sha256(raw)}</open-checksum>\n'
            f'    <location href="repodata/{digest}-{kind}.xml.gz"/>\n    <timestamp>{now}</timestamp>\n'
            f'    <size>{len(packed)}</size>\n    <open-size>{len(raw)}</open-size>\n  </data>\n')
    repomd = ('<?xml version="1.0" encoding="UTF-8"?>\n<repomd xmlns="http://linux.duke.edu/metadata/repo" '
              f'xmlns:rpm="http://linux.duke.edu/metadata/rpm">\n  <revision>{now}</revision>\n'
              + "".join(data_xml) + "</repomd>\n").encode()
    write_atomic(repodata / "repomd.xml.asc", gpg(home, "--local-user", key, "--armor", "--detach-sign", data=repomd))
    write_atomic(repodata / "repomd.xml", repomd)
    print(f"  rpm    {arch_dir.name}: {n} package(s) indexed")


REPO_FILE = """[proxvn]
name=ProxVN
baseurl=https://proxvn.io.vn/bin/rpm/$basearch
enabled=1
gpgcheck=1
repo_gpgcheck=0
gpgkey=https://proxvn.io.vn/bin/rpm/proxvn-archive-keyring.asc
metadata_expire=6h
"""


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--version")
    parser.add_argument("--bin-dir", default=str(ROOT / "bin"))
    parser.add_argument("--init-key", action="store_true", help="create the signing key if missing, then exit")
    parser.add_argument("--index-only", action="store_true", help="rebuild repository metadata without packaging")
    args = parser.parse_args()
    home = gnupg_home()
    if args.init_key:
        init_key(home)
        return
    version = args.version or re.search(r'const Version = "([^"]+)"',
                                        (ROOT / "src/backend/internal/tunnel/messages.go").read_text()).group(1)
    if not VERSION_RE.match(version):
        die(f"invalid version {version!r}")
    bin_dir = Path(args.bin_dir).resolve()
    key = signing_key(home)
    with tempfile.TemporaryDirectory(prefix="proxvn-pkg-") as tmp:
        work = Path(tmp)
        os.chmod(work, 0o700)
        keys = {"gpg": work / "keyring.gpg", "asc": work / "keyring.asc", "secret": work / "secret.asc"}
        keys["gpg"].write_bytes(gpg(home, "--export", key))
        keys["asc"].write_bytes(gpg(home, "--armor", "--export", key))
        if not args.index_only:
            keys["secret"].write_bytes(gpg(home, "--armor", "--export-secret-keys", key))
            keys["secret"].chmod(0o600)
            print(f"ProxVN {version} Linux packages:")
            build_packages(version, bin_dir, work, keys)
            keys["secret"].unlink()
        write_atomic(bin_dir / "apt/proxvn-archive-keyring.gpg", keys["gpg"].read_bytes())
        write_atomic(bin_dir / "apt/proxvn-archive-keyring.asc", keys["asc"].read_bytes())
        write_atomic(bin_dir / "rpm/proxvn-archive-keyring.asc", keys["asc"].read_bytes())
        write_atomic(bin_dir / "rpm/proxvn.repo", REPO_FILE.encode())
    build_apt(bin_dir, home, key)
    for rpm_arch in ARCHES.values():
        build_rpm_arch(bin_dir / "rpm" / rpm_arch, home, key)


if __name__ == "__main__":
    main()
