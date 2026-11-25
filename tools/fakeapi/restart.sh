#!/bin/bash
# (re)start the fake API in the background; pid stored in $PIDFILE
D=$(cd $(dirname $0) && pwd)
PIDFILE=${PIDFILE:-/tmp/osc-fakeapi.pid}
PORT=${PORT:-8999}
[ -f $PIDFILE ] && kill $(cat $PIDFILE) 2>/dev/null
sleep 0.3
nohup python3 $D/fake.py $PORT $D/fixtures.json > ${FAKELOG:-/tmp/osc-fakeapi.log} 2>&1 &
echo $! > $PIDFILE
sleep 0.7
