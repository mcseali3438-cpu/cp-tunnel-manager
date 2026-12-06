// Package mtu: پروب بزرگ‌ترین MSS سالم ریله→خروجی و ثبت فیکس دائمی در rc.local.
// هر مسیر (جفت سرور) خودش را دارد — ابزار برای هر deployment دوباره پروب می‌کند.
package mtu

import (
	"fmt"
	"strings"
	"time"

	"cpm/internal/sshx"
)

// ProbeWithListener روی سرور مقصد listener می‌سازد و از مبدأ MSSهای کاندید را می‌آزماید.
// listener باید توسط caller روی مقصد اجرا شود؛ این تابع از مبدأ ping-data می‌فرستد.
func ProbeAndFix(src sshx.Creds, dstIP, gw string, logf func(string, ...any)) (int, error) {
	candidates := []int{536, 600, 800, 1000, 1200, 1300, 1400, 1450}
	best := 0
	for _, mss := range candidates {
		script := fmt.Sprintf(
			"ip route replace %s/32 via %s dev eth0 advmss %d; "+
				"(timeout 8 nc -l -p 5049 > /dev/null &); sleep 1; "+
				"head -c 200000 /dev/zero | timeout 8 nc -q 1 %s 5049 >/dev/null 2>&1; "+
				"echo probe_rc=$?",
			dstIP, gw, mss, dstIP)
		out, _, err := sshx.Run(src, script, 20*time.Second)
		if err != nil {
			continue
		}
		if strings.Contains(out, "probe_rc=0") {
			best = mss
		} else {
			// اولین شکست بعد از موفقیت = مرز MSS
			if best > 0 {
				break
			}
		}
	}
	if best == 0 {
		best = 536
		logf("هیچ MSS بزرگ‌تری پاس نشد — 536 امن اعمال می‌شود")
	}
	if err := Apply(src, dstIP, gw, best, logf); err != nil {
		return best, err
	}
	return best, nil
}

// Apply فیکس دائمی route+TCPMSS با مقدار MSS مشخص در rc.local می‌نویسد.
func Apply(src sshx.Creds, dstIP, gw string, mss int, logf func(string, ...any)) error {
	route := fmt.Sprintf("ip route replace %s/32 via %s dev eth0 advmss %d", dstIP, gw, mss)
	ipt := fmt.Sprintf("iptables -t mangle -A OUTPUT -d %s -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --set-mss %d", dstIP, mss)
	iptC := fmt.Sprintf("iptables -t mangle -C OUTPUT -d %s -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --set-mss %d 2>/dev/null || true", dstIP, mss)

	script := strings.Join([]string{
		iptC, // حذف duplicate با -D اگر هست
		fmt.Sprintf("iptables -t mangle -D OUTPUT -d %s -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --set-mss 536 2>/dev/null || true", dstIP),
		ipt,
		route,
		// پاکسازی نسخه‌های قبلی در rc.local و افزودن جدید
		fmt.Sprintf("sed -i '/%s/d' /etc/rc.local 2>/dev/null || true", dstIP),
		fmt.Sprintf("grep -q '%s' /etc/rc.local 2>/dev/null || sed -i '1a %s' /etc/rc.local", dstIP, route),
		fmt.Sprintf("grep -q 'TCPMSS --set-mss %d' /etc/rc.local 2>/dev/null || echo '%s' >> /etc/rc.local", mss, ipt),
		"chmod +x /etc/rc.local 2>/dev/null || true",
		"echo applied",
	}, "; ")
	out, code, err := sshx.Run(src, script, 30*time.Second)
	if err != nil || code != 0 || !strings.Contains(out, "applied") {
		return fmt.Errorf("اعمال MSS ناموفق: %s", out)
	}
	logf("MSS=%d روی مسیر به %s اعمال و در rc.local ثبت شد", mss, dstIP)
	return nil
}

// CurrentRoute خروجی ip route get برای دیباگ.
func CurrentRoute(src sshx.Creds, dstIP string) string {
	out, _, _ := sshx.Run(src, "ip route get "+dstIP, 10*time.Second)
	return strings.TrimSpace(out)
}
