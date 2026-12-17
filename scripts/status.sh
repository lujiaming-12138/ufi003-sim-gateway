#!/bin/sh
# Run on the node in its host network namespace. No calls, SMS, writes or login.
set -u
export LC_ALL=C
for tool in ip awk mmcli qmicli timeout systemctl nft; do
 command -v "$tool" >/dev/null 2>&1 || { echo "missing: $tool";exit 2; }
done
date -u '+%FT%TZ'
for family in -4 -6; do
 ip -o "$family" route show default | awk -v family="$family" '
 {for(i=1;i<NF;i++) if($i=="dev"){n++;print family, "default device",$(i+1)}}
 END{if(!n)print family, "no default route"}'
done
awk '/^[[:space:]]*(wwan|rmnet)[^:]*:/{n++;rx+=$2;tx+=$10}
 END{printf "cellular interfaces=%d rx_bytes=%.0f tx_bytes=%.0f\n",n,rx,tx}' /proc/net/dev
for unit in ModemManager nassimhub-agent ufi-oci ufi-data-block; do
 printf '%s ' "$unit"; systemctl is-active "$unit" 2>/dev/null || :
done
found=no
for rp in /sys/class/remoteproc/remoteproc*; do
 [ -r "$rp/name" ] || continue
 [ "$(cat "$rp/name")" = 4080000.remoteproc ] || continue
 printf 'modem processor %s ' "${rp##*/}"
 cat "$rp/state" || echo unknown
 found=yes
done
[ "$found" = yes ] || echo "modem processor unavailable"
timeout 7 mmcli -m any -K 2>/dev/null | awk '$1=="modem.generic.state" || $1=="modem.3gpp.registration-state" || $1=="modem.3gpp.network-rejection-error" || $1=="modem.generic.signal-quality.recent"{print $1,$3}'
q(){
 timeout 7 qmicli -p -d /dev/wwan0qmi0 "$1" 2>/dev/null || echo 'unavailable'
}
q --wds-get-autoconnect-settings | awk '/Status:|unavailable/{print "auto-connect",$0}'
q --wds-get-packet-service-status | awk '/Connection status:|unavailable/{print "data",$0}'
q --imsa-get-ims-registration-status | awk '/Status:|unavailable/{print "IMS",$0}'
q --imsa-get-ims-services-status | awk '/SMS service/{kind="SMS"}/Voice service/{kind="voice"}/Status:/ && kind!=""{print kind,$0;kind=""}/^unavailable$/{print "IMS services unavailable"}'
q --nas-get-system-info | awk '/LTE service:/{lte=1;next} /service:/{lte=0} lte && /Status:|Cell access:/ {print "LTE",$0} /^unavailable$/{print "LTE unavailable"}'
q --nas-get-rf-band-info | awk '/Active Band Class:/{print;exit}'
q --nas-get-signal-info | awk '/RSRQ:|RSRP:|SNR:|unavailable/{print}'
if nft list table inet ufi_no_mobile_data >/dev/null 2>&1;then echo 'mobile data firewall table present';else echo 'mobile data firewall table not detected';fi
