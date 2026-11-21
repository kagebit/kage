# Prueba manual de «Cerrar puerta» en una VM de Hyper-V (kage v0.3)

## Automated run (vm-run.sh)

Con una VM desechable ya preparada (Debian 13 cloud, usuario `tester` con sudo sin contraseña, Docker por cloud-init y la clave `~/.ssh/kage-vm`), desde WSL:
```bash
cd ~/src/kage && scripts/vm-run.sh IP_VM [RED_LAN]
```
**Qué cubre.** Compila `kagectl` y `vmtool` (`go build -tags vmtest`, el mismo `DockerUser` y el mismo ejecutor de confianza que el servicio), los copia a la VM y allí, con iptables-nft y luego iptables-legacy: cierra la puerta en una unidad transitoria de `systemd-run` con el mismo endurecimiento que `kage-guard.service` (primero solo `CAP_NET_ADMIN`; si falla, añade `CAP_NET_RAW` y lo anota), comprueba que WSL no llega al 8080 con solo Tailscale permitido, que la VM llega a 127.0.0.1 y que el contenedor sale a Internet, que `recover` (lo que hace el arranque) no quita una puerta terminada, y que al abrir `DOCKER-USER`, `FORWARD` y `nat DOCKER` quedan idénticos a la foto inicial. Con `RED_LAN`, repite permitiendo la LAN y WSL debe pasar (WSL sale con la IP de Windows en la LAN si la VM está en el External Switch). Al final deja la VM en iptables-nft, imprime la tabla de la sección 6 y la guarda en `docs/vm-results-<fecha>.md` (no se commitea).

**Qué sigue siendo manual.** El móvil por Wi-Fi y por Tailscale (filas 1, 5 y la parte de móvil de 4 y 9), y todo lo de Telegram: que llegue el aviso y que el botón **Close door** y `kagectl undo` funcionen desde el servicio real (pasos 2.4, 3.2, 3.4 y 3.6 con el bot). Nunca lo ejecutes en tu WSL: solo escribe reglas en la VM.

Guía para kagebit, pensada para leer en el móvil. Cerrar puerta escribe reglas de firewall, así que **solo se prueba aquí**, en una VM que puedes restaurar, nunca en tu WSL.

Cada paso tiene tres partes:
- **▶ Comando**: lo que pegas.
- **✔ Esperado**: lo que debe salir.
- **✖ Si falla, cópiame**: lo que me tienes que mandar.

**Reglas que no cambian**
- El token del bot solo se teclea en el prompt oculto de `kagectl pair telegram`. Nunca en un comando, un archivo ni un mensaje. Si lo ves en pantalla, para y avísame.
- Nunca `tailscale funnel`.
- No pegues contraseñas, claves ni el contenido de `~/.config/kage/secrets`.
- La v0.3.0 la etiquetas tú al final.

Tiempo: unas 2 horas la primera vez, sobre todo por la instalación de Debian.

---

## 1. Preparación en Windows

Todo en **PowerShell como administrador**: clic derecho en Inicio → «Terminal (Administrador)».

### 1.1 ¿Está Hyper-V activado?
▶
```powershell
Get-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V-All | Select-Object State
```
✔ `Enabled`. Si sale así, salta al paso 1.3.
✖ Cópiame la línea `State`.

### 1.2 Activar Hyper-V
▶
```powershell
Enable-WindowsOptionalFeature -Online -FeatureName Microsoft-Hyper-V-All -All
```
✔ Te pide reiniciar. Reinicia:
```powershell
Restart-Computer
```
WSL sigue funcionando: Hyper-V y WSL 2 conviven.
✖ Cópiame el mensaje de error, sin la ruta de tu usuario.

### 1.3 Descargar Debian 13
1. Descarga la imagen **netinst amd64** desde https://www.debian.org/distrib/netinst y guárdala en `C:\VMs\`.
2. Comprueba su huella. Compara el valor con el de `SHA256SUMS` en la misma página de descarga:
▶
```powershell
Get-FileHash C:\VMs\debian-13*-amd64-netinst.iso -Algorithm SHA256
```
✔ El hash coincide con el de `SHA256SUMS`.
✖ Si no coincide, **no la uses**: bórrala y descárgala otra vez.

### 1.4 Conmutador externo sobre tu Wi-Fi (modo puente)
Busca el nombre de tu adaptador Wi-Fi:
▶
```powershell
Get-NetAdapter | Select-Object Name, InterfaceDescription, Status
```
✔ Aparece uno con «Wi-Fi» o «Wireless» y estado `Up`. Apunta su `Name`, por ejemplo `Wi-Fi`.

Crea el conmutador. Tu Wi-Fi se cortará unos segundos:
▶
```powershell
New-VMSwitch -Name "kage-ext" -NetAdapterName "Wi-Fi" -AllowManagementOS $true
```
✔ Sale una tabla con `kage-ext` y `SwitchType External`.
✖ Cópiame el error. Si dice que el adaptador no admite puente, ve directamente al **Plan B** (1.9).

### 1.5 Crear la VM (generación 2, 2 GB, 2 CPU, 20 GB)
▶
```powershell
New-VM -Name kage-test -Generation 2 -MemoryStartupBytes 2GB -NewVHDPath C:\VMs\kage-test.vhdx -NewVHDSizeBytes 20GB -SwitchName "kage-ext"
```
▶
```powershell
Set-VMProcessor kage-test -Count 2; Set-VMMemory kage-test -DynamicMemoryEnabled $false
```
Secure Boot con la plantilla que acepta Linux:
▶
```powershell
Set-VMFirmware kage-test -EnableSecureBoot On -SecureBootTemplate MicrosoftUEFICertificateAuthority
```
Si Debian no arranca con Secure Boot, desactívalo así:
```powershell
Set-VMFirmware kage-test -EnableSecureBoot Off
```
Monta la ISO y arranca desde ella:
▶
```powershell
Add-VMDvdDrive kage-test -Path (Get-Item C:\VMs\debian-13*-amd64-netinst.iso).FullName
Set-VMFirmware kage-test -FirstBootDevice (Get-VMDvdDrive kage-test)
```
✔ Ningún error.
✖ Cópiame el comando que falló y su error.

### 1.6 Instalar Debian
▶
```powershell
Start-VM kage-test; vmconnect localhost kage-test
```
En el instalador:
1. Elige **Install**, sin entorno gráfico.
2. Crea un usuario normal; en esta guía se llama `tester`.
3. En «Selección de programas» marca solo **SSH server** y **utilidades estándar**.
4. Al terminar, la VM reinicia. Entra con `tester`.

✔ Ves el prompt `tester@kage-test:~$`.

Quita la ISO para que no vuelva a arrancar desde ella:
▶
```powershell
Remove-VMDvdDrive -VMName kage-test -ControllerNumber 0 -ControllerLocation 1
```
(Si da error de posición, quítala desde Hyper-V Manager → Configuración → Unidad de DVD → Quitar.)

### 1.7 ¿Tiene IP de tu Wi-Fi?
En la VM:
▶
```bash
ip -4 addr show | grep inet
```
✔ Una IP de tu red, por ejemplo `192.168.1.57`. Apunta esta **IP_VM** y tu red, por ejemplo **RED_LAN** = `192.168.1.0/24`.
✖ Si solo sale `127.0.0.1`, o la IP no es de tu red, el Wi-Fi no deja hacer puente. Ve al **Plan B** (1.9).

### 1.8 Instantánea 1: Debian limpio
En PowerShell:
▶
```powershell
Checkpoint-VM -Name kage-test -SnapshotName "01-debian-limpio"
```
✔ Sin error. Para volver a ella en cualquier momento:
```powershell
Restore-VMCheckpoint -VMName kage-test -Name "01-debian-limpio" -Confirm:$false
```

### 1.9 Plan B: Default Switch (NAT)
Úsalo solo si el paso 1.4 o el 1.7 fallaron.
▶
```powershell
Connect-VMNetworkAdapter -VMName kage-test -SwitchName "Default Switch"
```
Reinicia la VM y repite el paso 1.7.
✔ Una IP del tipo `172.x.x.x`. Esa es tu **IP_VM**.

Con el Plan B solo Windows llega a la VM, ni tu móvil ni tu LAN. Las pruebas desde el móvil por Wi-Fi (3.4 y 3.5) se cambian por pruebas desde Windows, como se indica en cada paso. **En la tabla final, marca la parte LAN/móvil como «sin probar».**

---

## 2. Preparar la VM

### 2.1 Docker y herramientas
En la VM:
▶
```bash
sudo apt update && sudo apt install -y docker.io docker-compose iptables libcap2-bin netcat-openbsd curl
```
▶
```bash
sudo usermod -aG docker $USER
```
Sal de la sesión y vuelve a entrar:
```bash
exit
```
▶
```bash
docker version --format '{{.Server.Version}}' && docker compose version && iptables -V
```
✔ Una versión de Docker, `Docker Compose version v2.…` e `iptables v1.8.… (nf_tables)`.
✖ Cópiame las tres líneas.

### 2.2 Instantánea 2: con Docker
En PowerShell:
▶
```powershell
Checkpoint-VM -Name kage-test -SnapshotName "02-con-docker"
```

### 2.3 Copiar kagectl a la VM
Primero, en tu **WSL**, genera el paquete:
▶
```bash
cd ~/src/kage && goreleaser release --snapshot --clean
```
Luego, en **PowerShell normal** (no hace falta administrador), cópialo a la VM:
▶
```powershell
$d = "\\wsl.localhost\Debian\home\USUARIO\src\kage"
scp "$d\dist\kagectl_0.0.0-SNAPSHOT-none_linux_amd64.tar.gz" "$d\dist\checksums.txt" "$d\scripts\install.sh" tester@IP_VM:~/
```
✔ Pide la contraseña de `tester` (la de la VM, no la tuya) y copia 3 archivos.
✖ Cópiame el error de `scp`.

En la VM:
▶
```bash
mkdir -p dist && mv kagectl_*.tar.gz checksums.txt dist/ && sudo sh install.sh --system --from-dir dist && kagectl version
```
✔ `…tar.gz: OK`, `Installed kagectl … to /usr/local/bin/kagectl` y la versión.
✖ Cópiame la salida.

### 2.4 Mover el bot de pruebas a la VM
Telegram solo deja a **un** lector por bot. Primero apaga el guardián de tu **WSL**:
▶ (en WSL)
```bash
sudo kagectl guard off
```
✔ `kagectl guard is off…`

En la VM:
▶
```bash
kagectl pair telegram
```
Pega el token **en el prompt oculto** y envía a tu bot el `/start` con las 6 cifras.
✔ `Paired.`
✖ Si sale `Conflict`, el guardián de WSL sigue encendido: repite el primer comando de este paso.

### 2.5 Tailscale en la VM
Sigue las instrucciones oficiales para Debian 13 en https://tailscale.com/download/linux. Usan el repositorio de Tailscale, sin `curl | sh`. Después:
▶
```bash
sudo tailscale up && tailscale ip -4
```
✔ Una IP `100.x.y.z`. Apunta esta **IP_TS**.
**Nunca** ejecutes `tailscale funnel`.

### 2.6 El servicio de prueba (web en el puerto 8080)
Una web tiene la ventaja de que la puedes abrir desde el navegador del móvil.
▶
```bash
mkdir -p ~/kage-vm/www && cd ~/kage-vm && echo "kage test OK" > www/index.html && printf 'services:\n  web:\n    image: busybox:1.37.0\n    command: ["httpd", "-f", "-p", "80", "-h", "/www"]\n    volumes:\n      - ./www:/www:ro\n    ports:\n      - "8080:80"\n' > compose.yml
```
(Va en `~` y no en `/tmp`: el guardián no ve los compose que estén en `/tmp`.)

---

## 3. Pruebas

### 3.1 Foto del firewall antes de nada
▶
```bash
sudo iptables -S DOCKER-USER > ~/antes-user.txt; sudo iptables -S FORWARD > ~/antes-fwd.txt; sudo iptables -t nat -S DOCKER > ~/antes-nat.txt; cat ~/antes-user.txt
```
✔ Algo como `-N DOCKER-USER` y `-A DOCKER-USER -j RETURN`.
✖ Cópiame `antes-user.txt`.

### 3.2 Ronda 1: solo Tailscale permitido
Así tu móvil por Wi-Fi (LAN) **debe quedar bloqueado**.
▶
```bash
mkdir -p ~/.config/kage && printf '[network]\nallow = ["100.64.0.0/10"]\n' >> ~/.config/kage/config.toml && cat ~/.config/kage/config.toml
```
✔ Ves `chat_id = …` y el bloque `[network]`. **No me copies el `chat_id`.**

Arranca el guardián:
▶
```bash
sudo kagectl guard on && sudo kagectl guard status
```
✔ `service active` y `telegram paired`.

Levanta la web:
▶
```bash
cd ~/kage-vm && docker compose up -d
```
✔ En el móvil llega un aviso **R4 … web :8080** con los botones Stop, Close door, It's intended y Tomorrow.
✖ Si no sale **Close door**, cópiame `sudo kagectl guard status` y la salida de:
```bash
sudo journalctl -u kage-guard -n 30 --no-pager
```

### 3.3 Antes de cerrar: todo llega
1. Móvil en **la misma Wi-Fi**: abre `http://IP_VM:8080`. ✔ «kage test OK».
2. Móvil con **Wi-Fi apagado, datos móviles y Tailscale activo**: abre `http://IP_TS:8080`. ✔ «kage test OK».
3. *(Plan B)* En PowerShell:
```powershell
Test-NetConnection IP_VM -Port 8080
```
✔ `TcpTestSucceeded : True`.

### 3.4 Cerrar puerta
Pulsa **🔒 Close door** en el aviso.
✔ El mensaje cambia a «Door closed for IPv4…».
✖ Cópiame el texto del mensaje y la salida de:
```bash
sudo journalctl -u kage-guard -n 30 --no-pager
```

Mira las reglas:
▶
```bash
sudo iptables -S DOCKER-USER
```
✔ Encima del `-j RETURN` final de Docker aparecen, con `--comment "kage:<id>"` y `--ctstate DNAT … --ctorigdstport 8080`:
- una regla `-s 100.64.0.0/10 … -j RETURN`;
- después una regla `… -j DROP`.
El `-A DOCKER-USER -j RETURN` de Docker sigue al final.
✖ Cópiame toda la salida.

**Esto responde a la incógnita 1 con iptables-nft:** el servicio corre como `tester` solo con `CAP_NET_ADMIN`. Si las reglas aparecen, esa capacidad basta con nft.

### 3.5 ¿Quién pasa con la puerta cerrada?
1. Móvil en **la misma Wi-Fi**: `http://IP_VM:8080`. ✔ **No carga**: se queda esperando hasta agotar el tiempo.
2. Móvil con **datos y Tailscale**: `http://IP_TS:8080`. ✔ **Carga** «kage test OK».
3. Desde la propia VM:
```bash
curl -s http://127.0.0.1:8080
```
✔ «kage test OK» (la propia máquina siempre llega).
4. *(Plan B)* Desde Windows:
```powershell
Test-NetConnection IP_VM -Port 8080
```
✔ `False`. El móvil por Wi-Fi queda «sin probar».
5. El contenedor sigue saliendo a Internet:
```bash
docker compose exec web wget -qO- -T 5 http://example.com | head -c 60
```
✔ Sale HTML.
✖ En cualquiera de estos puntos, dime cuál falló y qué viste.

### 3.6 Deshacer (reabrir la puerta)
▶
```bash
sudo kagectl undo
```
✔ `Reopened the door of web :8080.`
▶
```bash
sudo iptables -S DOCKER-USER > ~/despues-user.txt; sudo iptables -S FORWARD > ~/despues-fwd.txt; sudo iptables -t nat -S DOCKER > ~/despues-nat.txt; diff ~/antes-user.txt ~/despues-user.txt && diff ~/antes-fwd.txt ~/despues-fwd.txt && diff ~/antes-nat.txt ~/despues-nat.txt && echo IGUAL
```
✔ `IGUAL`: kage solo borró sus reglas exactas y la red de Docker queda intacta.
✖ Cópiame la salida de `diff`. Solo trae reglas de iptables, no secretos.

Comprueba que vuelve a llegar el móvil por Wi-Fi: `http://IP_VM:8080`. ✔ Carga.

### 3.7 Ronda 2: LAN y Tailscale permitidos
Cambia la lista de redes permitidas. Pon tu **RED_LAN** del paso 1.7:
▶
```bash
sed -i 's#^allow = .*#allow = ["RED_LAN", "100.64.0.0/10"]#' ~/.config/kage/config.toml && grep '^allow' ~/.config/kage/config.toml && sudo systemctl restart kage-guard
```
Provoca un aviso nuevo:
▶
```bash
cd ~/kage-vm && docker compose down && docker compose up -d
```
Pulsa **🔒 Close door** otra vez.
1. Móvil en la Wi-Fi: `http://IP_VM:8080`. ✔ **Carga**, porque tu LAN está permitida.
2. Móvil con datos y Tailscale: `http://IP_TS:8080`. ✔ **Carga**.
3. `sudo iptables -S DOCKER-USER`. ✔ Dos reglas RETURN (RED_LAN y 100.64.0.0/10), una DROP y el RETURN de Docker al final.

### 3.8 Reiniciar no rompe nada
▶
```bash
sudo systemctl restart kage-guard && sudo iptables -S DOCKER-USER | grep -c kage:
```
✔ `3`: las mismas reglas siguen ahí. Al arrancar, kage solo limpia los cierres que quedaron a medias.
▶
```bash
sudo kagectl undo && sudo iptables -S DOCKER-USER | grep -c kage:
```
✔ `Reopened…` y `0`.

---

## 4. Las incógnitas: `CAP_NET_ADMIN` y `CAP_NET_RAW`

La respuesta más fiable es la del paso 3.4, porque es el propio servicio el que cierra la puerta. Esto lo confirma a mano.

### 4.1 Sin capacidades, falla (control)
▶
```bash
iptables -S DOCKER-USER
```
✔ `Permission denied (you must be root)`.

### 4.2 Solo `CAP_NET_ADMIN`
▶
```bash
sudo capsh --caps="cap_net_admin+eip cap_setpcap,cap_setuid,cap_setgid+ep" --keep=1 --user=$USER --addamb=cap_net_admin -- -c 'iptables -w -S DOCKER-USER > /dev/null && echo SOLO_NET_ADMIN_OK'
```
✔ `SOLO_NET_ADMIN_OK`.
✖ Cópiame el error. Si es un error de uso de `capsh`, también me vale: lo ajusto.

### 4.3 Con `CAP_NET_RAW` además
Solo si 4.2 falló:
▶
```bash
sudo capsh --caps="cap_net_admin,cap_net_raw+eip cap_setpcap,cap_setuid,cap_setgid+ep" --keep=1 --user=$USER --addamb=cap_net_admin,cap_net_raw -- -c 'iptables -w -S DOCKER-USER > /dev/null && echo CON_NET_RAW_OK'
```
✔ / ✖ Anota cuál sale.

### 4.4 Lo mismo con iptables-legacy
Pasa la VM a legacy. Docker tiene que reiniciarse para reescribir sus reglas:
▶
```bash
sudo update-alternatives --set iptables /usr/sbin/iptables-legacy && sudo update-alternatives --set ip6tables /usr/sbin/ip6tables-legacy && sudo systemctl restart docker && iptables -V
```
✔ `iptables v1.8.… (legacy)`.
▶
```bash
ls -l /run/xtables.lock
```
Anota si existe: con legacy, iptables necesita escribir ese archivo de bloqueo.

Repite:
- **3.1** (foto «antes», que con legacy cambia);
- **3.2** (con `cd ~/kage-vm && docker compose down && docker compose up -d` para que llegue un aviso);
- **3.4**;
- **3.6**;
- **4.2** y **4.3**.

Lo que más importa: ¿aparecen las reglas en 3.4 con legacy?
✖ Si no aparecen, cópiame:
```bash
sudo journalctl -u kage-guard -n 30 --no-pager
```

Al terminar, vuelve a nft o restaura la instantánea `02-con-docker`.

---

## 5. Recoger

1. En la VM, desconecta Tailscale:
```bash
sudo tailscale logout
```
Luego borra la máquina en el panel de administración de Tailscale.
2. Vuelve a encender el guardián en tu **WSL**:
```bash
sudo kagectl guard on
```
✔ Los avisos vuelven a llegar desde WSL.
3. Si quieres, restaura la instantánea `01-debian-limpio` o borra la VM:
```powershell
Remove-VM kage-test -Force
```
Borra también `C:\VMs\kage-test.vhdx` si ya no la necesitas.

---

## 6. Tabla de resultados (rellénala y mándamela)

| # | Prueba | Resultado (OK / FALLO / sin probar) | Nota |
|---|---|---|---|
| 1 | Red usada: External Switch (Wi-Fi) o Plan B (Default Switch) | | |
| 2 | 3.2 Llega el aviso con **Close door** | | |
| 3 | 3.4 Close door con **iptables-nft** crea las reglas (servicio solo con `CAP_NET_ADMIN`) | | |
| 4 | 3.5 Móvil por Wi-Fi **bloqueado** con la puerta cerrada | | |
| 5 | 3.5 Móvil por **Tailscale** pasa | | |
| 6 | 3.5 La VM llega a sí misma (127.0.0.1) | | |
| 7 | 3.5 El contenedor sigue saliendo a Internet | | |
| 8 | 3.6 `sudo kagectl undo` reabre y los `diff` dicen **IGUAL** | | |
| 9 | 3.7 Con la LAN permitida, el móvil por Wi-Fi pasa | | |
| 10 | 3.8 Reiniciar el servicio mantiene las reglas; undo las quita todas | | |
| 11 | 4.2 nft: basta `CAP_NET_ADMIN` (capsh) | | |
| 12 | 4.3 nft: hace falta `CAP_NET_RAW` | | |
| 13 | 4.4 legacy: Close door crea las reglas | | |
| 14 | 4.4 legacy: ¿existía `/run/xtables.lock`? | | |
| 15 | 4.4 legacy: basta `CAP_NET_ADMIN` / hace falta `CAP_NET_RAW` | | |
| 16 | 4.4 legacy: undo y `diff` IGUAL | | |

Con esta tabla actualizo STATUS.md y OPEN_QUESTIONS.md. Si todo sale OK, la v0.3.0 la etiquetas tú:
```bash
git -C ~/src/kage tag -a v0.3.0 -m "kage 0.3.0"
```

---

## 7. Pasada corta tras el rename (`kage` → `kagectl`, v0.4.1)

Unos 20 minutos. Comprueba que el binario renombrado se instala, que el servicio apunta a él y que «Cerrar puerta» sigue funcionando igual. Parte de la VM ya preparada en las secciones 1 y 2 (Docker, Tailscale, bot emparejado y el servicio de prueba de 2.6). Las reglas de siempre siguen valiendo: token solo en el prompt oculto, nunca `tailscale funnel`.

**Atajo:** `scripts/vm-run.sh IP_VM` ya compila `kagectl` y comprueba solo, sin Telegram ni móvil, lo de 7.4 y 7.7 (cerrar puerta y `diff` idéntico). El resto es a mano.

### 7.1 Instalar con `install.sh --system`
En tu **WSL**:
▶
```bash
cd ~/src/kage && goreleaser release --snapshot --clean
```
En **PowerShell normal**:
▶
```powershell
$d = "\\wsl.localhost\Debian\home\USUARIO\src\kage"
scp (Get-Item "$d\dist\kagectl_*_linux_amd64.tar.gz").FullName "$d\dist\checksums.txt" "$d\scripts\install.sh" tester@IP_VM:~/
```
En la **VM**:
▶
```bash
rm -rf dist && mkdir dist && mv kagectl_*.tar.gz checksums.txt dist/ && sudo sh install.sh --system --from-dir dist && kagectl --version && command -v kage
```
✔ `…tar.gz: OK`, `Installed kagectl … to /usr/local/bin/kagectl` y `kagectl <versión> (commit …, built …)`. Si `command -v kage` imprime una ruta, es el binario viejo: bórralo con `sudo rm /usr/local/bin/kage`.
✖ Cópiame la salida.

### 7.2 Foto del firewall
▶
```bash
sudo iptables -S DOCKER-USER > ~/antes-user.txt; sudo iptables -S FORWARD > ~/antes-fwd.txt; sudo iptables -t nat -S DOCKER > ~/antes-nat.txt; iptables -V
```
✔ `iptables v1.8.… (nf_tables)`. Si sale `legacy`, vuelve a nft (4.4, al revés) o restaura la instantánea `02-con-docker`.

### 7.3 `kagectl guard on`
▶
```bash
sudo kagectl guard off; sudo kagectl guard on && sudo kagectl guard status && systemctl cat kage-guard | grep ExecStart
```
✔ `service active`, `telegram paired` y `ExecStart=/usr/local/bin/kagectl …` (no `/usr/local/bin/kage`).
✖ Cópiame la salida y `sudo journalctl -u kage-guard -n 30 --no-pager`.

### 7.4 Cerrar puerta
Deja en `~/.config/kage/config.toml` solo Tailscale permitido (`allow = ["100.64.0.0/10"]`, como en 3.2) y provoca un aviso:
▶
```bash
grep '^allow' ~/.config/kage/config.toml && cd ~/kage-vm && docker compose down && docker compose up -d
```
Pulsa **🔒 Close door** en el aviso.
▶
```bash
sudo iptables -S DOCKER-USER | grep -c kage:
```
✔ El mensaje cambia a «Door closed for IPv4…» y el número es `2` (un RETURN para 100.64.0.0/10 y un DROP).

### 7.5 El tailnet sigue pasando
1. Móvil con **datos móviles y Tailscale**: `http://IP_TS:8080`. ✔ Carga «kage test OK».
2. Móvil en **la misma Wi-Fi**: `http://IP_VM:8080`. ✔ No carga (en Plan B: `Test-NetConnection IP_VM -Port 8080` da `False`).

### 7.6 Deshacer
▶
```bash
sudo kagectl undo
```
✔ `Reopened the door of web :8080.`

### 7.7 Reglas de Docker idénticas
▶
```bash
sudo iptables -S DOCKER-USER > ~/despues-user.txt; sudo iptables -S FORWARD > ~/despues-fwd.txt; sudo iptables -t nat -S DOCKER > ~/despues-nat.txt; diff ~/antes-user.txt ~/despues-user.txt && diff ~/antes-fwd.txt ~/despues-fwd.txt && diff ~/antes-nat.txt ~/despues-nat.txt && echo IGUAL
```
✔ `IGUAL`.
✖ Cópiame la salida de `diff` (solo reglas de iptables, no secretos).

Al terminar, apaga el guardián de la VM (`sudo kagectl guard off`) y vuelve a encender el de tu WSL (sección 5, paso 2).

### 7.8 Resultados de la pasada corta (rellénala y mándamela)

| # | Prueba | Resultado (OK / FALLO / sin probar) | Nota |
|---|---|---|---|
| 1 | 7.1 `install.sh --system` instala `/usr/local/bin/kagectl` con checksum OK | | |
| 2 | 7.1 `kagectl --version` muestra versión, commit y fecha | | |
| 3 | 7.1 No queda el binario viejo `kage` (o lo borraste) | | |
| 4 | 7.3 `kagectl guard on`: servicio activo, bot emparejado, `ExecStart` apunta a `kagectl` | | |
| 5 | 7.4 Close door crea las 2 reglas `kage:` | | |
| 6 | 7.5 Móvil por Tailscale pasa; por Wi-Fi no | | |
| 7 | 7.6 `sudo kagectl undo` reabre la puerta | | |
| 8 | 7.7 `diff` de `DOCKER-USER`, `FORWARD` y `nat DOCKER` dice **IGUAL** | | |
