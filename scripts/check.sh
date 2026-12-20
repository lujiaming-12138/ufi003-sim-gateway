#!/bin/sh
# Run from any directory. All hardware and push delivery tests use fixtures.
set -eu
cd "$(dirname "$0")/.."
for script in scripts/*.sh deploy/install.sh device/files/ufi-line-check device/files/ufi-sim-ready device/pcm/*-voice; do
    sh -n "$script"
done
python3 -B -m unittest discover -s tests
python3 -B device/test-line.py
cd notify
go mod verify
go test -mod=readonly -count=1 ./...
go vet ./...
