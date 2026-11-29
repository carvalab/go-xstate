#!/usr/bin/env bash
# Move the XState v6 pin, or report what a move would take.
#
#   scripts/v6-pin.sh xstate@6.0.0-beta.7           # report only
#   scripts/v6-pin.sh xstate@6.0.0-beta.7 --record  # also re-record traces and the ledger
#
# The port is pinned to one upstream tag: v6/version.go holds the version and
# the commit, the fixtures under xstate/testdata/v6 hold the traces that tag
# produced, and docs/porting/v6/ledger.tsv holds its test counts. This script
# moves all three together, so a new beta costs one command plus the code that
# the reported diff asks for.
#
# Needs: gh, git, node, npm, python3, and a sparse clone at /tmp/xstate-gh
# (git clone --filter=blob:none --sparse https://github.com/statelyai/xstate.git).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tag=${1:?usage: scripts/v6-pin.sh xstate@6.0.0-beta.N [--record]}
record=${2:-}
version=${tag#xstate@}
clone=${XSTATE_CLONE:-/tmp/xstate-gh}
store=${XSTATE_STORE:-/tmp/xstate-v6}

case "$tag" in
  xstate@*) ;;
  *) echo "error: tag must look like xstate@6.0.0-beta.N, got '$tag'" >&2; exit 1 ;;
esac

read -r old_version old_commit < <(python3 - "$root/v6/version.go" <<'PY'
import re, sys
src = open(sys.argv[1]).read()
print(re.search(r'XStateVersion = "([^"]+)"', src).group(1),
      re.search(r'UpstreamCommit = "([^"]+)"', src).group(1))
PY
)

new_commit=$(gh api "repos/statelyai/xstate/commits/$tag" --jq .sha)
echo "pin:      $old_version ($old_commit)"
echo "candidate: $version ($new_commit)"
if [ "$new_commit" = "$old_commit" ]; then
  echo "already at this commit; nothing to do"
  exit 0
fi

# 1. the tarball and its docs
mkdir -p "$store"
pkg_dir="$store/pin-$version"
if [ ! -d "$pkg_dir" ]; then
  ( cd "$store" && npm pack "xstate@$version" >/dev/null && tar xzf "xstate-$version.tgz" && mv package "pin-$version" )
fi
echo "docs:     $pkg_dir/docs ($(ls "$pkg_dir/docs" | wc -l) files)"

# 2. what changed in the engine and its tests, and in the migration guide
if [ -d "$clone" ]; then
  git -C "$clone" fetch --quiet --filter=blob:none origin \
    "refs/tags/$tag:refs/tags/$(echo "$tag" | tr '@.' '__')" 2>/dev/null || true
  if git -C "$clone" cat-file -e "$new_commit^{commit}" 2>/dev/null; then
    echo
    echo "engine diff $old_commit..$new_commit"
    git -C "$clone" diff --numstat "$old_commit" "$new_commit" -- packages/core/src |
      awk -F'\t' '{a+=$1; r+=$2; n++} END {printf "  packages/core/src   %d files, +%d/-%d\n", n, a, r}'
    git -C "$clone" diff --numstat "$old_commit" "$new_commit" -- packages/core/test |
      awk -F'\t' '{a+=$1; r+=$2; n++} END {printf "  packages/core/test  %d files, +%d/-%d\n", n, a, r}'
    echo "  changed sources:"
    git -C "$clone" diff --numstat "$old_commit" "$new_commit" -- packages/core/src |
      sort -k1 -rn | head -8 | awk -F'\t' '{printf "    %-38s +%s/-%s\n", $3, $1, $2}
    # A trace can never cover a start or stop effect: the CLI calls
    # machineFromJSON(definition) with no sources, so an invoke is refused. The
    # descriptor vocabulary is therefore checked here, at every pin move.
    echo
    echo "effect descriptor vocabulary (effectDescriptor.ts):"
    vocabulary() {
      git -C "$clone" show "$1:packages/core/src/effectDescriptor.ts" |
        grep -oE "'@xstate\.[a-zA-Z]+'|kind: '[a-z]+'" | sort -u
    }
    if diff <(vocabulary "$old_commit") <(vocabulary "$new_commit") >/tmp/v6-vocab.diff; then
      echo "  unchanged"
    else
      sed 's/^/  /' /tmp/v6-vocab.diff
      echo "  ^ copy any renamed or new descriptor field by field into v6/effect.go"
    fi'
  else
    echo "warning: $new_commit is not in $clone; fetch the tag first" >&2
  fi
else
  echo "warning: no clone at $clone; skipping the source diff" >&2
fi

echo
old_guide=$(dirname "$pkg_dir")/pin-$old_version/docs/xstate-v5-to-v6.md
if [ -f "$old_guide" ]; then
  echo "migration guide sections:"
  if diff <(grep '^## ' "$old_guide") <(grep '^## ' "$pkg_dir/docs/xstate-v5-to-v6.md") >/dev/null; then
    echo "  identical; the 30-section classification in plan.md still holds"
  else
    diff <(grep '^## ' "$old_guide") <(grep '^## ' "$pkg_dir/docs/xstate-v5-to-v6.md") || true
  fi
fi

if [ "$record" != "--record" ]; then
  echo
  echo "dry run. Re-run with --record to rewrite the fixtures and the ledger, then:"
  echo "  1. set XStateVersion = \"$version\" and UpstreamCommit = \"$new_commit\" in v6/version.go"
  echo "  2. go test ./v6        # TestFixtureVersion and TestOracleTraces must pass"
  echo "  3. read the new docs/*.md sections the diff above names, and add the missing ones to plan.md"
  exit 0
fi

# 3. re-record every trace with the new CLI
echo
echo "re-recording fixtures with $pkg_dir/bin/xstate.js"
for machine in "$root"/xstate/testdata/v6/*.machine.json; do
  name=$(basename "$machine" .machine.json)
  node "$pkg_dir/bin/xstate.js" simulate "$machine" "$root/xstate/testdata/v6/$name.events.json" \
    > "$root/xstate/testdata/v6/$name.trace.json"
  node "$pkg_dir/bin/xstate.js" inspect "$machine" \
    > "$root/xstate/testdata/v6/$name.inspect.json"
  echo "  $name (trace + graph)"
done

# 4. rewrite the ledger from the pinned test counts
if [ -d "$clone" ] && git -C "$clone" cat-file -e "$new_commit^{commit}" 2>/dev/null; then
  python3 - "$root" "$clone" "$new_commit" <<'PY'
import os, subprocess, sys
root, clone, commit = sys.argv[1], sys.argv[2], sys.argv[3]
out = subprocess.run(
    ["git", "-C", clone, "grep", "-c", "-E", r"^\s*(it|test)(\.[a-z]+)?\(", commit, "--", "packages/core/test"],
    capture_output=True, text=True, check=True).stdout
counts = {}
for line in out.splitlines():
    path, count = line.rsplit(":", 1)
    counts[os.path.basename(path.split("/", 1)[1])] = int(count)
ledger = os.path.join(root, "docs/porting/v6/ledger.tsv")
old, keep = {}, {}
if os.path.exists(ledger):
    with open(ledger) as fh:
        for line in fh.read().splitlines()[1:]:
            cols = line.split("\t")
            if len(cols) >= 6:
                name = os.path.basename(cols[0])
                old[name] = cols[1]
                # A move must not lose the manual progress columns.
                keep[name] = (cols[3], cols[4], cols[5])
rows = []
for name in sorted(counts):
    status = "not-portable (type-level)" if ("types" in name or "typestates" in name) else ""
    go_file, status, reason = keep.get(name, ("", status, ""))
    rows.append((f"packages/core/test/{name}", old.get(name, "-"), counts[name], go_file, status, reason))
with open(ledger, "w") as fh:
    fh.write("upstream_test_file\tv5_tests\tv6_tests\tgo_test_file\tstatus\treason\n")
    for r in rows:
        fh.write("\t".join(map(str, r)) + "\n")
print(f"ledger: {len(rows)} files, {sum(counts.values())} tests at {commit[:8]}")
PY
fi

echo
echo "re-recording the conformance corpus"
XSTATE_CLI="$pkg_dir/bin/xstate.js" "$root/scripts/v6-corpus-record.sh"

echo
echo "recorded. Next:"
echo "  1. set XStateVersion = \"$version\" and UpstreamCommit = \"$new_commit\" in v6/version.go"
echo "  2. go test ./v6"
echo "  3. scripts/v6-verify-all.sh   # diff both engines on every fixture"
