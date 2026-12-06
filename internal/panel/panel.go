// Package panel: کلاینت API پنل سنایی (3x-ui v3) — csrf/login/inbounds.
package panel

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	Base  string
	User  string
	Pass  string
	token string
	hc    *http.Client
}

func New(base, user, pass string) (*Client, error) {
	jar, _ := cookiejar.New(nil)
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return &Client{
		Base: base, User: user, Pass: pass,
		hc: &http.Client{
			Timeout: 30 * time.Second,
			Jar:     jar,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}, nil
}

func (c *Client) Login() error {
	// 1) csrf
	b, err := c.do("GET", "csrf-token", nil, "")
	if err != nil {
		return fmt.Errorf("csrf: %w", err)
	}
	var csrf struct {
		Obj string `json:"obj"`
	}
	if err := json.Unmarshal(b, &csrf); err != nil || csrf.Obj == "" {
		return fmt.Errorf("csrf token خالی: %s", strings.TrimSpace(string(b)))
	}
	c.token = csrf.Obj

	// 2) login
	form := url.Values{"username": {c.User}, "password": {c.Pass}}
	b, err = c.do("POST", "login", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}
	var lr struct {
		Success bool   `json:"success"`
		Msg     string `json:"msg"`
	}
	if json.Unmarshal(b, &lr) == nil && !lr.Success {
		return fmt.Errorf("login rejected: %s", lr.Msg)
	}
	return nil
}

type apiResp struct {
	Success bool            `json:"success"`
	Msg     string          `json:"msg"`
	Obj     json.RawMessage `json:"obj"`
}

func (c *Client) do(method, path string, body io.Reader, ct string) ([]byte, error) {
	req, err := http.NewRequest(method, c.Base+path, body)
	if err != nil {
		return nil, err
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if c.token != "" {
		req.Header.Set("X-CSRF-Token", c.token)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return b, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return b, nil
}

type Inbound struct {
	ID       int    `json:"id"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Remark   string `json:"remark"`
	Enable   bool   `json:"enable"`
}

func (c *Client) ListInbounds() ([]Inbound, error) {
	b, err := c.do("GET", "panel/api/inbounds/list", nil, "")
	if err != nil {
		return nil, err
	}
	var r apiResp
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	var list []Inbound
	if err := json.Unmarshal(r.Obj, &list); err != nil {
		return nil, err
	}
	return list, nil
}

func (c *Client) PortUsed(port int) (bool, error) {
	list, err := c.ListInbounds()
	if err != nil {
		return false, err
	}
	for _, in := range list {
		if in.Port == port {
			return true, nil
		}
	}
	return false, nil
}

func (c *Client) AddInbound(inboundJSON string) (int, error) {
	form := url.Values{"inbound": {inboundJSON}}
	b, err := c.do("POST", "panel/api/inbounds/add",
		strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	if err == nil {
		var r apiResp
		if json.Unmarshal(b, &r) == nil && r.Success {
			var id struct {
				ID int `json:"id"`
			}
			_ = json.Unmarshal(r.Obj, &id)
			return id.ID, nil
		}
	}
	// fallback: بدنه خام JSON
	b, err = c.do("POST", "panel/api/inbounds/add",
		strings.NewReader(inboundJSON), "application/json")
	if err != nil {
		return 0, fmt.Errorf("add: %w", err)
	}
	var r apiResp
	if json.Unmarshal(b, &r) != nil || !r.Success {
		return 0, fmt.Errorf("add rejected: %s", strings.TrimSpace(string(b)))
	}
	var id struct {
		ID int `json:"id"`
	}
	_ = json.Unmarshal(r.Obj, &id)
	return id.ID, nil
}
