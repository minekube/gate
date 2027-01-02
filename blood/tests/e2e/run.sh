#!/bin/bash
# run.sh GATE LOBBY [SUITE...] : end-to-end tests with scripted servers and bots, all at once.
# GATE and LOBBY are built from gate.main and lobby.main. The suites ext and limbo build their own programs with `blood`. Needs `npm ci` here once.
#
# The suites paper, paper-player, paper-commands, via and bedrock use real Paper servers and run only when named.
# Before that, put the servers into ../paper/jars/VERSION.jar and Java 8, 17, 21 and 25 into
# ../paper/jre/. These suites share folders, so run them in one call. via also
# downloads Vivianite and vialite into ../paper/cache. bedrock needs Linux, JDK 25 and the programs named in
# bedrock.js. They start Paper with the flag that accepts Minecraft's EULA.
G=$(realpath "$1"); L=$(realpath "$2"); shift 2
cd "$(dirname "$0")" || exit 1
VERSIONS="1.7 1.8.8 1.9.4 1.12.2 1.13.2 1.16.5 1.17.1 1.18.2 1.19 1.19.2 1.19.3 1.19.4 1.20.1 1.20.2 1.20.4 1.20.6 1.21.1 1.21.3 1.21.4 1.21.5 1.21.8 1.21.11 26.1"
[ $# = 0 ] && set -- versions online lite commands forge bungee api player ext stock stop cli patience telemetry connect download floodgate abuse limbo
out=$(mktemp -d); trap 'rm -rf "$out"' EXIT
go() { timeout ${LIMIT:-170} "$@" >> "$out/$s" 2>&1 || echo "FAIL $s: $*" >> "$out/failed"; }
rm -rf ../paper/run
for s in "$@"; do
  case $s in
    versions) p=20000; for v in $VERSIONS; do go node one.js $v $p "$G" legacy & p=$((p+10)); done;;
    online) p=20600; for v in 1.7 1.8.8 1.12.2 1.16.5 1.18.2 1.19 1.19.2 1.19.4 1.20.4 1.21.1 1.21.11 26.1; do go node online.js $v $p "$G" & p=$((p+10)); done;;
    lite) go node lite.js "$G" 21000 &;;
    commands) go node commands.js "$G" 22000 &;;
    forge) go node forge.js "$G" 23000 &;;
    bungee) go node bungee.js "$G" 23200 &;;
    api) for v in 1.8.8 1.21.4; do go node api.js "$G" $([ $v = 1.8.8 ] && echo 24000 || echo 24200) $v & done;;
    player) go node player.js "$L" 25000 &;;
    ext) { (cd ../.. && blood build ext.main -o "$out/ext.bin") >> "$out/ext" 2>&1; go node ext.js "$out/ext.bin" 32000; } &;;
    limbo) { (cd ../.. && blood build limbo.main -o "$out/limbo.bin") >> "$out/limbo" 2>&1; go node limbo.js "$out/limbo.bin" 25780; } &;;
    stock) go node player_gate.js "$G" 25500 &;;
    stop) go node stop.js "$G" 25600 &;;
    cli) go node cli.js "$G" 31000 &;;
    patience) go node patience.js "$G" 25700 &;;
    abuse) go node abuse.js "$G" 25750 &;;
    telemetry) go node telemetry.js "$G" 24400 &;;
    connect) go node connect.js "$G" 27000 &;;
    paper)
      p=20400
      for x in 1.8.8:legacy 1.12.2:legacy 1.16.5:velocity 1.20.4:velocity 1.21.4:legacy 26.1.2:velocity; do go node real.js ${x%:*} $p "$G" ${x#*:} & p=$((p+10)); done; wait;;
    paper-player) go node player_real.js "$L" 25800;;
    paper-commands) go node commands.js "$G" 22400 real 1.12.2 1.21.4 26.1.2;;
    download) go node download.js "$G" 26000 &;;
    floodgate) go node floodgate.js "$G" 28000 &;;
    bedrock) for e in geyserite geyserlite java; do go node bedrock.js "$G" 28200 $e & done; wait;;
    via) p=26100; for x in "1.21.4 legacy vivianite" "26.2 velocity vivianite" "26.4.1 velocity vivianite" "1.21.4 legacy vialite" "26.4.1 velocity vialite"; do go node via.js "$G" $p $x & p=$((p+100)); done; wait;;
    *) echo "no suite $s"; exit 2;;
  esac
  [ "$(nproc)" -ge 12 ] || wait # Small machines take one suite after the other.
done
wait
rm -rf ../paper/run
for s in "$@"; do echo "== $s"; cat "$out/$s"; done
[ -e "$out/failed" ] && { echo; cat "$out/failed"; exit 1; }
echo; echo "all passed"
