#!/bin/sh
# Copy the Live13CLI Remote Script into Live's User Library.
# LIVE_USER_LIBRARY: the User Library folder, when it is not the default
# (~/Music/Ableton/User Library; on Windows, in Git Bash: Documents/Ableton/User Library).
# Undo: delete the destination folder.
set -eu
src="$(cd "$(dirname "$0")" && pwd)/remote_script/Live13CLI"
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) default_lib="$USERPROFILE/Documents/Ableton/User Library" ;;
  *) default_lib="$HOME/Music/Ableton/User Library" ;;
esac
lib="${LIVE_USER_LIBRARY:-$default_lib}"
dst="$lib/Remote Scripts/Live13CLI"
mkdir -p "$dst"
rm -rf "$dst/__pycache__"
# stale *.py of this script (a file renamed or removed since the last install); only in $dst
find "$dst" -maxdepth 1 -type f -name '*.py' -exec rm -f {} +
cp "$src/__init__.py" "$src/handlers.py" "$src/tcp_listener.py" "$dst/"
echo "installed to $dst"
