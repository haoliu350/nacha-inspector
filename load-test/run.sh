#!/bin/sh
set -eu
cd "$(dirname "$0")"
profile=$(mktemp -d "${TMPDIR:-/tmp}/nacha-vscode.XXXXXX")
exec "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code" --new-window --user-data-dir "$profile" --skip-welcome --skip-release-notes --extensionDevelopmentPath="$PWD/benchmark" --extensionDevelopmentPath="$PWD/../nacha-extension"
