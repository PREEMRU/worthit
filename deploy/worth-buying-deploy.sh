#!/usr/bin/env bash
set -euo pipefail
umask 077

repo=https://github.com/PREEMRU/worthit
public_url=${WORTH_BUYING_PUBLIC_URL:-https://happy-lynx-5980.a.tuna.free/}
state=/var/lib/worth-buying-deploy
db=/var/lib/worth-buying/app.sqlite
binary=/usr/local/bin/worth-buying

exec 9>/run/lock/worth-buying-deploy.lock
flock -n 9 || exit 0
install -d -m 0700 "$state"

main_sha() {
    git ls-remote --exit-code "$repo.git" refs/heads/main | cut -f 1
}

sha=$(main_sha)
[[ "$sha" =~ ^[0-9a-f]{40}$ ]]
if [[ -f "$state/installed" && "$(<"$state/installed")" == "$sha" ]]; then
    exit 0
fi
if [[ -f "$state/failed" && "$(<"$state/failed")" == "$sha" ]]; then
    exit 0
fi

case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64) arch=arm64 ;;
    *) echo 'Неподдерживаемая архитектура VM.' >&2; exit 1 ;;
esac
asset=worth-buying-linux-$arch
release=$repo/releases/download/deploy-$sha
work=$(mktemp -d "$state/update.XXXXXX")
trap 'rm -rf -- "$work"; rm -f -- "$binary.new"' EXIT

# Пока GitHub проверяет коммит, релиз ещё не опубликован.
status=$(curl --silent --show-error --location --proto '=https' --proto-redir '=https' \
    --connect-timeout 10 --max-time 120 --output "$work/$asset" --write-out '%{http_code}' "$release/$asset")
case "$status" in
    200) ;;
    404) exit 0 ;;
    *) echo "GitHub вернул HTTP $status для $asset." >&2; exit 1 ;;
esac
curl --silent --show-error --fail --location --proto '=https' --proto-redir '=https' \
    --connect-timeout 10 --max-time 30 --output "$work/SHA256SUMS" "$release/SHA256SUMS"
checksum=$(awk -v asset="$asset" '$2 == asset {print $1}' "$work/SHA256SUMS")
[[ "$checksum" =~ ^[0-9a-f]{64}$ ]]
(cd "$work" && printf '%s  %s\n' "$checksum" "$asset" | sha256sum --check)
[[ "$(main_sha)" == "$sha" ]] || exit 0

# Снимок SQLite можно сделать, пока старый сервис отвечает пользователям.
test -x "$binary"
test -f "$db"
sqlite3 -readonly "$db" '.timeout 5000' ".backup '$work/app.sqlite'"
[[ "$(sqlite3 -readonly "$work/app.sqlite" 'PRAGMA integrity_check;')" == ok ]]
mv -f -- "$work/app.sqlite" "$state/before-update.sqlite"

healthy() {
    local url=$1 status
    status=$(curl --silent --head --connect-timeout 3 --max-time 5 \
        --output /dev/null --write-out '%{http_code}' "$url") || return 1
    [[ "$status" == 200 ]]
}

restart_and_check() {
    systemctl restart worth-buying.service || return 1
    for attempt in {1..10}; do
        if systemctl is-active --quiet worth-buying.service && healthy http://127.0.0.1:8080/; then
            return 0
        fi
        sleep 1
    done
    return 1
}

install -m 0755 "$binary" "$work/previous"
install -m 0755 "$work/$asset" "$binary.new"
mv -f -- "$binary.new" "$binary"
if ! restart_and_check; then
    install -m 0755 "$work/previous" "$binary.new"
    mv -f -- "$binary.new" "$binary"
    printf '%s\n' "$sha" > "$work/failed"
    mv -f -- "$work/failed" "$state/failed"
    if restart_and_check; then
        echo "Релиз $sha не запустился. Восстановлен предыдущий бинарник." >&2
    else
        echo "Релиз $sha и предыдущий бинарник не прошли проверку. Снимок в $state/before-update.sqlite." >&2
    fi
    exit 1
fi

printf '%s\n' "$sha" > "$work/installed"
mv -f -- "$work/installed" "$state/installed"
echo "Установлен $sha."
if ! healthy "$public_url"; then
    echo "Локальный сервис отвечает, публичный адрес $public_url не вернул HTTP 200." >&2
    exit 1
fi
echo "Публичный адрес $public_url отвечает HTTP 200."
