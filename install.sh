#!/bin/sh
# Put the Live13CLI Remote Script into Live's User Library.
#   ./install.sh          copy the script files (run again after each change)
#   ./install.sh --link   link the folder to this checkout instead (a junction on Windows,
#                         a symlink elsewhere): Live then reads the current files, and
#                         a change needs only a Live restart (or `live13cli reload`)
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

# linked_here: $dst already shows this checkout's files (a link made by --link). Tested
# with a probe file, which works for junctions and symlinks alike.
linked_here() {
  [ -d "$dst" ] || return 1
  probe=".install-probe-$$"
  : > "$src/$probe"
  found=1
  [ -e "$dst/$probe" ] && found=0
  rm -f "$src/$probe"
  return $found
}

# remove_copy: delete a copied install, refusing a folder that holds anything else.
remove_copy() {
  for f in "$dst"/* "$dst"/.[!.]*; do
    [ -e "$f" ] || continue
    case "$(basename "$f")" in
      __pycache__|*.py) ;;
      *) echo "refusing: $dst holds $(basename "$f"), not only the script" >&2; exit 1 ;;
    esac
  done
  rm -rf "$dst"
}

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
