#!/bin/sh
set -eu
exec sh "$(dirname "$0")/../../e2e/verify.sh" swift "$@"
