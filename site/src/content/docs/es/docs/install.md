---
title: Instalación
description: Compila kagectl desde el código o instala una compilación local con el script; plataformas y límites de la suma SHA-256.
---

## Descargar

Los archivos para Linux y macOS están en la [portada](/es/#download), con su `checksums.txt`. El instalador de esa página descarga y comprueba el de tu máquina:

```bash
curl -fsSLO https://kagebit-kage.pages.dev/install.sh
sh install.sh
```

El código fuente está en [GitHub](https://github.com/kagebit/kage); las dos secciones siguientes parten de él.

## Compilar desde el código

Necesita Go 1.27.5 o superior.

```bash
go build -o kagectl ./cmd/kagectl
./kagectl --version
```

## Instantánea local y script de instalación

Genera los archivos con GoReleaser v2.20.2 e instala desde ese directorio:

```bash
go install github.com/goreleaser/goreleaser/v2@v2.20.2
goreleaser release --snapshot --clean

sh scripts/install.sh --from-dir dist                # modo usuario: ~/.local/bin/kagectl
sudo sh scripts/install.sh --system --from-dir dist  # sistema: /usr/local/bin/kagectl, root:root 0755
```

`scripts/install.sh` es corto: léelo antes de ejecutarlo.

| Modo | Instala en | Úsalo cuando |
|---|---|---|
| por defecto (usuario) | `~/.local/bin/kagectl` | Solo vas a escanear. |
| `--system` (necesita root) | `/usr/local/bin/kagectl`, de root, modo 0755 | Quieres el [guardián](/es/docs/guard/). `sudo kagectl guard on` rechaza un binario que no es de root. |
| `--from-dir DIR` | (se combina con cualquiera) | Instala desde una compilación local de instantánea. |

Sin `--from-dir`, el `install.sh` publicado en la web descarga desde la propia web; el del repositorio lleva una URL marcador y se niega a ejecutarse con ella. Si `~/.local/bin` no está en tu `PATH`, el script te dice que lo añadas.

## Comprobación SHA-256 y su límite

El script comprueba el archivo contra `checksums.txt` antes de extraer nada, e instala un único archivo regular.

:::caution
Esa comprobación solo detecta una descarga corrupta, no una release manipulada: `checksums.txt` viene del mismo sitio que el archivo. La firma de las releases (cosign o minisign) aún está pendiente. Con `--from-dir`, las sumas están junto al archivo, así que la comprobación no añade más confianza que la del propio directorio.
:::

## Homebrew y AUR

Próximamente. En el repositorio hay una fórmula de Homebrew (`packaging/homebrew/kagectl.rb`) y un PKGBUILD de AUR (`packaging/aur/PKGBUILD`) preparados con URLs y hashes de marcador. No hay nada publicado.

## Plataformas

- **linux/amd64** es la única plataforma probada.
- linux/arm64, darwin/amd64 y darwin/arm64 se compilan, sin probar.
- Las funciones de firewall apuntan a Debian y Ubuntu con UFW; mira [Firewall](/es/docs/firewall/).

## Actualizar desde la 0.4.0

El comando pasó de `kage` a `kagectl` en la 0.4.1. El instalador deja `kagectl` en su sitio y no toca el binario `kage` antiguo:

```bash
rm ~/.local/bin/kage          # modo usuario
sudo rm /usr/local/bin/kage   # --system
```

Si tenías el guardián en marcha, apágalo y enciéndelo de nuevo con el binario nuevo, usando la ruta de root:

```bash
sudo kagectl guard off
sudo /usr/local/bin/kagectl guard on
```

Tu configuración (`~/.config/kage`) y tu estado (`~/.local/state/kage`) conservan sus rutas. `guard off` mantiene la configuración, el emparejado y el registro de acciones.
