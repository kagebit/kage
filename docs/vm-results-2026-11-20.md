# Resultados VM, kage kage v0.2.0-50-gfca679c (2026-11-20)

Automático: scripts/vm-run.sh (vmtool + systemd-run, sin Telegram). nft: iptables v1.8.11 (nf_tables). legacy: iptables v1.8.11 (legacy).

| # | Prueba | Resultado (OK / FALLO / sin probar) | Nota |
|---|---|---|---|
| 1 | Red usada: External Switch (Wi-Fi) o Plan B (Default Switch) | Plan B | Default Switch (NAT); el bloqueo se comprobó desde Windows (172.17.16.1), no desde un móvil por Wi-Fi |
| 2 | 3.2 Llega el aviso con **Close door** | sin probar | en la VM se ejecutó la acción con vmtool (mismo código y permisos que el servicio), no el botón de Telegram |
| 3 | 3.4 Close door con **iptables-nft** crea las reglas (servicio solo con `CAP_NET_ADMIN`) | OK | nft: 2 kage:0a0001 rules with CAP_NET_ADMIN; nft: 3 kage:0a0002 rules with CAP_NET_ADMIN |
| 4 | 3.5 Móvil por Wi-Fi **bloqueado** con la puerta cerrada (aquí: WSL vía la IP de Windows) | OK | nft: WSL->VM:8080 blocked (allow 100.64.0.0/10) |
| 5 | 3.5 Móvil por **Tailscale** pasa | OK | puerta cerrada con allow 100.64.0.0/10: el móvil de kagebit por Tailscale vio «kage test OK»; Windows por la red interna, bloqueado; reabierta después, 0 reglas kage |
| 6 | 3.5 La VM llega a sí misma (127.0.0.1) | OK | nft: VM reaches 127.0.0.1:8080; nft: VM reaches 127.0.0.1:8080 |
| 7 | 3.5 El contenedor sigue saliendo a Internet | OK | nft: container egress (TCP to 1.1.1.1:80); nft: container egress (TCP to 1.1.1.1:80) |
| 8 | 3.6 Abrir (undo) y los `diff` dicen **IGUAL** | OK | nft: DOCKER-USER/FORWARD/nat DOCKER identical after open (0a0001); nft: DOCKER-USER/FORWARD/nat DOCKER identical after open (0a0002) |
| 9 | 3.7 Con la LAN permitida, WSL/Wi-Fi pasa | OK | nft: WSL->VM:8080 passes (allow 172.17.16.0/20,100.64.0.0/10) |
| 10 | 3.8 Reiniciar (recover) mantiene las reglas; abrir las quita todas | OK | nft: recover keeps the 2 rules of a finished door; nft: open removes all kage:0a0001 rules; nft: recover keeps the 3 rules of a finished door; nft: open removes all kage:0a0002 rules |
| 11 | 4.2 nft: basta `CAP_NET_ADMIN` | OK | basta CAP_NET_ADMIN (systemd-run, endurecimiento del servicio) |
| 12 | 4.3 nft: hace falta `CAP_NET_RAW` | OK | no hace falta |
| 13 | 4.4 legacy: Close door crea las reglas | FALLO | legacy: close failed even with CAP_NET_RAW; legacy: close failed even with CAP_NET_RAW |
| 14 | 4.4 legacy: ¿existía `/run/xtables.lock`? | OK | existía: yes |
| 15 | 4.4 legacy: basta `CAP_NET_ADMIN` / hace falta `CAP_NET_RAW` | sin probar | close no funcionó |
| 16 | 4.4 legacy: abrir y `diff` IGUAL | sin probar |  |

## Conclusión (2026-11-20)
- **iptables-nft:** Cerrar puerta funciona con solo `CAP_NET_ADMIN` (no hace falta `CAP_NET_RAW`), bloquea a quien no está permitido, deja pasar redes permitidas y Tailscale, no corta la salida del contenedor, y reabrir deja DOCKER-USER/FORWARD/nat DOCKER idénticos.
- **iptables-legacy:** un proceso no root no puede abrir `/run/xtables.lock` (root:root 0600) ni con `CAP_NET_RAW`. Desde fca679c el guardián no ofrece Cerrar puerta en legacy salvo como root.
- **Sin probar:** el botón de Telegram en la VM y el móvil por Wi-Fi en modo puente.
