// Package cert: صدور/تمدید گواهی روی سرور خروجی با certbot (فقط برای security=tls).
// برای security=reality گواهی لازم نیست — مکانیزم Reality خودش ضد فیلترینگ است.
package cert

import (
	"fmt"
	"time"

	"cpm/internal/sshx"
)

// Issue gواهی standalone برای fqdn روی سرور خروجی می‌گیرد.
func Issue(c sshx.Creds, fqdn string, logf func(string, ...any)) error {
	// certbot هست؟
	out, code, err := sshx.Run(c, "which certbot", 20*time.Second)
	if err != nil || code != 0 || out == "" {
		logf("certbot نصب نیست — نصب از مخزن سرور…")
		_, code, err = sshx.Run(c,
			"(apt-get install -y certbot || yum install -y certbot) >/dev/null 2>&1", 180*time.Second)
		if err != nil || code != 0 {
			return fmt.Errorf("نصب certbot ناموفق")
		}
	}
	// اگر همین fqdn گواهی معتبر دارد، رد شو
	_, code, _ = sshx.Run(c,
		"test -d /etc/letsencrypt/live/"+fqdn, 10*time.Second)
	if code == 0 {
		logf("گواهی %s از قبل هست — رد شد", fqdn)
		return nil
	}
	// پورت 80 باید آزاد باشد؛ standalone
	script := fmt.Sprintf(
		"certbot certonly --standalone -d %s --non-interactive --agree-tos --register-unsafely-without-email 2>&1 | tail -3", fqdn)
	out, code, err = sshx.Run(c, script, 120*time.Second)
	if err != nil || code != 0 {
		return fmt.Errorf("certbot ناموفق: %s", out)
	}
	logf("گواهی %s صادر شد (%s)", fqdn, "/etc/letsencrypt/live/"+fqdn)
	return nil
}

// Paths مسیرهای گواهی برای اینباند tls.
func Paths(fqdn string) (string, string) {
	return "/etc/letsencrypt/live/" + fqdn + "/fullchain.pem",
		"/etc/letsencrypt/live/" + fqdn + "/privkey.pem"
}
