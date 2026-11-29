#!/usr/bin/env python3
"""Firma y publica un release de ltmproto en el host estático.
Uso: publish_release.py <binario> <versión>
La llave privada se lee de /root/.ltmproto-sign.key (solo en esta máquina; NO va al repositorio)."""
import sys, hashlib, json, base64, shutil, os
from cryptography.hazmat.primitives.asymmetric import ed25519

binpath, version = sys.argv[1], sys.argv[2]
data = open(binpath, "rb").read()
sha = hashlib.sha256(data).hexdigest()
key = ed25519.Ed25519PrivateKey.from_private_bytes(open("/root/.ltmproto-sign.key", "rb").read())
msg = ("ltmproto-release-v1\n" + version + "\n" + sha).encode()   # igual que releaseMessage() en update_cmd.go
sig = base64.b64encode(key.sign(msg)).decode()
dest = "/var/www/ltm-pypi/proto/ltmproto"
os.makedirs(dest, exist_ok=True)
fname = f"ltmproto-{version}-linux-amd64"
shutil.copy(binpath, f"{dest}/{fname}")
os.chmod(f"{dest}/{fname}", 0o644)
json.dump({"version": version, "sha256": sha, "sig": sig, "file": fname}, open(f"{dest}/latest.json", "w"), indent=2)
os.chmod(f"{dest}/latest.json", 0o644)
print("publicado", fname, sha)

# install.sh del repositorio: lleva fijados versión y hash, así quien lo descarga de GitHub verifica el binario
# contra lo que está en el repo, no contra lo que diga el hosting.
repo = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
tpl = open(os.path.join(repo, "tools", "install.sh.tpl")).read()
open(os.path.join(repo, "install.sh"), "w").write(tpl.replace("@VERSION@", version).replace("@SHA256@", sha))
os.chmod(os.path.join(repo, "install.sh"), 0o755)
print("install.sh actualizado")
