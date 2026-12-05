#!/bin/bash
# Runs formiga with the environment the ppv task needs. The systemd unit
# (scripts/systemd/cabrito-formiga.service) points ExecStart at the copy of
# this script installed to cabrito-bin/ by install-services.sh; the env vars
# live in this one place so they travel with the repo instead of living only
# on the box. PPV_CHROME is optional — resolve.js also auto-discovers a
# system Chromium — but naming it explicitly avoids surprises on a headless
# box.
export PPV_HELPER=/home/cabrito/cabrito-app/backend/formiga/ppv-helper/resolve.js
export PPV_NODE=/usr/bin/node
export PPV_CHROME=/usr/bin/chromium
exec /home/cabrito/cabrito-bin/cabrito-server formiga
