// Package exit: ساخت اینباند vless+xhttp روی سرور خروجی.
// قلب split: فیلد downloadSettings داخل xhttpSettings + share_addr=ریله
// تا لینک‌ساز پنل خودش extra.downloadSettings را داخل لینک یوزر بگذارد.
package exit

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"cpm/internal/model"
	"cpm/internal/panel"
	"cpm/internal/sshx"
)

type BuildOpts struct {
	FQDN        string // de1.domain.com
	Port        int
	Security    string // tls | reality
	CertPath    string
	KeyPath     string
	RelayHost   string // برای share_addr (بدون پورت!)
	Path        string // /s-tunnel
	RealityDest string
	RealityKey  struct {
		Private string
		Public  string
		ShortID string
	}
}

func buildXHTTPSettings(o BuildOpts) map[string]any {
	xs := map[string]any{
		"path":                 o.Path,
		"mode":                 "auto", // سرور هر دو حالت را می‌پذیرد؛ کلاینت با http/1.1 خودش packet-up می‌چیند
		"xPaddingBytes":        "100-1000",
		"scMaxEachPostBytes":   1000000,
		"scMinPostsIntervalMs": 30,
		"scMaxBufferedPosts":   30,
		"scStreamUpServerSecs": "20-80",
	}
	// قلب split — لگ دانلود مستقیم به خود خروجی:
	// mode لگ دانلود auto می‌ماند (آن لگ همیشه stream-down است)
	xs["downloadSettings"] = map[string]any{
		"address":  o.FQDN,
		"port":     o.Port,
		"network":  "xhttp",
		"security": o.Security,
	}
	return xs
}

func buildStream(o BuildOpts) map[string]any {
	xs := buildXHTTPSettings(o)
	st := map[string]any{
		"network":       "xhttp",
		"externalProxy": []any{},
		"xhttpSettings": xs,
		"tcpSettings": map[string]any{
			"acceptProxyProtocol": false,
			"header":              map[string]any{"type": "none"},
		},
	}
	switch o.Security {
	case "tls":
		// alpn فقط http/1.1 در هر دو لگ — باید سمت سرور و کلاینت یکسان باشد
		xs["downloadSettings"].(map[string]any)["tlsSettings"] = map[string]any{
			"serverName": o.FQDN, "fingerprint": "chrome", "alpn": []string{"http/1.1"},
		}
		st["security"] = "tls"
		st["tlsSettings"] = map[string]any{
			"serverName": o.FQDN,
			"alpn":       []string{"http/1.1"},
			"certificates": []map[string]any{{
				"certificateFile": o.CertPath,
				"keyFile":         o.KeyPath,
			}},
			"settings": nil,
		}
	case "reality":
		// لگ دانلود در لینک کلاینت به publicKey نیاز دارد (نه privateKey)
		xs["downloadSettings"].(map[string]any)["realitySettings"] = map[string]any{
			"show":        false,
			"publicKey":   o.RealityKey.Public,
			"serverName":  strings.SplitN(o.RealityDest, ":", 2)[0],
			"shortId":     o.RealityKey.ShortID,
			"fingerprint": "chrome",
			"spiderX":     "/",
		}
		st["security"] = "reality"
		st["realitySettings"] = map[string]any{
			"show":        false,
			"xver":        0,
			"dest":        o.RealityDest,
			"target":      o.RealityDest, // پنل سنایی در فرم از target می‌خواند
			"serverNames": []string{strings.SplitN(o.RealityDest, ":", 2)[0]},
			"privateKey":  o.RealityKey.Private,
			"shortIds":    []string{o.RealityKey.ShortID},
			"settings": map[string]any{
				"publicKey":   o.RealityKey.Public,
				"fingerprint": "chrome",
				"serverName":  strings.SplitN(o.RealityDest, ":", 2)[0],
				"spiderX":     "/",
			},
		}
	}
	return st
}

// Create اینباند را روی پنل خروجی می‌سازد و id برمی‌گرداند.
func Create(c sshx.Creds, exit model.Exit, o BuildOpts, logf func(string, ...any)) (int, error) {
	if o.Security == "reality" {
		priv, pub, err := generateRealityKeys(c, logf)
		if err != nil {
			return 0, err
		}
		o.RealityKey.Private = priv
		o.RealityKey.Public = pub
		// shortId از inventory؛ اگر خالی بود تصادفی ۸ کاراکتری هگز
		o.RealityKey.ShortID = strings.TrimSpace(exit.Reality.ShortID)
		if o.RealityKey.ShortID == "" {
			o.RealityKey.ShortID = randHex(8)
		}
	}
	st := buildStream(o)
	stJSON, _ := json.Marshal(st)

	settings := map[string]any{
		"clients":    []any{},
		"decryption": "none",
		"fallbacks":  []any{},
	}
	sJSON, _ := json.Marshal(settings)

	tag := fmt.Sprintf("in-%d-tcp", o.Port)
	inbound := map[string]any{
		"remark":          "cp-tunnel-" + exit.Name,
		"enable":          true,
		"listen":          "",
		"port":            o.Port,
		"protocol":        "vless",
		"expiryTime":      0,
		"settings":        json.RawMessage(sJSON),
		"streamSettings":  json.RawMessage(stJSON),
		"tag":             tag,
		"sniffing":        map[string]any{"enabled": false},
		"shareAddr":       o.RelayHost, // مهم: بدون پورت!
		"shareAddrStrategy": "custom",
		"excludeFromSub":  false,
	}
	ibJSON, _ := json.Marshal(inbound)

	cl, err := panel.New(exit.PanelURL, exit.PanelUser, exit.PanelPass)
	if err != nil {
		return 0, err
	}
	if err := cl.Login(); err != nil {
		return 0, err
	}
	id, err := cl.AddInbound(string(ibJSON))
	if err != nil {
		return 0, err
	}
	logf("اینباند خروجی ساخته شد: id=%d port=%d security=%s", id, o.Port, o.Security)
	return id, nil
}

// generateRealityKeys با xray خود پنل کلید x25519 می‌سازد.
func generateRealityKeys(c sshx.Creds, logf func(string, ...any)) (string, string, error) {
	script := `X=$(ls /usr/local/x-ui/bin/xray* /usr/local/x-ui/bin/xray-linux-* 2>/dev/null | head -1); [ -z "$X" ] && X=xray; $X x25519 2>/dev/null`
	out, code, err := sshx.Run(c, script, 30*time.Second)
	if err != nil || code != 0 {
		return "", "", fmt.Errorf("xray x25519: %s", out)
	}
	var priv, pub string
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSpace(ln)
		switch {
		case strings.HasPrefix(ln, "PrivateKey:"):
			priv = strings.TrimSpace(strings.TrimPrefix(ln, "PrivateKey:"))
		case strings.HasPrefix(ln, "Private key:"):
			priv = strings.TrimSpace(strings.TrimPrefix(ln, "Private key:"))
		case strings.HasPrefix(ln, "Password (PublicKey):"):
			pub = strings.TrimSpace(strings.TrimPrefix(ln, "Password (PublicKey):"))
		case strings.HasPrefix(ln, "Public key:"):
			pub = strings.TrimSpace(strings.TrimPrefix(ln, "Public key:"))
		}
	}
	if priv == "" || pub == "" {
		return "", "", fmt.Errorf("کلید reality قابل استخراج نبود: %s", out)
	}
	return strings.TrimSpace(priv), strings.TrimSpace(pub), nil
}

// randHex رشته هگز تصادفی برای shortId می‌سازد.
func randHex(n int) string {
	const hx = "0123456789abcdef"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "a1b2c3d4"[:n]
	}
	for i := range b {
		b[i] = hx[int(b[i])%16]
	}
	return string(b)
}
