#!/bin/sh
# ProxVN package post-install, shared by .deb (configure) and .rpm ($1 = 1|2).
# Registers the signed ProxVN repository, so a package downloaded by hand also
# receives updates, and enables the update timer on first installation only
# (a timer the administrator disabled stays disabled across upgrades).
set -e
REPO=https://proxvn.io.vn/bin
MARK='# Managed by the proxvn package. Remove the package (or this file) to stop ProxVN updates.'

fresh=0
case "${1:-}" in
  configure) [ -n "${2:-}" ] || fresh=1 ;;
  1) fresh=1 ;;
esac

kind=$(cat /usr/lib/proxvn/package-managed 2>/dev/null || true)
if [ "$kind" = deb ]; then
  keyring=/usr/share/keyrings/proxvn-archive-keyring.gpg
  mkdir -p /usr/share/keyrings
  # Refresh on every upgrade so a rotated signing key reaches existing systems.
  if ! cmp -s /usr/share/proxvn/proxvn-archive-keyring.gpg "$keyring"; then
    cp /usr/share/proxvn/proxvn-archive-keyring.gpg "$keyring.proxvn-new"
    chmod 0644 "$keyring.proxvn-new"
    mv -f "$keyring.proxvn-new" "$keyring"
  fi
  sources=/etc/apt/sources.list.d
  if [ -d "$sources" ] && [ ! -e "$sources/proxvn.list" ] && [ ! -e "$sources/proxvn.sources" ]; then
    printf '%s\ndeb [signed-by=%s] %s/apt stable main\n' "$MARK" "$keyring" "$REPO" > "$sources/proxvn.list"
    chmod 0644 "$sources/proxvn.list"
  fi
elif [ "$kind" = rpm ]; then
  if [ -d /etc/zypp/repos.d ]; then
    if [ ! -e /etc/zypp/repos.d/proxvn.repo ]; then
      printf '%s\n[proxvn]\nname=ProxVN\nbaseurl=%s/rpm/$basearch\nenabled=1\nautorefresh=1\ngpgcheck=1\ngpgkey=%s/rpm/proxvn-archive-keyring.asc\ntype=rpm-md\n' \
        "$MARK" "$REPO" "$REPO" > /etc/zypp/repos.d/proxvn.repo
    fi
  elif [ -d /etc/yum.repos.d ]; then
    if [ ! -e /etc/yum.repos.d/proxvn.repo ]; then
      printf '%s\n[proxvn]\nname=ProxVN\nbaseurl=%s/rpm/$basearch\nenabled=1\ngpgcheck=1\nrepo_gpgcheck=0\ngpgkey=%s/rpm/proxvn-archive-keyring.asc\nmetadata_expire=6h\n' \
        "$MARK" "$REPO" "$REPO" > /etc/yum.repos.d/proxvn.repo
    fi
  fi
fi

if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload >/dev/null 2>&1 || true
  if [ "$fresh" = 1 ]; then
    systemctl enable --now proxvn-package-update.timer >/dev/null 2>&1 || true
  fi
fi
exit 0
