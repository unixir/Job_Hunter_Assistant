#!/usr/bin/env bash
# Build for the phone and install over USB (adb, rooted). Safe to re-run: never overwrites the phone's
# resume.json, config.json or .env. Run M30-Server/deploy/deploy.sh first if m30-start changed.
set -euo pipefail
export MSYS_NO_PATHCONV=1
[ -d "/c/Program Files/Go/bin" ] && PATH="$PATH:/c/Program Files/Go/bin"
cd "$(dirname "$0")"
OUT=$(mktemp -d); win() { cygpath -m "$1" 2>/dev/null || echo "$1"; }
go vet ./... && go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$(win "$OUT")/jobhunter" .
adb push "$(win "$OUT/jobhunter")" /data/local/tmp/jobhunter
adb push "$(win config.example.json)" /data/local/tmp/jh-config.json
adb push "$(win env.example)" /data/local/tmp/jh-env
adb push "$(win data/resume.json)" /data/local/tmp/jh-resume.json
adb shell 'su -c "
  D=/data/srv/jobhunter; B=/data/debian/usr/local/bin
  mkdir -p \$D /data/srv/m30/users/unixir/drive/Jobs
  pkill -x jobhunter; sleep 2
  cp /data/local/tmp/jobhunter \$B/jobhunter && chmod 755 \$B/jobhunter
  [ -f \$D/resume.json ] || cp /data/local/tmp/jh-resume.json \$D/resume.json
  [ -f \$D/config.json ] || cp /data/local/tmp/jh-config.json \$D/config.json
  [ -f \$D/.env ] || cp /data/local/tmp/jh-env \$D/.env
  chmod 600 \$D/.env \$D/resume.json; chmod 644 \$D/config.json
  rm /data/local/tmp/jobhunter /data/local/tmp/jh-config.json /data/local/tmp/jh-env /data/local/tmp/jh-resume.json"'
rm -rf "$OUT"
echo "Installed. The phone's supervisor (m30-start) starts it within 30 s."
echo "Next: put CLAUDE_CODE_OAUTH_TOKEN (and MAIL_*) in /data/srv/jobhunter/.env on the phone."
