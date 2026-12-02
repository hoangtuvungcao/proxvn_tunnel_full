#!/bin/sh
# Upgrade only the proxvn package, using only the ProxVN repository.
# Run by proxvn-package-update.service (every six hours) or manually as root.
# A running tunnel keeps its old executable; the next start uses the new one.
set -eu
PATH=/usr/sbin:/usr/bin:/sbin:/bin
export PATH

if [ -r /etc/default/proxvn ]; then
  . /etc/default/proxvn
fi
case "$(printf '%s' "${PROXVN_AUTO_UPDATE:-true}" | tr 'A-Z' 'a-z')" in
  0|false|no|off|disabled)
    echo "proxvn: automatic package updates are disabled in /etc/default/proxvn"
    exit 0 ;;
esac
if [ "$(id -u)" != 0 ]; then
  echo "proxvn: run as root (sudo $0)" >&2
  exit 1
fi

before=$(proxvn version 2>/dev/null || true)
kind=$(cat /usr/lib/proxvn/package-managed 2>/dev/null || true)

apt_update() {
  sources=/etc/apt/sources.list.d
  if [ -f "$sources/proxvn.list" ]; then
    set -- -o "Dir::Etc::sourcelist=$sources/proxvn.list" -o Dir::Etc::sourceparts=-
  elif [ -f "$sources/proxvn.sources" ]; then
    parts=$(mktemp -d)
    trap 'rm -rf "$parts"' EXIT
    cp "$sources/proxvn.sources" "$parts/"
    set -- -o Dir::Etc::sourcelist=- -o "Dir::Etc::sourceparts=$parts"
  else
    echo "proxvn: no ProxVN APT source in $sources; nothing to do"
    exit 0
  fi
  # Keep the other repositories' lists: only ProxVN is refreshed here.
  set -- "$@" -o APT::Get::List-Cleanup=0 -o DPkg::Lock::Timeout=600
  DEBIAN_FRONTEND=noninteractive
  export DEBIAN_FRONTEND
  apt-get "$@" -q update
  apt-get "$@" -q -y --only-upgrade \
    -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold \
    install proxvn
}

case "$kind" in
  deb)
    command -v apt-get >/dev/null 2>&1 || { echo "proxvn: apt-get not found" >&2; exit 1; }
    apt_update ;;
  rpm)
    if command -v zypper >/dev/null 2>&1 && [ -f /etc/zypp/repos.d/proxvn.repo ]; then
      zypper --non-interactive --gpg-auto-import-keys --quiet refresh proxvn
      zypper --non-interactive --quiet install --from proxvn proxvn
    elif command -v dnf >/dev/null 2>&1; then
      dnf -y -q --refresh --repo=proxvn upgrade proxvn
    elif command -v yum >/dev/null 2>&1; then
      yum -y -q --disablerepo='*' --enablerepo=proxvn update proxvn
    else
      echo "proxvn: no supported package manager (dnf, yum, zypper) found" >&2
      exit 1
    fi ;;
  *)
    echo "proxvn: /usr/lib/proxvn/package-managed is missing; reinstall the package" >&2
    exit 1 ;;
esac

after=$(proxvn version 2>/dev/null || true)
if [ "$before" != "$after" ]; then
  echo "proxvn: upgraded ${before:-unknown} -> ${after:-unknown}; running tunnels keep the old version until restarted"
else
  echo "proxvn: ${after:-proxvn} is up to date"
fi
