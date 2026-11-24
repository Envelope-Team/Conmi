#!/usr/bin/env bash
# Update the known IHOR installation; fail before changing unrelated services.
set -euo pipefail
cd "$(dirname "$0")"
domain=api.pleta.org
base=/opt/conmi-chat
container=conmi-chat
test "$(id -u)" = 0
test "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/app"}}{{.Source}}{{end}}{{end}}' "$container")" = "$base"
test "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$container")" = conmi-chat-data
test "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$container")" = host
test -s "$base/server.mjs" && test -s "$base/rules.mjs"
test -s server.mjs && test -s rules.mjs
if ! systemctl is-active --quiet firewalld || ! firewall-cmd --get-active-zones | grep -q '^public'; then
  echo 'Unexpected firewall configuration. Check the public interface zone.'; exit 1
fi
if ! docker inspect conmi-edge >/dev/null 2>&1; then
  if ss -H -ltn '( sport = :80 or sport = :443 )' | grep -q .; then
    echo 'An HTTP/HTTPS service is already listening. Add api.pleta.org -> 127.0.0.1:8787 to its configuration.'; exit 1
  fi
  docker pull caddy:2-alpine
elif [ "$(docker inspect -f '{{index .Config.Labels "org.pleta.conmi.edge"}}' conmi-edge)" != v1 ]; then
  echo 'Another container owns the name conmi-edge'; exit 1
fi
docker start "$container" >/dev/null
saved=$(mktemp -d /root/conmi-backup.XXXXXX)
cp -p "$base/server.mjs" "$base/rules.mjs" "$saved/"
snap="/tmp/conmi-backup-$(basename "$saved").sqlite"
docker exec "$container" node --input-type=module -e 'import {DatabaseSync} from "node:sqlite"; const db=new DatabaseSync(process.env.CHAT_DB||"/data/chat.sqlite"); db.prepare("VACUUM INTO ?").run(process.argv[1])' "$snap"
docker cp "$container:$snap" "$saved/chat.sqlite"
docker exec "$container" rm "$snap"
echo "Backup: $saved"
install -m 644 server.mjs rules.mjs "$base/"
docker restart "$container" >/dev/null
healthy=false
for i in {1..15}; do
  if curl -fsS --max-time 2 http://127.0.0.1:8787/healthz | grep -q '"version":"0.8"'; then healthy=true; break; fi
  sleep 1
done
if [ "$healthy" != true ]; then
  cp -p "$saved/server.mjs" "$saved/rules.mjs" "$base/"
  docker restart "$container" >/dev/null
  echo 'New API failed its local check. Previous code restored.'; exit 1
fi
for svc in http https; do
  firewall-cmd --zone=public --add-service="$svc"
  firewall-cmd --permanent --zone=public --add-service="$svc"
done
if ! docker inspect conmi-edge >/dev/null 2>&1; then
  install -d /opt/conmi-edge
  cat > /opt/conmi-edge/Caddyfile <<'CADDY'
{
    admin off
    servers {
        protocols h1 h2
    }
}
api.pleta.org {
    reverse_proxy 127.0.0.1:8787
}
CADDY
  docker run -d --name conmi-edge --label org.pleta.conmi.edge=v1 --network host --restart unless-stopped \
    -v /opt/conmi-edge/Caddyfile:/etc/caddy/Caddyfile:ro,Z -v conmi-edge-data:/data -v conmi-edge-config:/config caddy:2-alpine
else
  docker start conmi-edge >/dev/null
fi
for i in {1..24}; do
  if curl -fsS --max-time 4 "https://$domain/healthz" | grep -q '"version":"0.8"'; then echo 'Conmi HTTPS ready'; exit 0; fi
  sleep 3
done
docker logs --tail 15 conmi-edge
echo 'Local API ready. Public HTTPS not verified; check public DNS, certificate logs and provider TCP 80/443.'; exit 1
