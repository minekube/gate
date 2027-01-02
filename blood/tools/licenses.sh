#!/bin/bash
# licenses.sh : prints the licenses of all that is in the program. Run it after `blood build`, which
# fetches what is linked in: Blood's packages and AWS-LC. Fails rather than leave one out.
set -euo pipefail
cd "$(dirname "$0")/.."
blood=$(blood --version | sed -E 's/^blood ([0-9.]+).*/\1/')
toolchain=$HOME/.blood/toolchains/v$blood
cache=${XDG_CACHE_HOME:-$HOME/.cache}/blood
add() { printf '\n\n================ %s ================\n\n' "$1"; cat "$2"; }
fetched() { local file; file=$(find "$cache" -name "$1" -print -quit); [ -n "$file" ] || { echo "no $1 in $cache" >&2; return 1; }; echo "$file"; }

echo "Gate in Blood contains the works below, each under its own license."
add "Gate" LICENSE
add "Gate, notice" NOTICE
add "Blood $blood" "$toolchain/LICENSE"
add "Blood $blood, third parties" "$toolchain/THIRD-PARTY-NOTICES.md"
add "Unicode" "$toolchain/UNICODE-LICENSE.txt"
for name in LICENSE.aws-lc NOTICE.aws-lc LICENSE.argon2; do
  file=$(fetched "$name")
  add "AWS-LC, $name" "$file"
done
