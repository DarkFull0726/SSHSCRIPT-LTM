package install

// Binarios ya probados en producción de LTM Free (ltmssh.darkzfull.cloud), republicados con el mismo
// hash exacto que tenían ahí (ver /opt/ltmfree/provision/assets/MANIFEST.sha256 en Servidor 4). No son
// descargas nuevas sin probar: son justo lo que ya corre hoy atendiendo usuarios reales.
const assetsBase = "https://ltmia.darkzfull.cloud/proto/"

var assetHash = map[string]string{
	"xray":          "8255dd939c34cf966cc91517b6324dd3c8d0bcf49ffac8beca049a38c46845ed",
	"zivpn":         "df6658c195882ff2f6cefb44050e8cb2c238ceb2b6e3fbefb931698f4f0519cb",
	"badvpn-udpgw":  "30ead48984d3c197ce9851b74cc74e4108840ffebcc46c822f3fc4c56bf19aa5",
	"dnstt-server":  "e3d64f6cf22a9ed363116ca7ace505773a0ab145c7cc5b0b7238e9b8a9c5bb50",
	"bhttpx-server": "25bdba74afa38e34ab22fc6503ae7968942ef11d58259b171dbc2a153158354c",
	"hcr-server":    "e73ad573ca6fb96981b81c0e1d383dadd11519c63b8bb49397f6655ea2de8368",
	"ltm-hcrmux":    "28695f5fdfec7ace688c741edd55a841aac01417e791ba9ffe95b4af20e47187",
}

func fetchAsset(name, destPath string, perm uint32) error {
	h, ok := assetHash[name]
	if !ok {
		panic("asset sin hash fijado: " + name)
	}
	return DownloadVerified(assetsBase+name, destPath, h, fileMode(perm))
}
