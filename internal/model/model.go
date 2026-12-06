// Package model: همه موجودیت‌ها — هیچ IP یا رمزی در کد نیست، فقط از inventory خوانده می‌شود.
package model

import (
	"encoding/json"
	"fmt"
	"os"
)

// Inventory فایل پیکربندی اصلی — سرورها هر وقت خواستی عوض می‌شوند.
type Inventory struct {
	Domain string  `json:"domain"` // دامنه اصلی (مثلاً example.com) — زیردامنه هر خروجی زیرش ساخته می‌شود
	DNS    DNSConf `json:"dns"`
	Relays []Relay `json:"relays"`
	Exits  []Exit  `json:"exits"`
}

type DNSConf struct {
	Provider string `json:"provider"` // "manual" | "cloudflare" | "none"(رکورد از قبل هست)
	Token    string `json:"token"`    // برای cloudflare (یا env: CLOUDFLARE_API_TOKEN)
	ZoneHint string `json:"zone_hint,omitempty"`
}

// Relay سرور ایران — پنل سنایی روی آن tunnel inbound می‌سازد.
type Relay struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	SSHUser  string `json:"ssh_user"`
	SSHPass  string `json:"ssh_pass,omitempty"`
	SSHKey   string `json:"ssh_key,omitempty"` // اگر key داده شود از key استفاده می‌شود
	PanelURL string `json:"panel_url"`         // با مسیر مخفی کامل، مثلاً https://host:809/xxxx/
	PanelUser string `json:"panel_user"`
	PanelPass string `json:"panel_pass"`
	PortStart int    `json:"port_start"` // بازه پورت برای خروجی‌ها، مثلاً 5040
	PortEnd   int    `json:"port_end"`
}

// Exit سرور خارج — اینباند vless+xhttp با downloadSettings.
type Exit struct {
	Name      string `json:"name"`
	Host      string `json:"host"`
	SSHUser   string `json:"ssh_user"`
	SSHPass   string `json:"ssh_pass,omitempty"`
	SSHKey    string `json:"ssh_key,omitempty"`
	PanelURL  string `json:"panel_url"`
	PanelUser string `json:"panel_user"`
	PanelPass string `json:"panel_pass"`
	SubDomain string `json:"sub_domain"` // مثلاً de1 → de1.domain.com (SNI لگ دانلود و گواهی)
	Port      int    `json:"port"`       // پورت اینباند xhttp (همان پورت دانلود مستقیم)
	Security  string `json:"security"`   // "tls" (گواهی خودکار) یا "reality" (مقاوم به فیلترینگ، بدون گواهی)
	Reality struct {
		Dest    string `json:"dest,omitempty"`    // مثلا example.com:443 — سایت پوششی Reality
		ShortID string `json:"short_id,omitempty"`
	} `json:"reality,omitempty"`
}

// RuntimeState نتیجه‌ی اعمال‌شده‌ها — بعد از هر عملیات آپدیت می‌شود.
type RuntimeState struct {
	Exits map[string]ExitState `json:"exits"`
}

type ExitState struct {
	ExitName    string `json:"exit_name"`
	SubFQDN     string `json:"sub_fqdn"`
	RelayName   string `json:"relay_name"`
	RelayPort   int    `json:"relay_port"`
	ExitPort    int    `json:"exit_port"`
	ExitInbound int    `json:"exit_inbound_id"`
	RelayInbound int   `json:"relay_inbound_id"`
	Security    string `json:"security"`
}

func LoadInventory(path string) (*Inventory, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("خواندن inventory: %w", err)
	}
	var inv Inventory
	if err := json.Unmarshal(b, &inv); err != nil {
		return nil, fmt.Errorf("پارس inventory.json: %w", err)
	}
	if inv.Domain == "" || len(inv.Relays) == 0 || len(inv.Exits) == 0 {
		return nil, fmt.Errorf("inventory ناقص است: domain، relays و exits لازم‌اند")
	}
	return &inv, nil
}

func (inv *Inventory) Save(path string) error {
	b, _ := json.MarshalIndent(inv, "", "  ")
	return os.WriteFile(path, b, 0600)
}

func LoadState(path string) (*RuntimeState, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &RuntimeState{Exits: map[string]ExitState{}}, nil
		}
		return nil, err
	}
	var st RuntimeState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	if st.Exits == nil {
		st.Exits = map[string]ExitState{}
	}
	return &st, nil
}

func (st *RuntimeState) Save(path string) error {
	b, _ := json.MarshalIndent(st, "", "  ")
	return os.WriteFile(path, b, 0600)
}
