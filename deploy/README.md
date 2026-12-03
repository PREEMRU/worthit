# Развёртывание пилота

Одна Linux-VM запускает бинарник через systemd. Go слушает только `127.0.0.1:8080`. Caddy принимает запросы на публичном имени и обслуживает HTTPS. База хранится в `/var/lib/worth-buying/app.sqlite`; systemd создаёт каталог для сервиса, и данные сохраняются после остановки и перезапуска.

## Собрать и передать файлы

На машине с исходниками проверьте архитектуру VM через `uname -m`. Для `x86_64` подходит `GOARCH=amd64`, для `aarch64` — `GOARCH=arm64`.

```sh
go test ./...
release_dir=$(mktemp -d)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -o "$release_dir/worth-buying" ./cmd/web
ssh user@vm-host 'mkdir -p ~/worth-buying-release'
scp "$release_dir/worth-buying" deploy/worth-buying.service deploy/Caddyfile user@vm-host:worth-buying-release/
```

## Запустить Go на VM

```sh
cd ~/worth-buying-release
sudo install -m 0755 worth-buying /usr/local/bin/worth-buying.new
sudo mv -T /usr/local/bin/worth-buying.new /usr/local/bin/worth-buying
sudo install -m 0644 worth-buying.service /etc/systemd/system/
sudo systemd-analyze verify /etc/systemd/system/worth-buying.service
sudo systemctl daemon-reload
sudo systemctl enable --now worth-buying
curl -fsSI http://127.0.0.1:8080/
```

При обновлении с миграцией сначала снимите копию базы, затем замените бинарник и выполните `sudo systemctl restart worth-buying`. Логи доступны через `sudo journalctl -u worth-buying -n 50 --no-pager`.

## Подключить HTTPS

Установите Caddy с сервисом systemd. Направьте DNS-запись `worthit.ru` на публичный IP, через который VM принимает запросы. Для прямого доступа TCP-порты 80 и 443 должны вести на Caddy. Добавьте блок из `deploy/Caddyfile` в действующий `/etc/caddy/Caddyfile`, сохранив конфигурацию других сайтов.

```sh
sudo caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
sudo systemctl enable --now caddy
sudo systemctl reload caddy
curl -fsSI https://worthit.ru/
```

`COOKIE_SECURE=true` в unit-файле включает атрибут `Secure`, потому что Go получает HTTP от Caddy, а браузер работает по HTTPS.

### Доступ через туннель

Если прямые входящие подключения к домашней VM недоступны, внешний туннель может принять HTTPS на публичном имени. На VM его агент передаёт HTTP на `127.0.0.1:8081`, Caddy передаёт запрос Go-приложению на `127.0.0.1:8080`. У приложения должен оставаться `COOKIE_SECURE=true`.

Скопируйте `deploy/Caddyfile.tunnel` на VM и установите его в каталог конфигурации:

```sh
sudo install -m 0644 "$HOME/Caddyfile.tunnel" /etc/caddy/worth-buying-tunnel.caddy
```

Добавьте в `/etc/caddy/Caddyfile` отдельную строку:

```caddyfile
import /etc/caddy/worth-buying-tunnel.caddy
```

```sh
sudo caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile &&
sudo systemctl enable --now caddy &&
sudo systemctl reload caddy &&
curl -fsSI http://127.0.0.1:8081/
```

Для [Cloudflare Tunnel](https://developers.cloudflare.com/tunnel/get-started/) добавьте свой домен в аккаунт Cloudflare, создайте туннель, установите агент по инструкции в панели и задайте публичному имени сервис `http://127.0.0.1:8081`. При переносе сервера сохраните тот же публичный адрес и перенесите снимок SQLite. До приглашения покупателей проверьте сайт по HTTPS из сети, которой они пользуются.

## Проверить Caddy на локальной VM без домена

Скопируйте `deploy/Caddyfile.local` в домашний каталог на VM. При уже работающем Go-сервисе запустите отдельный экземпляр Caddy от своего пользователя:

```sh
XDG_DATA_HOME="$HOME/.local/share/worth-buying-test" \
  caddy run --config "$HOME/Caddyfile.local" --adapter caddyfile
```

В другом терминале VM проверьте HTTPS с локальным корневым сертификатом:

```sh
curl -fsSI --cacert "$HOME/.local/share/worth-buying-test/caddy/pki/authorities/local/root.crt" \
  https://127.0.0.1:8443/
```

Ожидаемый результат — `200`. Этот экземпляр слушает только loopback и не меняет системное хранилище сертификатов. Остановите его через `Ctrl+C` после проверки.

## Проверить резервную копию

На VM с установленным `sqlite3` сделайте снимок в отдельный закрытый каталог.

```sh
backup_dir=$(sudo mktemp -d /var/tmp/worth-buying-backup.XXXXXX)
sudo sqlite3 -readonly /var/lib/worth-buying/app.sqlite \
  '.timeout 5000' ".backup '$backup_dir/app.sqlite'"
sudo sqlite3 -readonly "$backup_dir/app.sqlite" 'PRAGMA integrity_check;'
```

Ожидаемый результат — `ok`. Для проверки восстановления перенесите снимок в отдельное окружение, запустите приложение с `DB_PATH`, указывающим на копию, и откройте контрольную подборку с её исходной cookie. Запуск приложения на копии должен происходить в окружении, где свободен порт 8080. По плану нужно хранить семь ежедневных копий вне VM.

## Проверить перед приглашением

- На телефоне сохраните бюджет, два предложения и доплату. Убедитесь, что после закрытия браузера и перезапуска сервиса в том же профиле открывается та же подборка. Другой профиль должен получить пустую подборку.
- Выполните проверку резервной копии и восстановления.
- Через два дня откройте сайт с телефона в том же профиле и проверьте доступ к сохранённой подборке.
