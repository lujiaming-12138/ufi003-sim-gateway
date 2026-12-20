#!/bin/sh
# Install files only. Never take credentials on the command line or enable units automatically.
set -eu
cd "$(dirname "$0")"
test "$(id -u)" = 0 || { echo "Run with sudo" >&2; exit 1; }
test -x ../notify/ufi-notify || { echo "Build notify/ufi-notify first" >&2; exit 1; }
install -d -m700 /etc/ufi-notify
if [ ! -e /etc/ufi-notify/config.json ]; then
    install -m600 config.example.json /etc/ufi-notify/config.json
fi
install -m755 ../notify/ufi-notify /usr/local/bin/ufi-notify.new
mv -f /usr/local/bin/ufi-notify.new /usr/local/bin/ufi-notify
install -m644 ufi-notify@.service ufi-notify-health.service /etc/systemd/system/
systemctl daemon-reload
echo "Files installed. Configure credentials and start only the required services."
