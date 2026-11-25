#!/bin/bash
# Usage: compare.sh PY_OPENSTACK GO_OPENSTACK CMDFILE
# Each line of CMDFILE is a command line (without "openstack").
# Runs both clients against the fake API and diffs stdout, stderr, rc and
# the HTTP requests sent.
PY=$1; GO=$2; CMDS=$3; PORT=${PORT:-8999}
URL=http://127.0.0.1:$PORT
OUT=${OUT:-/tmp/osc-compare}; mkdir -p $OUT
export OS_AUTH_URL=$URL/identity/v3 OS_USERNAME=admin OS_PASSWORD=secret OS_PROJECT_NAME=admin \
  OS_USER_DOMAIN_ID=default OS_PROJECT_DOMAIN_ID=default OS_IDENTITY_API_VERSION=3 OS_INTERFACE=public \
  OS_REGION_NAME=RegionOne COLUMNS=120
norm_log() {
  python3 -c '
import json,sys,re
log=json.load(sys.stdin)
for e in log:
    if e["method"]=="GET" and re.match(r"^/\w+(/v[\d.]+)?/?$", e["path"]): continue
    if e["method"]=="GET" and re.match(r"^/volume/v3/?$", e["path"]): continue
    h={k.lower():v for k,v in e.get("headers",{}).items() if k.lower()!="content-type"}
    print(e["method"], e["path"], e["query"], json.dumps(e["body"], sort_keys=True) if e["body"] is not None else "", json.dumps(h,sort_keys=True) if h else "")
'
}
pass=0; fail=0
while IFS= read -r line; do
  [[ -z "$line" || "$line" == \#* ]] && continue
  n=$((pass+fail))
  for impl in py go; do
    bin=$PY; [ $impl = go ] && bin=$GO
    curl -s -X POST $URL/__reset >/dev/null
    eval "$bin $line" > $OUT/$n.$impl.out 2> $OUT/$n.$impl.err < /dev/null; echo "rc=$?" >> $OUT/$n.$impl.out
    curl -s $URL/__log | norm_log > $OUT/$n.$impl.log
  done
  if cmp -s $OUT/$n.py.out $OUT/$n.go.out && cmp -s $OUT/$n.py.log $OUT/$n.go.log && cmp -s <(grep -v Warning $OUT/$n.py.err) <(grep -v Warning $OUT/$n.go.err); then
    pass=$((pass+1))
  else
    fail=$((fail+1)); echo "FAIL [$n]: $line"
    if [ -n "$VERBOSE" ]; then
      diff $OUT/$n.py.out $OUT/$n.go.out | head -${VERBOSE}
      diff $OUT/$n.py.log $OUT/$n.go.log | head -${VERBOSE}
      diff $OUT/$n.py.err $OUT/$n.go.err | head -${VERBOSE}
    fi
  fi
done < $CMDS
echo "passed $pass, failed $fail"
