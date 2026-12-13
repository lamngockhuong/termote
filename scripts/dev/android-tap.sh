#!/usr/bin/env bash
# Taps keys on an Android phone's on-screen keyboard, through the real keyboard app, for testing
# the PWA's input on a real device (docs/android-device-testing.md).
#
#   android-tap.sh <keymap> <key>...
#
# <keymap> has one key per line: a name, then the x and y of its centre in screen pixels
# (`adb exec-out screencap -p` shows them); `#` starts a comment. The positions depend on the
# phone and on the keyboard app, so each keyboard gets its own file. Example:
#
#   a 72 1298
#   space 378 1460
#   enter 666 1460
#
# ADB names the adb binary (default: adb). TAP_DELAY is the pause after each tap (default 0.6 s);
# a keyboard that is still busy with the last tap may drop the next one.
# Before each tap it checks that Chrome is in front, so a tap does not land in another app. This
# is best effort: a tap already sent is not undone, and another Chrome tab or menu still passes.
set -euo pipefail

adb=${ADB:-adb}
delay=${TAP_DELAY:-0.6}
if [ $# -lt 2 ]; then
  echo "usage: $0 <keymap> <key>..." >&2
  exit 2
fi
map=$1
shift

declare -A pos
# The last line may lack its newline: read then fails but has set the fields.
while read -r name x y _ || [ -n "${name:-}" ]; do
  case $name in '' | '#'*) continue ;; esac
  pos[$name]="$x $y"
done <"$map"

for key in "$@"; do
  if [ -z "${pos[$key]:-}" ]; then
    echo "no key '$key' in $map" >&2
    exit 2
  fi
done

for key in "$@"; do
  # Read it whole first: grep -q stops reading early, and pipefail would then fail on dumpsys.
  focus=$("$adb" shell dumpsys window | grep 'mCurrentFocus=' || true)
  if [[ $focus != *ChromeTabbedActivity* ]]; then
    echo "stopped before '$key': Chrome is not in front" >&2
    exit 1
  fi
  # shellcheck disable=SC2086 # "x y" are two arguments
  "$adb" shell input tap ${pos[$key]}
  sleep "$delay"
done
