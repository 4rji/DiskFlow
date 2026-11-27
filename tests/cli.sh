#!/bin/sh
set -eu
cli=${1:-./bin/diskflow}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export DISKFLOW_HOME="$tmp/state"
mkdir "$tmp/storage"
echo sentinel > "$tmp/storage/keep"
"$cli" devices list --json > "$tmp/devices.json"
"$cli" connections add --name local --target "$tmp/storage"
"$cli" bench --target @local --mode mixed --size 1MB --block-size 4KB --threads 2 --sync --verify --json > "$tmp/first.json"
"$cli" bench --target @local --mode small-files --size 1MB --block-size 16KB --direction read --verify --json > "$tmp/second.json"
"$cli" compare --sessions 1,2 --json > "$tmp/compare.json"
"$cli" report --session 1 --format html > "$tmp/report.html"
"$cli" report --session 1 --format csv > "$tmp/report.csv"
"$cli" connections remove local
python3 - "$tmp" <<'PY'
from pathlib import Path
import csv,json,sys
p=Path(sys.argv[1]); runs=json.loads((p/'compare.json').read_text())
assert [r['ID'] for r in runs]==[1,2]
assert all(r['Verified'] and r['Status']=='completed' for r in runs)
assert runs[0]['Summary']['Ops']==256 and runs[1]['Summary']['ReadBytes']==1048576
assert set(x.name for x in (p/'storage').iterdir())=={'keep'}
assert (p/'storage'/'keep').read_text()=='sentinel\n'
assert list(csv.DictReader((p/'report.csv').open())) and '<table>' in (p/'report.html').read_text()
PY
