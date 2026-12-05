#!/usr/bin/env bash
# Installs cabrito's and/or formiga's systemd units from scripts/systemd/
# into /etc/systemd/system, then enables and starts them. Safe to re-run
# (e.g. after editing a unit file) — it just re-copies and restarts.
#
# Usage (run as root on the QA/prod box, from a checkout of this repo):
#   sudo scripts/install-services.sh            # installs both
#   sudo scripts/install-services.sh formiga     # installs just one
set -euo pipefail

if [[ $EUID -ne 0 ]]; then
  echo "Run this as root (sudo $0 ...)" >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
UNIT_DIR="$SCRIPT_DIR/systemd"
UNIT_TARGET=/etc/systemd/system

if [[ $# -eq 0 ]]; then
  services=(cabrito formiga)
else
  services=("$@")
fi

for service in "${services[@]}"; do
  echo "--- Installing $service ---"
  for unit in "$service.service" "$service.path" "$service-restart.service"; do
    src="$UNIT_DIR/$unit"
    if [[ ! -f "$src" ]]; then
      echo "Missing $src, skipping $unit" >&2
      continue
    fi
    install -m 0644 "$src" "$UNIT_TARGET/$unit"
  done
done

# The formiga unit's ExecStart points at scripts/bin/run-formiga.sh in the
# checkout; make sure it's executable so the unit can start.
if [[ -f "$SCRIPT_DIR/bin/run-formiga.sh" ]]; then
  chmod +x "$SCRIPT_DIR/bin/run-formiga.sh"
fi

systemctl daemon-reload

for service in "${services[@]}"; do
  systemctl enable --now "$service.path"
  systemctl enable --now "$service.service"
done

echo "--- Status ---"
systemctl --no-pager status "${services[@]/%/.service}" || true
