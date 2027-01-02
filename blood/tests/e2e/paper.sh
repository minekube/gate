#!/bin/bash
# paper.sh VERSION PORT MODE : two Paper servers on PORT+1 and PORT+2, set up for MODE forwarding, in ../paper/$PAPER_RUN
W=$(cd "$(dirname "$0")/.." && pwd); v=$1; p=$2; mode=$3
case $v in 1.8*|1.12*|1.16*) j=8;; 1.18*|1.19*|1.20.[0-4]) j=17;; 1.2*) j=21;; *) j=25;; esac
for i in 1 2; do
  d=$W/paper/${PAPER_RUN:-run}/$v-$mode-$i; mkdir -p $d/config $d/plugins; cd $d
  cat > server.properties <<P
server-ip=127.0.0.1
server-port=$((p+i))
online-mode=false
level-type=$([ $j = 8 ] && echo FLAT || echo 'minecraft\:flat')
level-seed=1
view-distance=4
simulation-distance=4
spawn-protection=0
spawn-monsters=false
allow-nether=false
enforce-secure-profile=false
motd=srv$i
sync-chunk-writes=false
white-list=false
enforce-whitelist=false
P
  printf '%s\n' "$PAPER_EXTRA" >> server.properties
  if [ $mode = legacy ]; then echo 'settings: {bungeecord: true, allow-end: false}' > spigot.yml; printf 'proxies: {bungee-cord: {online-mode: false}}\n' > config/paper-global.yml
  else
    echo 'settings: {bungeecord: false}' > spigot.yml
    printf 'proxies: {velocity: {enabled: true, online-mode: false, secret: s3cret}}\n' > config/paper-global.yml
    printf 'settings: {velocity-support: {enabled: true, online-mode: false, secret: s3cret}}\n' > paper.yml
  fi
  echo 'settings: {allow-end: false}' > bukkit.yml
  # -DPaper.IgnoreJavaVersion for old ones; the EULA flag is Paper's own switch for test runs.
  $W/paper/jre/$j/bin/java -Xmx900M -XX:+UseSerialGC -Dcom.mojang.eula.agree=true -DPaper.IgnoreJavaVersion=true -Dpaper.disablePluginRemapping=true -DbundlerRepoDir=$W/paper/lib/$v -jar $W/paper/jars/$v.jar nogui < <(tail -f /dev/null) > console.log 2>&1 &
  [ $i = 1 ] && until grep -q 'Done (' console.log; do sleep 0.3; kill -0 $! 2>/dev/null || { tail -15 console.log; exit 1; }; done
done
wait
