# ltmproto — gestor de protocolos VPN/SSH (LTM)

Un solo binario en Go (estático, sin Python ni dependencias en el VPS) que **instala todos los
protocolos de una vez**, crea cuentas con vencimiento automático y muestra cómo conectar.
Reemplaza al script en bash `sshscript-ltm.sh` y a su proxy WebSocket en Python.

## Instalar

```sh
wget -qO install.sh https://raw.githubusercontent.com/DarkFull0726/SSHSCRIPT-LTM/main/install.sh
sudo sh install.sh --all          # binario + todos los protocolos, sin preguntar nada
sudo sh install.sh                # solo el binario; luego escribe: menu
```

`install.sh` descarga el binario y **verifica su sha256 contra el que trae el propio script**; si no
coincide, no instala nada. Si algún puerto por defecto ya lo usa otro programa (nginx en el 80/443),
cámbialo: `sudo ltmproto install --all --port wsproxy=8081 --port trojan=8446`.

## Protocolos

| Protocolo | Puerto por defecto | Notas |
|---|---|---|
| WebSocket/HTTP proxy (`wsproxy`) | tcp 80 | Entra por `X-Real-Host` a SSH, Xray y BHTTPX |
| Xray VLESS + **REALITY** | tcp 2083 | Imita el TLS real de un sitio; no necesita dominio ni certificado |
| Xray VLESS-XHTTP / VMess | 8883 / 8443 (detrás del WS) | |
| Xray Trojan | tcp 443 | Lo que no es Trojan cae a SSH |
| Hysteria2 | udp 38710 | Una sola contraseña (sin multiusuario todavía) |
| TUIC | udp 38711 | **Sin verificar en vivo** (ver abajo) |
| WireGuard | udp 51820 | Cuentas = peers, con su `.conf` listo |
| ZIVPN | udp 5667 | |
| BHTTPX + HCR | tcp 8080 (compartido) | |
| BadVPN UDPGW | 127.0.0.1:7200 | |
| SlowDNS (dnstt) | udp 5300 | Necesita un dominio con registro NS (`--domain`) |
| Stunnel (SSL/TLS) / Dropbear / Shadowsocks | 444 / 445 / 8388 | |

## Uso

```sh
sudo ltmproto menu                         # menú interactivo (también: menu)
sudo ltmproto status                       # qué está instalado y activo
sudo ltmproto user add --proto ssh --days 30 ana
sudo ltmproto user add --proto xray-reality --days 30 luis    # imprime el enlace vless://...
sudo ltmproto user list | renew | del | cleanup
sudo ltmproto update                       # actualización con firma verificada
sudo ltmproto uninstall --all [--self] [--purge]
```

Tipos de cuenta: `ssh`, `xray-reality`, `xray-vless`, `xray-vmess`, `xray-trojan`, `zivpn`, `wireguard`.
Las cuentas vencidas se borran solas cada hora (temporizador systemd) y se pueden borrar a mano con `user cleanup`.

## Seguridad

- **Proxy WS sin el bug de proxy abierto.** El script viejo validaba el destino con `startswith("127.0.0.1")`,
  así que `X-Real-Host: 127.0.0.1.cualquier.com` pasaba. Aquí el destino debe ser una IP literal y estar en
  una lista fija de destinos locales declarados al instalar. Hay pruebas automáticas (`go test ./...`).
- **Nada se ejecuta por shell**: todo con listas de argumentos; los nombres y contraseñas se validan.
- **Binarios de terceros** (Xray, ZIVPN, BadVPN, dnstt, HCR, BHTTPX) se descargan con el hash fijado en
  `install/assets.go` y se rechazan si no coincide. Hysteria2 y TUIC vienen de sus releases oficiales.
- **Actualizaciones firmadas con ed25519**: la llave pública va en el binario, la privada nunca está en este
  repositorio. La firma cubre versión + hash (no se puede forzar una degradación).
- Sin tokens, sin telemetría, sin avisos a terceros.

## Límites conocidos (honestos)

- Probado en vivo en **Ubuntu 20.04** (alta/baja de cuentas de cada tipo, vencimiento, actualización, desinstalación)
  y, para Hysteria2, en Ubuntu 22.04. Solo **x86_64**; los instaladores usan `apt` (Debian/Ubuntu).
- **TUIC**: el formato de configuración del binario fijado (`tuic-server-1.0.0`) no se pudo confirmar ejecutándolo.
- Hysteria2, TUIC y Shadowsocks tienen una sola credencial por instalación (sin cuentas individuales).
- Las cuentas SSH usan shell `/usr/sbin/nologin` (solo túnel); el instalador lo agrega a `/etc/shells` para Dropbear.

## Compilar y publicar

```sh
go vet ./... && go test ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ltmproto-linux-amd64 ./cmd/ltmproto
python3 tools/publish_release.py ltmproto-linux-amd64 X.Y.Z   # firma, publica y regenera install.sh
```

## Script anterior (bash)

`sshscript-ltm.sh` y `sshfree-manager-source.sh` siguen en el repositorio para quien ya los usa:

```bash
wget -q -O /usr/local/bin/menu "https://raw.githubusercontent.com/DarkFull0726/SSHSCRIPT-LTM/main/sshscript-ltm.sh" && chmod +x /usr/local/bin/menu && menu
```

Ese script está en mantenimiento mínimo: usa un proxy WebSocket en Python con el defecto de proxy abierto descrito
arriba y descarga instaladores de terceros sin verificar. Para instalaciones nuevas usa `ltmproto`.
