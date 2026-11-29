#!/usr/bin/env bash
# Diff the v5 engine and v6 on every recorded fixture. Exit 0 when every
# pair matches or is a recorded delta that the Go test accepts; 1 otherwise.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
( cd v6 && go build -o /tmp/xstate6-verify ./cmd/xstate6-verify )
same=0 differ=0 cannot=0
for machine in xstate/testdata/v6/*.machine.json; do
  name=$(basename "$machine" .machine.json)
  set +e
  output=$(/tmp/xstate6-verify -machine "$machine" -events "xstate/testdata/v6/$name.events.json" 2>&1)
  code=$?
  set -e
  case $code in
    0) same=$((same+1)) ;;
    2) differ=$((differ+1)) ;;
    3) cannot=$((cannot+1)) ;;
    *) echo "$name: error $code"; echo "$output"; exit 1 ;;
  esac
done
echo "fixtures: $same identical, $differ differ, $cannot not loadable by v5"
echo "run: go test ./v6 -run 'TestDifferentialVerify|TestOracleTraces'"
