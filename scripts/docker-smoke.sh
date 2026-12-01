#!/usr/bin/env bash
set -euo pipefail

# Exercise the built production image without publishing ports or joining any
# host network. All state belongs to this invocation and is removed on exit.
smoke_image="${1:-proxvn-server:test}"
smoke_name="proxvn-production-smoke-$(date +%s)-$$"
smoke_volume="${smoke_name}-data"
smoke_container_id=""
smoke_volume_created=false
smoke_password="$(openssl rand -hex 24)"

cleanup_smoke() {
    if [[ -n "$smoke_container_id" ]]; then
        docker rm -f "$smoke_container_id" >/dev/null 2>&1 || true
    fi
    if [[ "$smoke_volume_created" == true ]]; then
        docker volume rm "$smoke_volume" >/dev/null 2>&1 || true
    fi
}
trap cleanup_smoke EXIT

docker image inspect "$smoke_image" >/dev/null
docker volume create "$smoke_volume" >/dev/null
smoke_volume_created=true

start_smoke() {
    docker run -d --name "$smoke_name" --network none \
        --mount "type=volume,source=$smoke_volume,target=/data" \
        -e HTTP_PORT=443 -e HTTP_PLAIN_ADDR=off -e DASHBOARD_BIND=127.0.0.1 \
        -e HTTP_DOMAIN=production-smoke.example -e SITE_DOMAIN=production-smoke.example \
        -e PUBLIC_HOST=production-smoke.example -e TUNNEL_HOST=production-smoke.example \
        -e ADMIN_USERNAME=smoke_admin -e "ADMIN_PASSWORD=$smoke_password" \
        -e AUTO_BACKUP=false "$smoke_image"
}

wait_for_health() {
    for ((smoke_attempt = 0; smoke_attempt < 30; smoke_attempt++)); do
        if docker exec "$smoke_container_id" wget -q -O- http://127.0.0.1:8881/health >/dev/null 2>&1; then
            return 0
        fi
        if [[ "$(docker inspect --format '{{.State.Running}}' "$smoke_container_id")" != true ]]; then
            break
        fi
        sleep 1
    done
    docker logs --tail 60 "$smoke_container_id"
    printf 'ERROR: production image did not become healthy.\n' >&2
    return 1
}

smoke_container_id="$(start_smoke)"
wait_for_health
test "$(docker exec "$smoke_container_id" id -u)" = 1000

docker exec "$smoke_container_id" sh -ec '
    getcap /app/proxvn-server | grep -q "cap_net_bind_service=ep"
    data_mode="$(stat -c %a /data)"
    if [ "$data_mode" != 700 ]; then
        printf "ERROR: /data mode is %s; expected 700.\n" "$data_mode" >&2
        exit 1
    fi
    for private_path in /data/proxvn.db /data/jwt.secret; do
        test -s "$private_path"
        private_mode="$(stat -c %a "$private_path")"
        if [ "$private_mode" != 600 ]; then
            printf "ERROR: %s mode is %s; expected 600.\n" "$private_path" "$private_mode" >&2
            exit 1
        fi
        test "$(stat -c %u:%g "$private_path")" = 1000:1000
    done
    for sqlite_path in /data/proxvn.db-wal /data/proxvn.db-shm; do
        if [ -e "$sqlite_path" ]; then
            test "$(stat -c %a "$sqlite_path")" = 600
        fi
    done
    # The test origin intentionally uses its generated self-signed certificate.
    wget -q --no-check-certificate --header="Host: production-smoke.example" -O /dev/null https://127.0.0.1/
    wget -q --no-check-certificate --header="Host: production-smoke.example" -O /dev/null https://127.0.0.1/console/
    wget -q -O- http://127.0.0.1:8881/health
'

smoke_secret_before="$(docker exec "$smoke_container_id" sha256sum /data/jwt.secret)"
docker stop --time 15 "$smoke_container_id" >/dev/null
docker rm "$smoke_container_id" >/dev/null
smoke_container_id=""
smoke_container_id="$(start_smoke)"
wait_for_health
test "$smoke_secret_before" = "$(docker exec "$smoke_container_id" sha256sum /data/jwt.secret)"
docker exec "$smoke_container_id" test -s /data/proxvn.db

printf '\nProduction Docker smoke passed: non-root UID, private state, HTTPS, website, console, health and persistence after container recreation.\n'
