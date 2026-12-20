#!/bin/sh
# Put the Live13CLI Remote Script into Live's User Library.
#   ./install.sh          copy the script files (run again after each change)
#   ./install.sh --link   link the folder to this checkout instead (a junction on Windows,
#                         a symlink elsewhere): Live then reads the current files, and
#                         a change needs only a Live restart (or `live13cli reload`)
#   ./install.sh --push <folder>
#                         for a Push 3 standalone: write <folder>/Live13CLI (the script and a
#                         network.json with a port and a key) to copy onto the Push, and this
#                         computer's copy of the key, push-key. Use it with
#                         LIVE13CLI_SOCK=<that push-key> live13cli ping. Run again after each
#                         change: the key stays, only the files are new.
#                         PUSH_HOST (default push.local) and PUSH_PORT (default 47013) change
#                         the address; a new key: delete push-key first. The key crosses the
#                         Wi-Fi unencrypted: anyone listening on the same network could copy it.
# LIVE_USER_LIBRARY: the User Library folder, when it is not the default
# (~/Music/Ableton/User Library; on Windows, in Git Bash: Documents/Ableton/User Library).
# Undo: delete the destination folder (for a link, only the link goes).
set -eu
src="$(cd "$(dirname "$0")" && pwd)/remote_script/Live13CLI"
windows=false
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) windows=true; default_lib="$USERPROFILE/Documents/Ableton/User Library" ;;
  *) default_lib="$HOME/Music/Ableton/User Library" ;;
esac
lib="${LIVE_USER_LIBRARY:-$default_lib}"
dst="$lib/Remote Scripts/Live13CLI"
files="__init__.py handlers.py tcp_listener.py"

# shows_src <folder>: the folder shows this checkout's files (a link made by --link, a junction or
# a symlink). Tested with a probe file, which works for both.
shows_src() {
  [ -d "$1" ] || return 1
  probe=".install-probe-$$"
  : > "$src/$probe"
  found=1
  [ -e "$1/$probe" ] && found=0
  rm -f "$src/$probe"
  return $found
}
linked_here() { shows_src "$dst"; }

# remove_script_folder <folder>: delete a copy of the script, refusing a link to this checkout
# (deleting through it would delete the sources) and a folder that holds anything else
# (__pycache__, *.py, and for a Push copy network.json and the state folder).
remove_script_folder() {
  if shows_src "$1"; then echo "refusing: $1 is a link to $src" >&2; exit 1; fi
  for f in "$1"/* "$1"/.[!.]*; do
    [ -e "$f" ] || continue
    case "$(basename "$f")" in
      __pycache__|*.py|network.json|state) ;;
      *) echo "refusing: $1 holds $(basename "$f"), not only the script" >&2; exit 1 ;;
    esac
  done
  rm -rf "$1"
}
remove_copy() { remove_script_folder "$dst"; }

# key_folder: where live13cli looks for its key file on this computer (endpoint.go sockPath).
key_folder() {
  if $windows; then echo "$APPDATA/live13cli"; else echo "$HOME/Library/Application Support/live13cli"; fi
}

if [ "${1:-}" = "--push" ]; then
  out="${2:?usage: ./install.sh --push <folder>}"
  keys="$(key_folder)"
  laptop_key="$keys/push-key"
  if [ -f "$laptop_key" ]; then  # keep the key the Push already has
    address="$(sed -n 1p "$laptop_key")"
    key="$(sed -n 2p "$laptop_key")"
  else
    address="${PUSH_HOST:-push.local}:${PUSH_PORT:-47013}"
    key="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
    mkdir -p "$keys"
    ( umask 077; printf '%s\n%s\n' "$address" "$key" > "$laptop_key" )
  fi
  port="${address##*:}"
  [ ${#key} -ge 32 ] || { echo "the key in $laptop_key is too short: delete the file and run again" >&2; exit 1; }
  # Never into this computer's own Remote Scripts: Live here would listen on the network.
  if [ -d "$out" ] && [ -d "$lib/Remote Scripts" ] && [ "$(cd "$out" && pwd -P)" = "$(cd "$lib/Remote Scripts" && pwd -P)" ]; then
    echo "refusing: $out is this computer's Remote Scripts folder; give a folder to copy to the Push from" >&2; exit 1
  fi
  [ -e "$out/Live13CLI" ] && remove_script_folder "$out/Live13CLI"
  mkdir -p "$out/Live13CLI"
  for f in $files; do cp "$src/$f" "$out/Live13CLI/"; done
  printf '{"port": %s, "key": "%s"}\n' "$port" "$key" > "$out/Live13CLI/network.json"
  echo "wrote $out/Live13CLI for the Push ($address); this computer's key: $laptop_key"
  echo "Copy Live13CLI into the Push's User Library/Remote Scripts, restart the Push, pick Live13CLI in a"
  echo "Control Surface slot, then: LIVE13CLI_SOCK=\"$laptop_key\" live13cli ping"
  exit 0
fi

if linked_here; then
  echo "$dst is linked to $src: nothing to copy"
  exit 0
fi

if [ "${1:-}" = "--link" ]; then
  [ -e "$dst" ] && remove_copy
  mkdir -p "$(dirname "$dst")"
  if $windows; then
    MSYS_NO_PATHCONV=1 cmd /c mklink /J "$(cygpath -w "$dst")" "$(cygpath -w "$src")" > /dev/null
  else
    ln -s "$src" "$dst"
  fi
  linked_here || { echo "the link at $dst does not show $src" >&2; exit 1; }
  echo "linked $dst to $src"
  exit 0
fi

mkdir -p "$dst"
rm -rf "$dst/__pycache__"
# stale *.py of this script (a file renamed or removed since the last install); only in $dst
find "$dst" -maxdepth 1 -type f -name '*.py' -exec rm -f {} +
for f in $files; do cp "$src/$f" "$dst/"; done
echo "installed to $dst"
