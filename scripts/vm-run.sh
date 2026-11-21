#!/usr/bin/env bash
# Automated "close door" test of kage v0.3 on a DISPOSABLE Hyper-V VM (docs/manual-test-vm.md).
# Runs on WSL; every firewall write happens on the VM, over ssh. Never point it at a
# machine you care about.
#   scripts/vm-run.sh VM_IP [LAN_CIDR]
#   REACH_VIA_WINDOWS=1 scripts/vm-run.sh VM_IP 172.17.16.0/20   (VM on the Default Switch)
# Needs: the VM user (VM_USER, default tester) with passwordless sudo, Docker, and the
# key ~/.ssh/kage-vm. It drives the production DockerUser through vmtool (go build -tags
# vmtest) in a transient systemd unit with the service's hardening, so Telegram is not
# needed. Writes docs/vm-results-<date>.md (not committed).
set -eu

usage() { echo "usage: $0 VM_IP [LAN_CIDR]" >&2; exit 2; }
if [ $# -lt 1 ] || [ $# -gt 2 ]; then usage; fi
VM_IP=$1
LAN_CIDR=${2:-}
TS_CIDR=100.64.0.0/10
VM_USER=${VM_USER:-tester}
ipv4='([0-9]{1,3}\.){3}[0-9]{1,3}'
# These end up in remote command lines: accept only plain IPv4 and a safe user name.
[[ $VM_IP =~ ^${ipv4}$ ]] || { echo "VM_IP must be an IPv4 address" >&2; exit 2; }
[ -z "$LAN_CIDR" ] || [[ $LAN_CIDR =~ ^${ipv4}/[0-9]{1,2}$ ]] || { echo "LAN_CIDR must be like 192.168.1.0/24" >&2; exit 2; }
[[ $VM_USER =~ ^[a-z_][a-z0-9_-]*$ ]] || { echo "bad VM_USER" >&2; exit 2; }

cd "$(dirname "$0")/.."
KEY=$HOME/.ssh/kage-vm
[ -r "$KEY" ] || { echo "missing $KEY" >&2; exit 2; }
SSH_OPTS=(-i "$KEY" -o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new
	-o UserKnownHostsFile="$HOME/.ssh/kage-vm.known_hosts" -o LogLevel=ERROR)
DEST=$VM_USER@$VM_IP

work=$(mktemp -d)
switched=""
cleanup() {
	if [ -n "$switched" ]; then
		echo "== restoring iptables-nft on the VM"
		rh cleanup >/dev/null 2>&1 || echo "WARN: could not reopen leftover doors"
		rh backend nft >/dev/null 2>&1 || echo "WARN: could not restore iptables-nft: run it by hand"
	fi
	rm -rf "$work"
}
trap cleanup EXIT

# shellcheck disable=SC2029 # the args are validated tokens, meant to expand here
rh() { ssh "${SSH_OPTS[@]}" "$DEST" bash kage-vm/vm-helper.sh "$@" </dev/null; }

# From WSL, with the Windows host's address when the VM is on the External Switch.
# shellcheck disable=SC2016 # $1 expands in the child bash
# REACH_VIA_WINDOWS=1: the VM is on the Default Switch (NAT), which WSL cannot route to;
# the client is then Windows itself (its vEthernet address, e.g. 172.17.16.1).
reach() {
	if [ "${REACH_VIA_WINDOWS:-}" = 1 ]; then
		/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -Command \
			"if ((Test-NetConnection $VM_IP -Port 8080 -WarningAction SilentlyContinue).TcpTestSucceeded) { exit 0 } else { exit 1 }" \
			</dev/null >/dev/null 2>&1
		return
	fi
	if command -v nc >/dev/null; then nc -z -w 3 "$VM_IP" 8080 </dev/null
	else timeout 5 bash -c ': </dev/tcp/"$1"/8080' _ "$VM_IP" 2>/dev/null; fi
}
blocked() { ! reach; }

# Results: ST[row] is OK / FALLO / sin probar; a FALLO is never overwritten by an OK.
declare -A ST NT
res() { # row status note
	echo "  [$([ "$2" = OK ] && echo PASS || echo FAIL)] row $1: $3"
	if [ "${ST[$1]:-}" != FALLO ]; then ST[$1]=$2; fi
	NT[$1]="${NT[$1]:+${NT[$1]}; }$3"
}
check() { # row note command...
	local row=$1 note=$2
	shift 2
	if "$@"; then res "$row" OK "$note"; else res "$row" FALLO "$note"; fi
}
count_is() { [ "$(rh count "$1" 2>/dev/null || echo x)" = "$2" ]; }

echo "== building kagectl and vmtool (linux/amd64)"
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0
version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
go build -trimpath -ldflags "-X main.version=$version" -o "$work/kagectl" ./cmd/kagectl </dev/null
go build -trimpath -tags vmtest -o "$work/vmtool" ./internal/firewall/vmtool </dev/null

cat >"$work/vm-helper.sh" <<'HELPER'
#!/bin/bash
# Runs on the VM, as the test user; uploaded by scripts/vm-run.sh.
set -eu
cd "$HOME/kage-vm"
STATE=$HOME/kage-vm/state
compose() { if sudo docker compose version >/dev/null 2>&1; then sudo docker compose "$@"; else sudo docker-compose "$@"; fi; }
web_up() {
	compose up -d >&2
	for _ in $(seq 30); do curl -sf -m 2 http://127.0.0.1:8080 >/dev/null && return 0; sleep 1; done
	echo "web did not answer on 127.0.0.1:8080" >&2; return 1
}
fw() { sudo iptables -w -S DOCKER-USER; echo ---; sudo iptables -w -S FORWARD; echo ---; sudo iptables -w -t nat -S DOCKER; }
cmd=$1; shift
case $cmd in
setup)
	st=0; cloud-init status --wait >/dev/null 2>&1 || st=$?
	[ "$st" = 0 ] || [ "$st" = 2 ] || { echo "cloud-init failed ($st)" >&2; exit 1; }
	sudo install -o root -g root -m 0755 kagectl vmtool /usr/local/bin/
	mkdir -p www "$STATE" && chmod 700 "$STATE"
	echo "kage test OK" >www/index.html
	printf 'services:\n  web:\n    image: busybox:1.37.0\n    command: ["httpd", "-f", "-p", "80", "-h", "/www"]\n    volumes:\n      - ./www:/www:ro\n    ports:\n      - "8080:80"\n' >compose.yml
	/usr/local/bin/kagectl version ;;
backend) # nft | legacy
	[ -x "/usr/sbin/iptables-$1" ] || { echo "no /usr/sbin/iptables-$1" >&2; exit 1; }
	sudo update-alternatives --set iptables "/usr/sbin/iptables-$1" >/dev/null
	sudo update-alternatives --set ip6tables "/usr/sbin/ip6tables-$1" >/dev/null
	sudo systemctl restart docker
	web_up
	echo "version=$(sudo iptables -V)"
	if [ -e /run/xtables.lock ]; then echo lock=yes; else echo lock=no; fi ;;
cleanup) # reopen doors a previous run left, by their own specs
	for f in "$STATE"/door-*.json; do
		[ -e "$f" ] || continue
		id=${f##*/door-}; sudo /usr/local/bin/vmtool -state "$STATE" open "${id%.json}"
	done ;;
tool) # caps(comma-separated) vmtool-args...: same hardening as kage-guard.service
	caps=${1//,/ }; shift
	sudo systemd-run --wait --pipe --collect --quiet -p User="$(id -un)" \
		-p AmbientCapabilities="$caps" -p CapabilityBoundingSet="$caps" \
		-p NoNewPrivileges=yes -p ProtectSystem=strict -p ProtectHome=read-only \
		-p ReadWritePaths="$STATE -/run/xtables.lock" \
		-p PrivateTmp=yes -p PrivateDevices=yes -p ProtectKernelTunables=yes \
		-p ProtectKernelModules=yes -p ProtectKernelLogs=yes -p ProtectControlGroups=yes \
		-p ProtectClock=yes -p ProtectHostname=yes \
		-p RestrictAddressFamilies="AF_UNIX AF_INET AF_INET6 AF_NETLINK" \
		-p RestrictNamespaces=yes -p RestrictRealtime=yes -p RestrictSUIDSGID=yes \
		-p LockPersonality=yes -p MemoryDenyWriteExecute=yes -p SystemCallArchitectures=native \
		-p SystemCallFilter=@system-service -p ProtectProc=invisible -p ProcSubset=pid -p UMask=0077 \
		-E VMTOOL_STATE="$STATE" /usr/local/bin/vmtool "$@" ;;
snap) fw >"snap-$1.txt" 2>/dev/null ;;
diff) fw 2>/dev/null | diff "snap-$1.txt" - ;;
count) sudo iptables -w -S DOCKER-USER 2>/dev/null | grep -c -- "kage:$1" || true ;;
rules) sudo iptables -w -S DOCKER-USER 2>/dev/null ;;
local) curl -sf -m 5 http://127.0.0.1:8080 | grep -q "kage test OK" ;;
egress) compose exec -T web wget -S -O /dev/null -T 5 http://1.1.1.1 2>&1 | grep -q "HTTP/1.1 30[0-9]" ;; # by IP: the Default Switch DNS is unreliable
*) echo "unknown: $cmd" >&2; exit 2 ;;
esac
HELPER

echo "== waiting for ssh on $VM_IP"
for i in $(seq 30); do
	ssh "${SSH_OPTS[@]}" "$DEST" true </dev/null && break
	[ "$i" = 30 ] && { echo "no ssh to $DEST" >&2; exit 1; }
	sleep 5
done
ssh "${SSH_OPTS[@]}" "$DEST" mkdir -p kage-vm </dev/null
scp -q "${SSH_OPTS[@]}" "$work/kagectl" "$work/vmtool" "$work/vm-helper.sh" "$DEST:kage-vm/"
echo "== cloud-init, install, compose"
setup_out=$(rh setup)
kage_version=$(printf '%s\n' "$setup_out" | tail -n 1)
switched=nft # from here on, the EXIT trap puts the VM back on nft

declare -A IPTV LOCK CAPS
round() { # backend id allow expect(blocked|open) rows...
	local b=$1 id=$2 allow=$3 expect=$4 out c caps="" n
	echo "-- $b: close door $id allowing $allow"
	for c in CAP_NET_ADMIN CAP_NET_ADMIN,CAP_NET_RAW; do
		if out=$(rh tool "$c" close "$id" 8080 tcp "$allow" 2>&1); then caps=$c; break; fi
		echo "  close with $c failed: $(printf '%s' "$out" | tail -n 1)"
	done
	if [ -z "$caps" ]; then
		res "$5" FALLO "$b: close failed even with CAP_NET_RAW"
		return 1
	fi
	CAPS[$b]=$caps
	n=$(rh count "$id" 2>/dev/null || echo 0)
	res "$5" OK "$b: $n kage:$id rules with ${caps//,/+}"
	rh rules | sed 's/^/    /'
	if [ "$expect" = blocked ]; then
		check 4 "$b: WSL->VM:8080 blocked (allow $allow)" blocked
	else
		check 9 "$b: WSL->VM:8080 passes (allow $allow)" reach
	fi
	check 6 "$b: VM reaches 127.0.0.1:8080" rh local
	check 7 "$b: container egress (TCP to 1.1.1.1:80)" rh egress
	rh tool "$caps" recover >/dev/null 2>&1 || true
	check 10 "$b: recover keeps the $n rules of a finished door" count_is "$id" "$n"
	if rh tool "$caps" open "$id" >/dev/null 2>&1; then
		check 10 "$b: open removes all kage:$id rules" count_is "$id" 0
	else
		res 10 FALLO "$b: open $id failed"
	fi
	check "$6" "$b: DOCKER-USER/FORWARD/nat DOCKER identical after open ($id)" rh diff "$b"
}

for b in nft legacy; do
	echo "== backend iptables-$b"
	if ! info=$(rh backend "$b"); then
		res "$([ "$b" = nft ] && echo 3 || echo 13)" FALLO "$b: could not switch backend / start web"
		continue
	fi
	[ "$b" = nft ] || switched=legacy
	IPTV[$b]=$(printf '%s\n' "$info" | sed -n 's/^version=//p')
	LOCK[$b]=$(printf '%s\n' "$info" | sed -n 's/^lock=//p')
	echo "  ${IPTV[$b]}; /run/xtables.lock: ${LOCK[$b]}"
	rh cleanup
	rh snap "$b"
	if [ "$b" = nft ]; then rows="3 8"; id1=0a0001 id2=0a0002; else rows="13 16"; id1=0b0001 id2=0b0002; fi
	if ! reach; then
		res 4 FALLO "$b: WSL could not reach VM:8080 even before closing; the blocked check means nothing"
	fi
	# shellcheck disable=SC2086 # rows is two row numbers
	round "$b" "$id1" "$TS_CIDR" blocked $rows || true
	if [ -n "$LAN_CIDR" ]; then
		# shellcheck disable=SC2086
		round "$b" "$id2" "$LAN_CIDR,$TS_CIDR" open $rows || true
	fi
done

[ -n "$LAN_CIDR" ] || { ST[9]="sin probar"; NT[9]="no LAN_CIDR given"; }
capnote() { case ${CAPS[$1]:-} in CAP_NET_ADMIN) echo "OK|basta CAP_NET_ADMIN (systemd-run, endurecimiento del servicio)";;
	CAP_NET_ADMIN,CAP_NET_RAW) echo "FALLO|hace falta CAP_NET_RAW";; *) echo "sin probar|close no funcionó";; esac; }
IFS='|' read -r 'ST[11]' 'NT[11]' <<<"$(capnote nft)"
case ${CAPS[nft]:-} in CAP_NET_ADMIN) ST[12]=OK; NT[12]="no hace falta";; CAP_NET_ADMIN,CAP_NET_RAW) ST[12]=OK; NT[12]="sí hace falta";; *) ST[12]="sin probar"; NT[12]="";; esac
ST[14]=$([ -n "${LOCK[legacy]:-}" ] && echo OK || echo "sin probar"); NT[14]="existía: ${LOCK[legacy]:-?}"
IFS='|' read -r 'ST[15]' 'NT[15]' <<<"$(capnote legacy)"

row() { printf '| %s | %s | %s | %s |\n' "$1" "$2" "${ST[$1]:-${3:-sin probar}}" "${NT[$1]:-${4:-}}"; }
table() {
	echo "# Resultados VM, kage $kage_version ($(date +%F))"
	echo
	echo "Automático: scripts/vm-run.sh (vmtool + systemd-run, sin Telegram). nft: ${IPTV[nft]:-?}. legacy: ${IPTV[legacy]:-?}."
	echo
	echo "| # | Prueba | Resultado (OK / FALLO / sin probar) | Nota |"
	echo "|---|---|---|---|"
	row 1 "Red usada: External Switch (Wi-Fi) o Plan B (Default Switch)" manual "manual"
	row 2 "3.2 Llega el aviso con **Close door**" manual "manual (Telegram)"
	row 3 "3.4 Close door con **iptables-nft** crea las reglas (servicio solo con \`CAP_NET_ADMIN\`)"
	row 4 "3.5 Móvil por Wi-Fi **bloqueado** con la puerta cerrada (aquí: WSL vía la IP de Windows)"
	row 5 "3.5 Móvil por **Tailscale** pasa" manual "manual"
	row 6 "3.5 La VM llega a sí misma (127.0.0.1)"
	row 7 "3.5 El contenedor sigue saliendo a Internet"
	row 8 "3.6 Abrir (undo) y los \`diff\` dicen **IGUAL**"
	row 9 "3.7 Con la LAN permitida, WSL/Wi-Fi pasa"
	row 10 "3.8 Reiniciar (recover) mantiene las reglas; abrir las quita todas"
	row 11 "4.2 nft: basta \`CAP_NET_ADMIN\`"
	row 12 "4.3 nft: hace falta \`CAP_NET_RAW\`"
	row 13 "4.4 legacy: Close door crea las reglas"
	row 14 "4.4 legacy: ¿existía \`/run/xtables.lock\`?"
	row 15 "4.4 legacy: basta \`CAP_NET_ADMIN\` / hace falta \`CAP_NET_RAW\`"
	row 16 "4.4 legacy: abrir y \`diff\` IGUAL"
}
results=docs/vm-results-$(date +%F).md
table | tee "$results"
echo
echo "Saved $results (not committed). Rows marked manual still need the phone and Telegram."
