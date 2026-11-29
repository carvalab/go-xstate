#!/usr/bin/env bash
# Record the conformance corpus: for every machine in xstate/testdata/v6/corpus,
# record the trace the pinned CLI produces for a set of event sequences.
#
#   scripts/v6-corpus-record.sh [corpus-dir]
#
# Each machine becomes <name>.corpus.json holding {"xstateVersion", "machine",
# "sequences": [{"events", "trace"}]}. v6/ TestCorpusConformance replays them and
# compares value, context, status and effects step by step, so the corpus grows by
# machine rather than by hand-written assertion.
#
# Needs the pinned tarball at /tmp/xstate-v6/pin-<version> (scripts/v6-pin.sh
# unpacks it). Re-run this after a pin move.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
corpus=${1:-"$root/xstate/testdata/v6/corpus"}
version=$(grep -o 'XStateVersion = "[^"]*"' "$root/v6/version.go" | sed 's/.*"\(.*\)"/\1/')
cli=${XSTATE_CLI:-"/tmp/xstate-v6/pin-$version/bin/xstate.js"}

if [ ! -f "$cli" ]; then
  echo "error: no CLI at $cli. Run scripts/v6-pin.sh xstate@$version --record first, or set XSTATE_CLI." >&2
  exit 1
fi

python3 - "$corpus" "$cli" "$version" <<'PY'
import json, os, subprocess, sys, tempfile, itertools

corpus, cli, version = sys.argv[1], sys.argv[2], sys.argv[3]

def event_names(node, out):
    """Collect the event names a definition declares anywhere."""
    if isinstance(node, dict):
        for key, value in node.items():
            if key == "on" and isinstance(value, dict):
                for name in value:
                    if not name.startswith("xstate."):
                        out.add(name)
            else:
                event_names(value, out)
    elif isinstance(node, list):
        for item in node:
            event_names(item, out)
    return out

def sequences(events, limit=12):
    """Every single event, then up to `limit` pairs, then one longer walk."""
    events = sorted(events)
    out = [[]] + [[e] for e in events]
    pairs = list(itertools.product(events, repeat=2))[:limit]
    out.extend([list(pair) for pair in pairs])
    if len(events) >= 2:
        out.append([events[0], events[1], events[0], events[-1]])
    return out

def simulate(machine_path, events):
    with tempfile.NamedTemporaryFile("w", suffix=".json", delete=False) as fh:
        json.dump([{"type": e} for e in events], fh)
        events_path = fh.name
    try:
        result = subprocess.run([ "node", cli, "simulate", machine_path, events_path ],
                                capture_output=True, text=True)
        payload = json.loads(result.stdout or "{}")
    finally:
        os.unlink(events_path)
    if not payload.get("ok"):
        return None
    trace = payload["result"]["trace"]
    return [{"event": step["event"],
             "value": step["snapshot"]["value"],
             "context": step["snapshot"]["context"],
             "status": step["snapshot"]["status"],
             "effects": step["effects"]} for step in trace]

machines = sorted(f for f in os.listdir(corpus) if f.endswith(".machine.json"))
if not machines:
    sys.exit(f"error: no *.machine.json in {corpus}")
total = 0
for name in machines:
    path = os.path.join(corpus, name)
    definition = json.load(open(path))
    recordings = []
    for seq in sequences(event_names(definition, set())):
        trace = simulate(path, seq)
        if trace is None:
            continue
        recordings.append({"events": [{"type": e} for e in seq], "trace": trace})
    out = os.path.join(corpus, name.replace(".machine.json", ".corpus.json"))
    json.dump({"xstateVersion": version, "machine": definition, "sequences": recordings},
              open(out, "w"), indent=1)
    open(out, "a").write("\n")
    total += len(recordings)
    print(f"  {name[:-13]}: {len(recordings)} sequences")
print(f"corpus: {len(machines)} machines, {total} sequences at xstate {version}")
PY
