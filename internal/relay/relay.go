// Package relay: تخصیص پورت آزاد روی پنل ایران + ساخت inbound tunnel به سمت خروجی.
package relay

import (
	"fmt"

	"cpm/internal/model"
	"cpm/internal/panel"
)

// AllocatePort اولین پورت آزاد در بازه ریله را پیدا می‌کند.
func AllocatePort(r model.Relay, preferred int) (int, error) {
	cl, err := panel.New(r.PanelURL, r.PanelUser, r.PanelPass)
	if err != nil {
		return 0, err
	}
	if err := cl.Login(); err != nil {
		return 0, err
	}
	// اگر preferred آزاد بود همان؛ وگرنه از PortStart تا PortEnd
	if preferred > 0 {
		used, err := cl.PortUsed(preferred)
		if err == nil && !used {
			return preferred, nil
		}
	}
	for p := r.PortStart; p <= r.PortEnd; p++ {
		used, err := cl.PortUsed(p)
		if err != nil {
			return 0, err
		}
		if !used {
			return p, nil
		}
	}
	return 0, fmt.Errorf("بازه پورت ریله پر است (%d-%d)", r.PortStart, r.PortEnd)
}

// CreateTunnelInbound inbound تانل L4 روی پنل ایران می‌سازد: پورت → خروجی.
func CreateTunnelInbound(r model.Relay, port int, exitHost string, exitPort int, name string, logf func(string, ...any)) (int, error) {
	inbound := map[string]any{
		"remark":   "cp-pipe-" + name,
		"enable":   true,
		"listen":   "",
		"port":     port,
		"protocol": "tunnel",
		"expiryTime": 0,
		"settings": map[string]any{
			"rewriteAddress": exitHost,
			"rewritePort":    exitPort,
			"portMap":        map[string]any{},
			"allowedNetwork": "tcp",
			"followRedirect": false,
		},
		"streamSettings": map[string]any{
			"network":     "tcp",
			"security":    "none",
			"tcpSettings": map[string]any{"acceptProxyProtocol": false, "header": map[string]any{"type": "none"}},
			"externalProxy": []any{},
		},
		"tag":           fmt.Sprintf("in-%d-tcp", port),
		"sniffing":      map[string]any{"enabled": false},
		"excludeFromSub": true,
	}
	b, _ := jsonMarshal(inbound)

	cl, err := panel.New(r.PanelURL, r.PanelUser, r.PanelPass)
	if err != nil {
		return 0, err
	}
	if err := cl.Login(); err != nil {
		return 0, err
	}
	id, err := cl.AddInbound(b)
	if err != nil {
		return 0, err
	}
	logf("اینباند ریله ساخته شد: id=%d پورت %d → %s:%d", id, port, exitHost, exitPort)
	return id, nil
}
