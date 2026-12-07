// Package qq 连接 QQ 机器人网关, 接收群里 at 机器人的消息并回复.
package qq

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const apiBase = "https://api.bot.qq.com"

// GroupMessage 是群里 at 机器人的一条消息.
type GroupMessage struct {
	ID          string
	GroupOpenID string
	UserOpenID  string
	Content     string
}

// Handler 处理一条群消息, 返回要回复的文本.
type Handler func(GroupMessage) (string, error)

// Client 持有票据并调用开放接口.
type Client struct {
	appID  string
	secret string
	http   *http.Client

	mu       sync.Mutex
	token    string
	tokenExp time.Time

	sessionID string
	seq       *int
}

func New(appID, secret string) *Client {
	return &Client{
		appID:  appID,
		secret: secret,
		http:   &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) refresh(ctx context.Context) error {
	body, err := json.Marshal(map[string]string{
		"appId":        c.appID,
		"clientSecret": c.secret,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+"/app/getAppAccessToken", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("换票 http %d", resp.StatusCode)
	}
	var out struct {
		AccessToken string  `json:"access_token"`
		ExpiresIn   flexInt `json:"expires_in"`
		Code        flexInt `json:"code"`
		Message     string  `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if out.Code != 0 {
		return fmt.Errorf("换票失败 code %d", int(out.Code))
	}
	if out.AccessToken == "" {
		return fmt.Errorf("换票没有返回 access_token")
	}
	ttl := time.Duration(out.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 7200 * time.Second
	}
	c.mu.Lock()
	c.token = out.AccessToken
	c.tokenExp = time.Now().Add(ttl)
	c.mu.Unlock()
	return nil
}

func (c *Client) authorization() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token == "" {
		return "", fmt.Errorf("还没有 access_token")
	}
	return "QQBot " + c.token, nil
}

func (c *Client) tokenWait() time.Duration {
	c.mu.Lock()
	exp := c.tokenExp
	c.mu.Unlock()
	wait := time.Until(exp) - 60*time.Second
	if wait < time.Second {
		return time.Second
	}
	return wait
}

func (c *Client) gateway(ctx context.Context) (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	if err := c.getJSON(ctx, "/gateway", &out); err != nil {
		return "", err
	}
	if out.URL == "" {
		return "", fmt.Errorf("网关地址为空")
	}
	return out.URL, nil
}

func (c *Client) sendGroup(ctx context.Context, groupOpenID, msgID, content string) error {
	content = limitRunes(content, 1000)
	payload := map[string]any{
		"content":  content,
		"msg_type": 0,
		"msg_id":   msgID,
		"msg_seq":  1,
	}
	path := "/v2/groups/" + url.PathEscape(groupOpenID) + "/messages"
	return c.postJSON(ctx, path, payload)
}

func (c *Client) getJSON(ctx context.Context, path string, dest any) error {
	return c.doJSON(ctx, http.MethodGet, path, nil, dest)
}

func (c *Client) postJSON(ctx context.Context, path string, body any) error {
	return c.doJSON(ctx, http.MethodPost, path, body, nil)
}

func (c *Client) doJSON(ctx context.Context, method, path string, body, dest any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	auth, err := c.authorization()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, apiBase+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s http %d", method, path, resp.StatusCode)
	}
	if dest == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dest)
}

type flexInt int

func (n *flexInt) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if s == "" {
			return nil
		}
		v, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		*n = flexInt(v)
		return nil
	}
	var v int
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*n = flexInt(v)
	return nil
}

func limitRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
