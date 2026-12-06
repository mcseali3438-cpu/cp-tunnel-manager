// Package verify: تأیید سلامت deployment — هر دو لگ، دو مسیر متفاوت.
package verify

import (
	"crypto/tls"
	"fmt"
	"net"
	"time"

	"cpm/internal/model"
)

type Result struct {
	Name  string
	OK    bool
	Detail string
}

// Run همه چک‌های یک جفت ریله/خروجی را انجام می‌دهد.
func Run(relay model.Relay, exit model.Exit, subFQDN string, relayPort int) []Result {
	var rs []Result
	res := func(name string, ok bool, detail string) {
		rs = append(rs, Result{name, ok, detail})
	}

	// ۱) DNS
	ips, err := net.LookupHost(subFQDN)
	res("DNS "+subFQDN, err == nil && contains(ips, exit.Host), fmt.Sprintf("%v", ips))

	// ۲) لگ دانلود مستقیم: TLS به خروجی روی پورت خودش
	res("دانلود مستقیم (TLS "+subFQDN+")", tlsReach(subFQDN, exit.Port),
		fmt.Sprintf("%s:%d", subFQDN, exit.Port))

	// ۳) لگ آپلود: TLS به دامنه خروجی ولی روی پورت ریله (resolve دستی به IP ریله)
	res("آپلود از ریله", tlsReachVia(subFQDN, relay.Host, relayPort),
		fmt.Sprintf("%s:%d → %s", subFQDN, relayPort, relay.Host))

	// ۴) مقایسه: دو مسیر باید هر دو بالا باشند
	both := tlsReach(subFQDN, exit.Port) && tlsReachVia(subFQDN, relay.Host, relayPort)
	res("SPLIT فعال (هر دو لگ)", both, "دانلود=مستقیم، آپلود=از ایران")
	return rs
}

func contains(a []string, x string) bool {
	for _, s := range a {
		if s == x {
			return true
		}
	}
	return false
}

// tlsReach هندشیک TLS واقعی (بدون ارسال داده) به fqdn:port.
func tlsReach(fqdn string, port int) bool {
	d := &net.Dialer{Timeout: 8 * time.Second}
	conn, err := tls.DialWithDialer(d, "tcp", fmt.Sprintf("%s:%d", fqdn, port), &tls.Config{
		ServerName: fqdn, InsecureSkipVerify: true, NextProtos: []string{"h2"},
	})
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// tlsReachVia همان TLS ولی resolve دستی fqdn به relayIP (شبیه‌سازی لگ آپلود).
func tlsReachVia(fqdn, relayIP string, port int) bool {
	d := &net.Dialer{Timeout: 8 * time.Second}
	conn, err := tls.DialWithDialer(d, "tcp", fmt.Sprintf("%s:%d", relayIP, port), &tls.Config{
		ServerName: fqdn, InsecureSkipVerify: true, NextProtos: []string{"h2"},
	})
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
