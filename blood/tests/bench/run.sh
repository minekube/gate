#!/bin/bash
# run.sh NAME=BINARY... : the same load for each proxy, one after the other. A name that starts with
# "go" is the original Gate. Build the load generator first: go build -o bench .
# PROXY_CPUS and LOAD_CPUS are taskset lists.
cd "$(dirname "$0")" || exit 1; P=${PORT:-26000}
D=$(mktemp -d); trap 'rm -rf "$D"' EXIT
cat > "$D/config.yml" <<Y
config:
  bind: 127.0.0.1:$P
  onlineMode: false
  servers: {a: 127.0.0.1:$((P+1))}
  try: [a]
  forwarding: {mode: none}
  quota: {connections: {enabled: false}, logins: {enabled: false}}
Y
ulimit -n 65536 2>/dev/null
for x in "$@"; do
  name=${x%%=*}; bin=${x#*=}
  case $name in go*) args="-c $D/config.yml";; *) args=$D/config.yml;; esac
  for m in ${MODES:-status login play flood}; do
    n=${PLAYERS:-500}; [ "$m" = flood ] && n=${FLOODERS:-8}
    taskset -c "${PROXY_CPUS:-0-3}" "$bin" $args > "$D/log" 2>&1 & pid=$!
    for _ in $(seq 50); do (exec 3<>/dev/tcp/127.0.0.1/$P) 2>/dev/null && break; sleep .1; done
    echo "$name $m"
    taskset -c "${LOAD_CPUS:-4-15}" ./bench -proxy 127.0.0.1:$P -listen 127.0.0.1:$((P+1)) -pid $pid -mode $m -players $n -secs ${SECS:-5} || tail -3 "$D/log"
    kill -9 $pid; wait $pid 2>/dev/null
  done
done
