#!/usr/bin/env bash
set -euo pipefail
umask 077

repo=https://github.com/PREEMRU/worthit
public_url=${WORTH_BUYING_PUBLIC_URL:-https://happy-lynx-5980.a.tuna.free/}
proxy_url=${WORTH_BUYING_PROXY_URL:-http://127.0.0.1:8081/}
state=/var/lib/worth-buying-deploy
db=/var/lib/worth-buying/app.sqlite
binary=/usr/local/bin/worth-buying
gate=/var/lib/worth-buying-maintenance/active
probe_header=/etc/worth-buying-deploy/probe.header
pending=$state/pending

exec 9>/run/lock/worth-buying-deploy.lock
flock -n 9 || exit 0
install -d -m 0700 "$state"

work=$(mktemp -d "$state/update.XXXXXX")
migration_started=false

mark() {
    printf '%s\n' "$2" > "$work/$1" && mv -f -- "$work/$1" "$state/$1"
}

install_binary() {
    install -m 0755 "$1" "$binary.new" && mv -f -- "$binary.new" "$binary"
}

snapshot() {
    sqlite3 -readonly "$db" '.timeout 5000' ".backup '$1'" &&
        [[ "$(sqlite3 -readonly "$1" 'PRAGMA integrity_check;')" == ok ]]
}

schema_version() {
    sqlite3 -readonly "$db" 'SELECT max(version) FROM schema_migrations;'
}

gate_closed() {
    local status
    status=$(curl --silent --request POST --connect-timeout 3 --max-time 5 \
        --output "$work/proxy-response" --write-out '%{http_code}' "$proxy_url") || return 1
    [[ "$status" == 503 ]] && grep -Fxq 'Технические работы. Попробуйте чуть позже.' "$work/proxy-response"
}

probe_comparison() {
    local path
    for path in / /c/laptop; do
        if curl --silent --fail --connect-timeout 2 --max-time 4 \
            --header "@$probe_header" --output "$work/probe.html" "http://127.0.0.1:8080$path" &&
            grep -Fq '<h3>Контрольная подборка выкладки</h3>' "$work/probe.html"; then
            return 0
        fi
    done
    return 1
}

wait_for_probe() {
    for attempt in {1..10}; do
        if systemctl is-active --quiet worth-buying.service && probe_comparison; then
            return 0
        fi
        sleep 1
    done
    return 1
}

open_traffic() {
    rm -f -- "$gate" && rm -rf -- "$pending"
}

recover_migration() {
    local revision
    revision=$(<"$pending/revision") || return 1
    if [[ -f "$state/installed" && "$(<"$state/installed")" == "$revision" ]]; then
        # Успех записывается до открытия трафика. После этого базу уже нельзя откатывать.
        systemctl start worth-buying.service && wait_for_probe && open_traffic
        return
    fi

    if [[ -f "$pending/app.sqlite" ]]; then
        gate_closed &&
            systemctl stop worth-buying.service &&
            install -m 0600 "$pending/app.sqlite" "$db.restore" &&
            chown --reference="$(dirname "$db")" "$db.restore" &&
            rm -f -- "$db-wal" "$db-shm" "$db-journal" &&
            mv -f -- "$db.restore" "$db" &&
            install_binary "$pending/previous" || return 1
    fi
    systemctl start worth-buying.service && wait_for_probe &&
        mark failed "$revision" && open_traffic || return 1
    echo "Релиз $revision отклонён. Прежняя версия прошла проверку контрольной подборки."
}

cleanup() {
    local result=$?
    if (( result != 0 )) && $migration_started && [[ -d "$pending" ]]; then
        if ! recover_migration; then
            echo "Автовосстановление не завершилось. Состояние выкладки сохранено в $pending." >&2
        fi
    fi
    rm -rf -- "$work"
    rm -f -- "$binary.new"
}
trap cleanup EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

if [[ -d "$pending" ]]; then
    recover_migration
fi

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
verify_asset() {
    local checksum
    checksum=$(awk -v name="$1" '$2 == name {print $1}' "$work/SHA256SUMS")
    [[ "$checksum" =~ ^[0-9a-f]{64}$ ]] &&
        (cd "$work" && printf '%s  %s\n' "$checksum" "$1" | sha256sum --check)
}
verify_asset "$asset"
curl --silent --show-error --fail --location --proto '=https' --proto-redir '=https' \
    --connect-timeout 10 --max-time 30 --output "$work/schema-version" "$release/schema-version"
verify_asset schema-version
[[ "$(main_sha)" == "$sha" ]] || exit 0

test -x "$binary"
test -f "$db"
target_schema=$(<"$work/schema-version")
current_schema=$(schema_version)
[[ "$target_schema" =~ ^[1-9][0-9]{0,2}$ && "$current_schema" =~ ^[1-9][0-9]{0,2}$ ]]
if (( target_schema < current_schema )); then
    echo "Релиз $sha рассчитан на устаревшую схему $target_schema. В базе $current_schema." >&2
    exit 1
fi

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

if (( target_schema > current_schema )); then
    if [[ -e "$gate" || ! -r "$probe_header" ]] || ! probe_comparison; then
        echo 'Перед миграцией проверьте контрольную подборку и состояние Caddy.' >&2
        exit 1
    fi
    mkdir "$work/rollback"
    install -m 0755 "$binary" "$work/rollback/previous"
    printf '%s\n' "$sha" > "$work/rollback/revision"
    migration_started=true
    mv -- "$work/rollback" "$pending"
    install -d -m 0755 "$(dirname "$gate")"
    install -m 0644 /dev/null "$gate"
    if ! gate_closed; then
        echo 'Caddy не подтвердил режим обслуживания. Миграция не началась.' >&2
        exit 1
    fi
    systemctl stop worth-buying.service
    snapshot "$work/app.sqlite"
    mv -- "$work/app.sqlite" "$pending/app.sqlite"
    install_binary "$work/$asset"
    if ! systemctl start worth-buying.service || ! wait_for_probe || [[ "$(schema_version)" != "$target_schema" ]]; then
        echo "Релиз $sha не прошёл проверку после миграции." >&2
        exit 1
    fi
    cp -- "$pending/app.sqlite" "$work/app.sqlite"
    mv -f -- "$work/app.sqlite" "$state/before-update.sqlite"
    mark installed "$sha"
    open_traffic
else
    snapshot "$work/app.sqlite"
    mv -f -- "$work/app.sqlite" "$state/before-update.sqlite"
    install -m 0755 "$binary" "$work/previous"
    install_binary "$work/$asset"
    if ! restart_and_check; then
        install_binary "$work/previous"
        mark failed "$sha"
        if restart_and_check; then
            echo "Релиз $sha не запустился. Восстановлен предыдущий бинарник." >&2
        else
            echo "Релиз $sha и предыдущий бинарник не прошли проверку. Снимок в $state/before-update.sqlite." >&2
        fi
        exit 1
    fi
    mark installed "$sha"
fi

echo "Установлен $sha."
if ! healthy "$public_url"; then
    echo "Локальный сервис отвечает, публичный адрес $public_url не вернул HTTP 200." >&2
    exit 1
fi
echo "Публичный адрес $public_url отвечает HTTP 200."
