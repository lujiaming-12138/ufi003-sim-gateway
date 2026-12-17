#!/bin/sh
# Read-only snapshot. Run on the node with or without root.
set -eu
export LC_ALL=C
df -Pk / /var/lib/nassimhub
awk '/^(MemTotal|MemAvailable|SwapFree):/{print}' /proc/meminfo
journalctl --disk-usage 2>/dev/null || :
for u in nassimhub-ims-status nassimhub-radio-status nassimhub-sim-number; do
 printf '%s\n' "$u"
 systemctl show -p ActiveState -p TimersMonotonic "$u.timer" || :
done
sample() {
 awk '/^cpu /{print $2+$3+$4+$5+$6+$7+$8+$9,$5,$6;exit}' /proc/stat
}
set -- $(sample)
sleep 10
sample | awk -v t="$1" -v idle="$2" -v io="$3" '
 $1>t {printf "10s CPU busy %.1f%%, IO wait %.1f%%\n", 100*(1-($2-idle+$3-io)/($1-t)),100*($3-io)/($1-t)}'
