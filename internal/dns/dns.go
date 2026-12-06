// Package dns: ساخت رکورد A برای زیردامنه هر خروجی.
// provider=none : فرض بر وجود رکورد (فقط resolve چک می‌شود)
// provider=manual : دستور دقیق چاپ می‌شود
// provider=cloudflare : با API token خودکار
package dns

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// EnsureA مطمئن می‌شود fqdn به ip اشاره می‌کند و نتیجه را گزارش می‌کند.
func EnsureA(provider, token, zoneHint, fqdn, ip string, logf func(string, ...any)) error {
	switch provider {
	case "none":
		return checkResolve(fqdn, ip)
	case "manual":
		logf("DNS دستی: یک رکورد A برای %s → %s بساز، بعد دوباره اجرا کن", fqdn, ip)
		return checkResolve(fqdn, ip)
	case "cloudflare":
		tok := token
		if tok == "" {
			return fmt.Errorf("برای cloudflare توکن لازم است (dns.token یا env CLOUDFLARE_API_TOKEN)")
		}
		return cloudflareA(tok, zoneHint, fqdn, ip, logf)
	default:
		return fmt.Errorf("dns provider نامعتبر: %s", provider)
	}
}

func checkResolve(fqdn, ip string) error {
	addrs, err := net.LookupHost(fqdn)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", fqdn, err)
	}
	for _, a := range addrs {
		if a == ip {
			return nil
		}
	}
	return fmt.Errorf("%s به %s اشاره نمی‌کند (الان: %v)", fqdn, ip, addrs)
}

func cfAPI(method, path, token string, body any) (map[string]any, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, "https://api.cloudflare.com/client/v4"+path, rd)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	cl := &http.Client{Timeout: 30 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func cloudflareA(token, zoneHint, fqdn, ip string, logf func(string, ...any)) error {
	zone := fqdn
	// ساده: zone را از zoneHint یا دو لیبل آخر بگیر
	if zoneHint != "" {
		zone = zoneHint
	}
	m, err := cfAPI("GET", "/zones?name="+strings.TrimSpace(zone), token, nil)
	if err != nil {
		return err
	}
	zs, _ := m["result"].([]any)
	if len(zs) == 0 {
		return fmt.Errorf("zone %s در cloudflare پیدا نشد", zone)
	}
	zid, _ := zs[0].(map[string]any)["id"].(string)

	// اگر رکورد هست، آپدیت؛ وگرنه بساز
	m, err = cfAPI("GET", "/zones/"+zid+"/dns_records?type=A&name="+fqdn, token, nil)
	if err != nil {
		return err
	}
	recs, _ := m["result"].([]any)
	body := map[string]any{"type": "A", "name": fqdn, "content": ip, "ttl": 120, "proxied": false}
	if len(recs) > 0 {
		rid, _ := recs[0].(map[string]any)["id"].(string)
		if _, err := cfAPI("PUT", "/zones/"+zid+"/dns_records/"+rid, token, body); err != nil {
			return err
		}
		logf("DNS: رکورد %s آپدیت شد → %s", fqdn, ip)
	} else {
		if _, err := cfAPI("POST", "/zones/"+zid+"/dns_records", token, body); err != nil {
			return err
		}
		logf("DNS: رکورد %s ساخته شد → %s", fqdn, ip)
	}
	// پropaگیشن کوتاه
	for i := 0; i < 10; i++ {
		if err := checkResolve(fqdn, ip); err == nil {
			return nil
		}
		time.Sleep(3 * time.Second)
	}
	return checkResolve(fqdn, ip)
}
