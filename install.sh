#!/bin/sh
# Instalador de ltmproto (LTM): descarga el binario, VERIFICA su sha256 y lo instala.
# Uso:   sudo sh install.sh --all          (instala el binario y todos los protocolos)
#        sudo sh install.sh                (solo instala el binario; luego escribe: menu)
set -eu

VERSION="0.2.5"
SHA256="b8043091ccf74a0c35cb889572bf0f8c6f905882574586e8f443037056b7c00b"
URL="https://ltmia.darkzfull.cloud/proto/ltmproto/ltmproto-${VERSION}-linux-amd64"

[ "$(id -u)" -eq 0 ] || { echo "Ejecuta como root (sudo sh install.sh)"; exit 1; }
[ "$(uname -s)" = "Linux" ] || { echo "Solo Linux"; exit 1; }
case "$(uname -m)" in x86_64|amd64) ;; *) echo "Por ahora solo x86_64 (amd64)"; exit 1 ;; esac

TMP="$(mktemp)"
trap 'rm -f "$TMP"' EXIT
echo "Descargando ltmproto ${VERSION}..."
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$URL" -o "$TMP"
elif command -v wget >/dev/null 2>&1; then
  wget -q -O "$TMP" "$URL"
else
  echo "Necesito curl o wget"; exit 1
fi

if ! echo "${SHA256}  ${TMP}" | sha256sum -c - >/dev/null 2>&1; then
  echo "ERROR: el hash del binario NO coincide con el que fija este script. No se instala nada."
  exit 1
fi
echo "Hash verificado."

install -m 0755 "$TMP" /usr/local/bin/ltmproto

if [ "$#" -gt 0 ]; then
  exec /usr/local/bin/ltmproto install "$@"
fi
echo
echo "ltmproto instalado. Para instalar todo:  sudo ltmproto install --all"
echo "Para el menú interactivo:               sudo ltmproto menu"
