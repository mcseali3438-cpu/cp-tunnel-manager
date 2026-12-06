// cp-tunnel-manager — ابزار تعاملی پیاده‌سازی تانل split روی پنل سنایی
// هیچ سروری داخل کد نیست: همه‌چیز از inventory.json خوانده می‌شود.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"cpm/internal/cert"
	"cpm/internal/dns"
	"cpm/internal/exit"
	"cpm/internal/model"
	"cpm/internal/mtu"
	"cpm/internal/panel"
	"cpm/internal/relay"
	"cpm/internal/sshx"
	"cpm/internal/verify"
)

var (
	invPath = flag.String("c", "inventory.json", "مسیر فایل inventory")
	stPath  = flag.String("state", "cpm-state.json", "مسیر فایل state")
	logf    = func(f string, a ...any) { fmt.Printf("  • "+f+"\n", a...) }
	failf   = func(f string, a ...any) { fmt.Printf("  ✗ "+f+"\n", a...) }
)

func main() {
	flag.Parse()
	args := flag.Args() // همه‌چیز بعد از فلگ‌ها
	fmt.Println("cp-tunnel-manager — تانل split روی پنل سنایی (Iran relay × N exits)")

	cmd := "menu"
	if len(args) > 0 {
		cmd = args[0]
	}

	inv, err := model.LoadInventory(*invPath)
	if err != nil {
		fmt.Println(err)
		fmt.Println("راهنما: cpm init برای ساخت inventory نمونه")
		if cmd == "init" {
			writeExample()
		}
		return
	}
	st, err := model.LoadState(*stPath)
	if err != nil {
		fmt.Println(err)
		return
	}

	switch cmd {
	case "init":
		writeExample()
	case "exits":
		listExits(inv, st)
	case "verify":
		verifyAll(inv, st)
	case "mtu":
		mtuCmd(inv)
	case "add":
		// cpm add <exit-name>
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		addExit(inv, st, name)
	case "doctor":
		doctor(inv, st)
	default:
		menu(inv, st)
	}
}

func menu(inv *model.Inventory, st *model.RuntimeState) {
	r := bufio.NewReader(os.Stdin)
	for {
		fmt.Println("\n1) افزودن خروجی جدید   2) تأیید deployment   3) پروب/فیکس MTU   4) فهرست خروجی‌ها   5) خروج")
		fmt.Print("انتخاب: ")
		ln, _ := r.ReadString('\n')
		switch strings.TrimSpace(ln) {
		case "1":
			fmt.Print("نام خروجی (از inventory، مثلا " + firstExitName(inv) + "): ")
			name, _ := r.ReadString('\n')
			addExit(inv, st, strings.TrimSpace(name))
		case "2":
			verifyAll(inv, st)
		case "3":
			mtuCmd(inv)
		case "4":
			listExits(inv, st)
		case "5":
			return
		}
	}
}

func firstExitName(inv *model.Inventory) string {
	if len(inv.Exits) > 0 {
		return inv.Exits[0].Name
	}
	return ""
}

func pickRelay(inv *model.Inventory, exit model.Exit) model.Relay {
	// اگر inventory فقط یک ریله دارد همان؛ وگرنه exit.RelayName؟ ساده: relay اول
	// (چند ریله: فیلد RelayName به Exit اضافه می‌شود — فعلاً اولین)
	_ = exit
	return inv.Relays[0]
}

func addExit(inv *model.Inventory, st *model.RuntimeState, name string) {
	var ex *model.Exit
	for i := range inv.Exits {
		if inv.Exits[i].Name == name {
			ex = &inv.Exits[i]
			break
		}
	}
	if ex == nil {
		failf("خروجی %q در inventory نیست", name)
		return
	}
	rel := pickRelay(inv, *ex)
	fqdn := ex.SubDomain + "." + inv.Domain
	relCreds := sshx.Creds{Host: rel.Host, User: rel.SSHUser, Pass: rel.SSHPass, Key: rel.SSHKey}
	exCreds := sshx.Creds{Host: ex.Host, User: ex.SSHUser, Pass: ex.SSHPass, Key: ex.SSHKey}

	fmt.Printf("== افزودن خروجی %s (%s) از طریق ریله %s ==\n", ex.Name, fqdn, rel.Host)

	// ۱) DNS
	fmt.Println("[۱/۷] DNS")
	if err := dns.EnsureA(inv.DNS.Provider, inv.DNS.Token, inv.DNS.ZoneHint, fqdn, ex.Host, logf); err != nil {
		failf("%v", err)
		return
	}

	// ۲) گواهی (فقط tls)
	certPath, keyPath := "", ""
	if ex.Security == "tls" {
		fmt.Println("[۲/۷] گواهی SSL خودکار")
		if err := cert.Issue(exCreds, fqdn, logf); err != nil {
			failf("%v", err)
			return
		}
		certPath, keyPath = cert.Paths(fqdn)
	} else {
		fmt.Println("[۲/۷] security=reality — گواهی لازم نیست")
	}

	// ۳) پورت آزاد روی ریله
	fmt.Println("[۳/۷] تخصیص پورت روی ریله")
	port, err := relay.AllocatePort(rel, ex.Port)
	if err != nil {
		failf("%v", err)
		return
	}
	if port != ex.Port {
		logf("پورت درخواستی %d اشغال بود — %d تخصیص یافت", ex.Port, port)
	}

	// ۴) اینباند خروجی
	fmt.Println("[۴/۷] اینباند xhttp روی خروجی")
	id, err := exit.Create(exCreds, *ex, exit.BuildOpts{
		FQDN: fqdn, Port: port, Security: ex.Security,
		CertPath: certPath, KeyPath: keyPath,
		RelayHost: rel.Host, Path: "/s-tunnel",
		RealityDest: ex.Reality.Dest,
	}, logf)
	if err != nil {
		failf("%v", err)
		return
	}

	// ۵) اینباند ریله
	fmt.Println("[۵/۷] inbound tunnel روی ریله")
	rid, err := relay.CreateTunnelInbound(rel, port, ex.Host, port, ex.Name, logf)
	if err != nil {
		failf("%v", err)
		return
	}

	// ۶) MTU
	fmt.Println("[۶/۷] پروب و فیکس MTU مسیر ریله→خروجی")
	gw := firstWord(sshRun(relCreds, "ip route show default"))
	if _, err := mtu.ProbeAndFix(relCreds, exCreds, ex.Host, gw, logf); err != nil {
		failf("%v", err)
	}

	// ۷) تأیید
	fmt.Println("[۷/۷] تأیید نهایی")
	results := verify.Run(rel, *ex, fqdn, port)
	for _, r := range results {
		if r.OK {
			logf("✓ %s (%s)", r.Name, r.Detail)
		} else {
			failf("%s (%s)", r.Name, r.Detail)
		}
	}

	st.Exits[ex.Name] = model.ExitState{
		ExitName: ex.Name, SubFQDN: fqdn, RelayName: rel.Host,
		RelayPort: port, ExitPort: port, ExitInbound: id, RelayInbound: rid, Security: ex.Security,
	}
	_ = st.Save(*stPath)

	fmt.Printf("\n✔ تمام شد. حالا در پنل «خروجی» برای یوزرها client اضافه کن —\n")
	fmt.Printf("  لینک ساب خودِ پنل split را کامل می‌دهد (share_addr=%s + downloadSettings=%s:%d)\n", rel.Host, fqdn, port)
	fmt.Printf("  یوزر هیچ تنظیمی لازم ندارد: فقط ساب را آپدیت کند.\n")
}

func verifyAll(inv *model.Inventory, st *model.RuntimeState) {
	for name, es := range st.Exits {
		var ex *model.Exit
		var rel model.Relay
		for i := range inv.Exits {
			if inv.Exits[i].Name == name {
				ex = &inv.Exits[i]
			}
		}
		for i := range inv.Relays {
			if inv.Relays[i].Host == es.RelayName {
				rel = inv.Relays[i]
			}
		}
		if ex == nil {
			continue
		}
		fmt.Printf("== %s (%s) ==\n", name, es.SubFQDN)
		for _, r := range verify.Run(rel, *ex, es.SubFQDN, es.RelayPort) {
			if r.OK {
				logf("✓ %s", r.Name)
			} else {
				failf("%s — %s", r.Name, r.Detail)
			}
		}
	}
}

func mtuCmd(inv *model.Inventory) {
	for _, rel := range inv.Relays {
		for _, ex := range inv.Exits {
			relCreds := sshx.Creds{Host: rel.Host, User: rel.SSHUser, Pass: rel.SSHPass, Key: rel.SSHKey}
			exCreds := sshx.Creds{Host: ex.Host, User: ex.SSHUser, Pass: ex.SSHPass, Key: ex.SSHKey}
			gw := firstWord(sshRun(relCreds, "ip route show default"))
			best, err := mtu.ProbeAndFix(relCreds, exCreds, ex.Host, gw, logf)
			if err != nil {
				failf("%v", err)
				continue
			}
			logf("ریله %s → خروجی %s: MSS=%d", rel.Host, ex.Host, best)
		}
	}
}

func listExits(inv *model.Inventory, st *model.RuntimeState) {
	for name, es := range st.Exits {
		logf("%s: %s | relay %s:%d | exit :%d | security=%s",
			name, es.SubFQDN, es.RelayName, es.RelayPort, es.ExitPort, es.Security)
	}
	for _, ex := range inv.Exits {
		if _, ok := st.Exits[ex.Name]; !ok {
			logf("%s: هنوز deploy نشده (cpm add %s)", ex.Name, ex.Name)
		}
	}
}

// doctor بررسی فقط‌خواندنی کل محیط: دسترسی پنل‌ها، DNS و دو لگ TLS.
func doctor(inv *model.Inventory, st *model.RuntimeState) {
	fmt.Println("== doctor (فقط‌خواندنی) ==")
	for _, rel := range inv.Relays {
		cl, err := panel.New(rel.PanelURL, rel.PanelUser, rel.PanelPass)
		if err != nil {
			failf("ریله %s: %v", rel.Host, err)
			continue
		}
		if err := cl.Login(); err != nil {
			failf("ریله %s login: %v", rel.Host, err)
			continue
		}
		list, err := cl.ListInbounds()
		if err != nil {
			failf("ریله %s list: %v", rel.Host, err)
			continue
		}
		logf("ریله %s: login OK، %d اینباند", rel.Host, len(list))
		for _, in := range list {
			logf("   id=%d port=%d %s %q", in.ID, in.Port, in.Protocol, in.Remark)
		}
	}
	for _, ex := range inv.Exits {
		cl, err := panel.New(ex.PanelURL, ex.PanelUser, ex.PanelPass)
		if err != nil {
			failf("خروجی %s: %v", ex.Host, err)
			continue
		}
		if err := cl.Login(); err != nil {
			failf("خروجی %s login: %v", ex.Host, err)
			continue
		}
		list, err := cl.ListInbounds()
		if err != nil {
			failf("خروجی %s list: %v", ex.Host, err)
			continue
		}
		logf("خروجی %s: login OK، %d اینباند", ex.Host, len(list))
		for _, in := range list {
			if in.Remark != "" && (in.Port == ex.Port) {
				logf("   id=%d port=%d %s %q", in.ID, in.Port, in.Protocol, in.Remark)
			}
		}
	}
	// لگ‌ها از روی state
	for name, es := range st.Exits {
		var ex *model.Exit
		var rel model.Relay
		for i := range inv.Exits {
			if inv.Exits[i].Name == name {
				ex = &inv.Exits[i]
			}
		}
		for i := range inv.Relays {
			if inv.Relays[i].Host == es.RelayName {
				rel = inv.Relays[i]
			}
		}
		if ex == nil {
			continue
		}
		for _, r := range verify.Run(rel, *ex, es.SubFQDN, es.RelayPort) {
			if r.OK {
				logf("✓ %s", r.Name)
			} else {
				failf("%s — %s", r.Name, r.Detail)
			}
		}
	}
}

func sshRun(c sshx.Creds, script string) string {	out, _, _ := sshx.Run(c, script, 20*time.Second)
	return strings.TrimSpace(out)
}

func firstWord(s string) string {
	f := strings.Fields(s)
	if len(f) >= 3 {
		return f[2]
	}
	return ""
}

func writeExample() {
	ex := model.Inventory{
		Domain: "example.com",
		DNS:    model.DNSConf{Provider: "manual"},
		Relays: []model.Relay{{
			Name: "iran1", Host: "IR_SERVER_IP",
			SSHUser: "root", SSHPass: "IR_SSH_PASSWORD",
			PanelURL:  "https://IR_SERVER_IP:809/PANEL_SECRET_PATH/",
			PanelUser: "IR_PANEL_USER", PanelPass: "IR_PANEL_PASS",
			PortStart: 5040, PortEnd: 5060,
		}},
		Exits: []model.Exit{{
			Name: "de1", Host: "EX_SERVER_IP",
			SSHUser: "root", SSHPass: "EX_SSH_PASSWORD",
			PanelURL:  "https://EX_SERVER_IP:5070/PANEL_SECRET_PATH/",
			PanelUser: "EX_PANEL_USER", PanelPass: "EX_PANEL_PASS",
			SubDomain: "de1", Port: 5040,
			Security: "tls", // یا "reality" (مقاوم به فیلترینگ، بدون گواهی) + Reality.Dest
		}},
	}
	b, _ := json.MarshalIndent(ex, "", "  ")
	_ = os.WriteFile("inventory.example.json", b, 0600)
	fmt.Println("inventory.example.json ساخته شد — کپی کن به inventory.json و مقدارها را بگذار.")
}
