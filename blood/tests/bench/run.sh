#!/bin/bash
# run.sh NAME=PROGRAM... : the same load for each proxy, one after the other, one line of JSON each.
# PROGRAM is this proxy, the original Gate or Velocity's .jar, all with their default settings except
# for limits per address. Build the load generator first: go build -o bench .
#   TESTS       "MODE[+online][:PLAYERS] ...", see main.go
#   PROXY_CPUS, LOAD_CPUS   lists for taskset
#   WARM, SECS  seconds of load before and while measuring
#   JAVA, JAVA_FLAGS        for Velocity, by default the flags its documentation recommends
cd "$(dirname "$0")" || exit 1; P=${PORT:-26000}; D=$(mktemp -d); trap 'rm -rf "$D"' EXIT
FLAGS=${JAVA_FLAGS--Xms1G -Xmx1G -XX:+UseG1GC -XX:G1HeapRegionSize=4M -XX:+UnlockExperimentalVMOptions -XX:+ParallelRefProcEnabled -XX:+AlwaysPreTouch -XX:MaxInlineLevel=15}
SESSIONS=http://127.0.0.1:$((P+3))/session/minecraft/hasJoined
ulimit -n 65536
for x in "$@"; do
  name=${x%%=*}; bin=$(realpath "${x#*=}")
  for t in ${TESTS:-status login login+online switch+online:1000 play+online:500 flood+online:8 idle+online:1000}; do
    n=${t#*:}; [ "$n" = "$t" ] && n=1; m=${t%%:*}; on=false; case $m in *+online) on=true; m=${m%+online};; esac
    rm -rf "$D/run"; mkdir "$D/run"
    cat > "$D/run/config.yml" <<Y
config:
  bind: 127.0.0.1:$P
  onlineMode: $on
  servers: {a: 127.0.0.1:$((P+1)), b: 127.0.0.1:$((P+2))}
  try: [a]
  forwarding: {mode: none}
  auth: {sessionServerUrl: '$SESSIONS'}
  quota: {connections: {enabled: false}, logins: {enabled: false}}
Y
    cat > "$D/run/velocity.toml" <<Y
config-version = "2.9"
bind = "127.0.0.1:$P"
online-mode = $on
player-info-forwarding-mode = "none"
[servers]
a = "127.0.0.1:$((P+1))"
b = "127.0.0.1:$((P+2))"
try = ["a"]
[forced-hosts]
[advanced]
login-ratelimit = 0
Y
    mkdir -p "$D/run/plugins/bStats"; echo enabled=false > "$D/run/plugins/bStats/config.txt"
    case $bin in
      *.jar) run=(${JAVA:-java} $FLAGS -Dmojang.sessionserver="$SESSIONS" -jar "$bin");;
      *) run=("$bin" -c config.yml);;
    esac
    (cd "$D/run" && exec taskset -c "${PROXY_CPUS:-0-3}" "${run[@]}" < /dev/null > "$D/log" 2>&1) & pid=$!
    for _ in $(seq 300); do (exec 3<>/dev/tcp/127.0.0.1/$P) 2>/dev/null && break; sleep .1; done; sleep 1
    printf '{"proxy":"%s","result":' "$name"
    taskset -c "${LOAD_CPUS:-4-11}" ./bench -port "$P" -pid $pid -mode "$m" -online=$on -players "$n" -warm "${WARM:-10}" -secs "${SECS:-10}" || { echo null; tail -5 "$D/log" >&2; }
    echo '}'
    kill -9 $pid; wait $pid 2>/dev/null
  done
done | sed ':a;N;$!ba;s/:\n*{/:{/g;s/}\n}/}}/g;s/null\n}/null}/g'
