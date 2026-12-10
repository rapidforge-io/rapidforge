#!/bin/sh
set -e

# Still root here: a mounted volume arrives owned by root, so /data has to be
# handed to the app user before dropping privileges.
if [ "$(id -u)" = "0" ]; then
  mkdir -p /data /app
  chown -R rapidforge:rapidforge /data /app

  # Persist the gh CLI config across Fly deploys: symlink $HOME/.config/gh ->
  # /data/.config/gh so only one volume is needed.
  su rapidforge -s /bin/sh -c 'mkdir -p /data/.config/gh /app/.config && rm -rf /app/.config/gh && ln -sf /data/.config/gh /app/.config/gh'

  exec setpriv --reuid=rapidforge --regid=rapidforge --init-groups "$@"
fi

exec "$@"
