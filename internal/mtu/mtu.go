// Package mtu: پروب بزرگ‌ترین MSS سالم مسیر ریله→خروجی و ثبت فیکس دائمی.
//
// چرا لازم است: در بعضی مسیرهای بین‌المللی بسته‌های بزرگ TCP بی‌صدا دور ریخته می‌شوند
// و ICMP «fragmentation needed» فیلتر است، پس PMTUD کار نمی‌کند: اتصال با SYN باز
// می‌شود ولی داده رد نمی‌شود («سیاه‌چاله MTU»).
//
// روش: یک sink موقت روی سرور مقصد بالا می‌آید، از مبدأ با advmss های نزولی
// (۱۴۵۰ تا ۵۳۶) بسته فرستاده می‌شود و کامل رسیدن ۳۰۰KB ملاک قبولی است.
// بزرگ‌ترین مقدار قبول‌شده اعمال و دائمی می‌شود.
package mtu

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"cpm/internal/sshx"
)

const (
	probePort = 5049
	probeSize = 300000
	sinkLog   = "/tmp/cpm_probe.log"
)

// candidates از بزرگ به کوچک: اولین موفق، بهترین است.
// سقف عمداً 1200 است: در مسیرهای سیاه‌چاله MTU مقادیر بالاتر در بعضی ساعات کار می‌کنند
// و در بعضی ساعات می‌میرند؛ 1200 در همه ساعات تست‌شده سالم مانده است.
var candidates = []int{1200, 1000, 800, 600, 536}

const sinkScript = `import socket
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("0.0.0.0", 5049))
s.listen(64)
while True:
    c, _ = s.accept()
    n = 0
    c.settimeout(10)
    try:
        while True:
            d = c.recv(65536)
            if not d:
                break
            n += len(d)
    except Exception:
        pass
    with open("/tmp/cpm_probe.log", "a") as f:
        f.write("%d\n" % n)
    c.close()
`

// ProbeAndFix مرز MSS مسیر را پیدا و روی مبدأ دائمی می‌کند.
// src = سرور ریله، dst = سرور خروجی، dstIP = IP خروجی، gw = default gateway ریله.
func ProbeAndFix(src, dst sshx.Creds, dstIP, gw string, logf func(string, ...any)) (int, error) {
	stop, err := startSink(dst, logf)
	if err != nil {
		return 0, err
	}
	defer stop()

	best := 0
	for _, mss := range candidates {
		got := probes(src, dst, dstIP, gw, mss)
		ok := got >= probeSize
		if ok {
			// تأیید دوم: یک بار دیگر کامل باید برسد (پایداری، نه سرعت)
			if probes(src, dst, dstIP, gw, mss) < probeSize {
				ok = false
			}
		}
		status := "✗"
		if ok {
			status = "✓"
		}
		logf("MSS %d → %d بایت از %d %s", mss, got, probeSize, status)
		if ok {
			best = mss
			break
		}
	}
	if best == 0 {
		best = 536
		logf("هیچ مقداری کامل نرسید — 536 (محافظه‌کارانه) اعمال می‌شود")
	}
	if err := Apply(src, dstIP, gw, best, logf); err != nil {
		return best, err
	}
	return best, nil
}

// probes یک دور کامل با اندازه پیش‌فرض.
func probes(src, dst sshx.Creds, dstIP, gw string, mss int) int {
	return probesN(src, dst, dstIP, gw, mss, probeSize)
}

// probesN یک دور کامل: route را ست می‌کند، n بایت می‌فرستد، تعداد بایت رسیده را می‌خواند.
func probesN(src, dst sshx.Creds, dstIP, gw string, mss, n int) int {
	script := fmt.Sprintf(
		"ip route replace %s/32 via %s dev eth0 advmss %d >/dev/null 2>&1; "+
			"head -c %d /dev/zero | timeout 60 nc -q 1 %s %d >/dev/null 2>&1; echo sent",
		dstIP, gw, mss, n, dstIP, probePort)
	_, _, _ = sshx.Run(src, script, 75*time.Second)
	time.Sleep(1500 * time.Millisecond)

	out, _, err := sshx.Run(dst, "tail -1 "+sinkLog+" 2>/dev/null", 15*time.Second)
	if err != nil {
		return 0
	}
	got := 0
	fmt.Sscanf(strings.TrimSpace(out), "%d", &got)
	return got
}

func startSink(dst sshx.Creds, logf func(string, ...any)) (func(), error) {
	b64 := base64.StdEncoding.EncodeToString([]byte(sinkScript))
	write := "echo " + b64 + " | base64 -d > /tmp/cpm_sink.py"
	start := fmt.Sprintf(
		"systemctl stop cpm-sink2 >/dev/null 2>&1; "+
			"for p in $(ss -tlnp 2>/dev/null | grep ':%d ' | grep -o 'pid=[0-9]*' | cut -d= -f2); do kill -9 $p 2>/dev/null; done; "+
			"rm -f %s; systemd-run --unit=cpm-sink2 --collect python3 /tmp/cpm_sink.py >/dev/null 2>&1; "+
			"sleep 2; ss -tln 2>/dev/null | grep -c ':%d' || true", probePort, sinkLog, probePort)
	out, code, err := sshx.Run(dst, write+"\n"+start, 45*time.Second)
	if err != nil || code != 0 {
		return nil, fmt.Errorf("راه‌اندازی sink روی مقصد: %s", out)
	}
	// آخرین خطی که عدد است = تعداد listener
	count := "0"
	for _, ln := range strings.Split(strings.TrimSpace(out), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "1" {
			count = ln
		}
	}
	if count != "1" {
		return nil, fmt.Errorf("sink روی مقصد بالا نیامد (خروجی=%q)", strings.TrimSpace(out))
	}
	logf("sink موقت روی مقصد: پورت %d", probePort)
	stop := func() {
		_, _, _ = sshx.Run(dst, "systemctl stop cpm-sink2 >/dev/null 2>&1; for p in $(ss -tlnp 2>/dev/null | grep ':5049 ' | grep -o 'pid=[0-9]*' | cut -d= -f2); do kill -9 $p 2>/dev/null; done; rm -f /tmp/cpm_sink.py "+sinkLog, 20*time.Second)
	}
	return stop, nil
}

// Apply فیکس دائمی: route advmss + iptables TCPMSS، هم systemd unit و هم rc.local.
func Apply(src sshx.Creds, dstIP, gw string, mss int, logf func(string, ...any)) error {
	route := fmt.Sprintf("ip route replace %s/32 via %s dev eth0 advmss %d", dstIP, gw, mss)
	ipt := fmt.Sprintf("iptables -t mangle -A OUTPUT -d %s -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --set-mss %d", dstIP, mss)

	var del []string
	for _, v := range candidates {
		del = append(del, fmt.Sprintf(
			"iptables -t mangle -D OUTPUT -d %s -p tcp --tcp-flags SYN,RST SYN -j TCPMSS --set-mss %d 2>/dev/null",
			dstIP, v))
	}

	unitName := "cpm-mtu-" + strings.ReplaceAll(dstIP, ".", "-")
	unit := "[Unit]\nDescription=cp-tunnel path MSS fix (" + dstIP + ")\n" +
		"After=network-online.target\nWants=network-online.target\n\n" +
		"[Service]\nType=oneshot\nRemainAfterExit=yes\n" +
		"ExecStart=/bin/sh -c '" + route + "; " + ipt + "'\n\n" +
		"[Install]\nWantedBy=multi-user.target\n"

	script := strings.Join([]string{
		strings.Join(del, "; "),
		ipt,
		route,
		"mkdir -p /etc/systemd/system",
		"cat > /etc/systemd/system/" + unitName + ".service <<'UNITEOF'\n" + unit + "UNITEOF",
		"systemctl daemon-reload >/dev/null 2>&1 || true",
		"systemctl enable " + unitName + ".service >/dev/null 2>&1 || true",
		"sed -i '/" + strings.ReplaceAll(dstIP, ".", `\.`) + "/d' /etc/rc.local 2>/dev/null || true",
		"if [ -f /etc/rc.local ]; then sed -i '2i " + route + "' /etc/rc.local 2>/dev/null; echo '" + ipt + "' >> /etc/rc.local; fi",
		"chmod +x /etc/rc.local 2>/dev/null || true",
		"ip route get " + dstIP + " | head -1",
		"iptables -t mangle -L OUTPUT -n | grep TCPMSS | head -3",
		"systemctl is-enabled " + unitName + ".service 2>/dev/null",
		"echo applied",
	}, "\n")

	out, code, err := sshx.Run(src, script, 60*time.Second)
	if err != nil || code != 0 || !strings.Contains(out, "applied") {
		return fmt.Errorf("اعمال MSS ناموفق: %s", out)
	}
	logf("MSS=%d اعمال و دائمی شد (unit: %s + rc.local)", mss, unitName)
	return nil
}

// CurrentRoute خروجی ip route get برای دیباگ.
func CurrentRoute(src sshx.Creds, dstIP string) string {
	out, _, _ := sshx.Run(src, "ip route get "+dstIP, 10*time.Second)
	return strings.TrimSpace(out)
}
