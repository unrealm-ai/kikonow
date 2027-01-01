#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

# Command Line Tools may place TestingMacros outside SwiftPM's default plug-in search path.
if [ "$(uname -s)" = Darwin ]; then
    plugins="$(xcode-select -p)/usr/lib/swift/host/plugins/testing"
    if [ -d "$plugins" ]; then
        exec swift test -Xswiftc -plugin-path -Xswiftc "$plugins" "$@"
    fi
fi
exec swift test "$@"
