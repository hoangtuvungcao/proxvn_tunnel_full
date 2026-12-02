#!/bin/sh
# ProxVN package pre-remove: .deb ($1 = remove|upgrade|deconfigure|failed-upgrade)
# and .rpm ($1 = 0 on erase, 1 on upgrade). Only a real removal stops the timer.
set -e
case "${1:-}" in
  remove|deconfigure|0)
    if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
      systemctl disable --now proxvn-package-update.timer >/dev/null 2>&1 || true
    fi ;;
esac
exit 0
