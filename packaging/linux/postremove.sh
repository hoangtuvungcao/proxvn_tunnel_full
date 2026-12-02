#!/bin/sh
# ProxVN package post-remove: .deb purge and .rpm erase ($1 = 0) delete the
# repository definition this package wrote (identified by its first line). A
# repository the administrator added by hand is left alone; so is the keyring
# while such a repository still references it.
set -e
MARK='# Managed by the proxvn package.'
case "${1:-}" in
  purge|0)
    for f in /etc/apt/sources.list.d/proxvn.list /etc/yum.repos.d/proxvn.repo /etc/zypp/repos.d/proxvn.repo; do
      if [ -f "$f" ] && head -n 1 "$f" | grep -qF "$MARK"; then
        rm -f "$f"
      fi
    done
    if [ "${1:-}" = purge ] && [ ! -e /etc/apt/sources.list.d/proxvn.list ] && [ ! -e /etc/apt/sources.list.d/proxvn.sources ]; then
      rm -f /usr/share/keyrings/proxvn-archive-keyring.gpg
    fi ;;
esac
if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload >/dev/null 2>&1 || true
fi
exit 0
