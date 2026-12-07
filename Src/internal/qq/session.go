package qq

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const groupAndC2C = 1 << 25

type incoming struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
	S  *int            `json:"s"`
	T  string          `json:"t"`
}

type outgoing struct {
	Op int `json:"op"`
	D  any `json:"d"`
}

// Run 保持网关连接, 直到 ctx 取消.
func (c *Client) Run(ctx context.Context, handle Handler) error {
	if err := c.refresh(ctx); err != nil {
		return err
	}
	go c.refreshLoop(ctx)
	backoff := time.Second
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		started := time.Now()
		err := c.session(ctx, handle)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Error("网关断开", "err", err)
		if time.Since(started) > 30*time.Second {
			backoff = time.Second
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

func (c *Client) refreshLoop(ctx context.Context) {
	for {
		timer := time.NewTimer(c.tokenWait())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			if err := c.refresh(ctx); err != nil {
				slog.Error("刷新令牌失败", "err", err)
			}
		}
	}
}

func (c *Client) session(ctx context.Context, handle Handler) error {
	gateway, err := c.gateway(ctx)
	if err != nil {
		return err
	}
	conn, _, err := websocket.Dial(ctx, gateway, nil)
	if err != nil {
		return err
	}
	conn.SetReadLimit(1 << 20)
	defer conn.Close(websocket.StatusNormalClosure, "")

	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		<-sctx.Done()
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}()

	sock := &socket{conn: conn}
	var heartbeatOnce sync.Once
	for {
		_, data, err := conn.Read(sctx)
		if err != nil {
			return err
		}
		var msg incoming
		if err := json.Unmarshal(data, &msg); err != nil {
			slog.Error("解析网关消息失败", "err", err)
			continue
		}
		if msg.S != nil {
			c.mu.Lock()
			c.seq = msg.S
			c.mu.Unlock()
		}
		switch msg.Op {
		case 10:
			interval := 45 * time.Second
			var hello struct {
				HeartbeatInterval int64 `json:"heartbeat_interval"`
			}
			if err := json.Unmarshal(msg.D, &hello); err == nil && hello.HeartbeatInterval > 0 {
				interval = time.Duration(hello.HeartbeatInterval) * time.Millisecond
			}
			heartbeatOnce.Do(func() {
				go c.heartbeat(sctx, sock, interval)
			})
			if err := c.login(sctx, sock); err != nil {
				return err
			}
		case 11:
		case 7:
			return errReconnect
		case 9:
			c.mu.Lock()
			c.sessionID = ""
			c.seq = nil
			c.mu.Unlock()
			return errReconnect
		case 0:
			if err := c.dispatch(sctx, msg, handle); err != nil {
				slog.Error("处理事件失败", "event", msg.T, "err", err)
			}
		}
	}
}

func (c *Client) login(ctx context.Context, sock *socket) error {
	c.mu.Lock()
	sessionID := c.sessionID
	seq := c.seq
	c.mu.Unlock()
	auth, err := c.authorization()
	if err != nil {
		return err
	}
	if sessionID != "" && seq != nil {
		return sock.write(ctx, outgoing{Op: 6, D: map[string]any{
			"token":      auth,
			"session_id": sessionID,
			"seq":        *seq,
		}})
	}
	return sock.write(ctx, outgoing{Op: 2, D: map[string]any{
		"token":   auth,
		"intents": groupAndC2C,
		"shard":   []int{0, 1},
		"properties": map[string]string{
			"$os":      "qqbot",
			"$browser": "qqbot",
			"$device":  "qqbot",
		},
	}})
}

func (c *Client) heartbeat(ctx context.Context, sock *socket, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.mu.Lock()
			seq := c.seq
			c.mu.Unlock()
			var d any
			if seq != nil {
				d = *seq
			}
			if err := sock.write(ctx, outgoing{Op: 1, D: d}); err != nil {
				slog.Error("心跳失败", "err", err)
				return
			}
		}
	}
}

func (c *Client) dispatch(ctx context.Context, msg incoming, handle Handler) error {
	switch msg.T {
	case "READY":
		var ready struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal(msg.D, &ready); err != nil {
			return err
		}
		c.mu.Lock()
		c.sessionID = ready.SessionID
		c.mu.Unlock()
		slog.Info("网关已登录", "session", ready.SessionID)
		return nil
	case "RESUMED":
		slog.Info("网关已恢复")
		return nil
	case "GROUP_AT_MESSAGE_CREATE":
		ev, err := parseGroupAt(msg.D)
		if err != nil {
			return err
		}
		reply, err := handle(ev)
		if reply != "" {
			if sendErr := c.sendGroup(ctx, ev.GroupOpenID, ev.ID, reply); sendErr != nil {
				slog.Error("回复失败", "err", sendErr)
			}
		}
		return err
	default:
		return nil
	}
}

func parseGroupAt(raw json.RawMessage) (GroupMessage, error) {
	var body struct {
		ID          string `json:"id"`
		Content     string `json:"content"`
		GroupOpenID string `json:"group_openid"`
		Author      struct {
			ID           string `json:"id"`
			MemberOpenID string `json:"member_openid"`
		} `json:"author"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return GroupMessage{}, err
	}
	user := body.Author.ID
	if user == "" {
		user = body.Author.MemberOpenID
	}
	return GroupMessage{
		ID:          body.ID,
		GroupOpenID: body.GroupOpenID,
		UserOpenID:  user,
		Content:     body.Content,
	}, nil
}

type socket struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (s *socket) write(ctx context.Context, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conn.Write(ctx, websocket.MessageText, raw)
}

type reconnectError struct{}

func (reconnectError) Error() string { return "网关要求重连" }

var errReconnect = reconnectError{}
