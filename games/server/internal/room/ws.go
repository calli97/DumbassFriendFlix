package room

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

// WebSocket timing.
var (
	WriteTimeout = 10 * time.Second
	PingInterval = 30 * time.Second
	PingTimeout  = 10 * time.Second
)

// MaxMessageSize is the largest message a client can send.
const MaxMessageSize = 64 << 10

// Subprotocol is the WebSocket subprotocol of a room.
const Subprotocol = "magiosflix.games"

// ServeWS upgrades and serves the connection until it ends. The caller already
// authenticated the user with a token (not a cookie), so another site can't
// open a socket on their behalf and Origin doesn't matter.
func (r *Room) ServeWS(w http.ResponseWriter, req *http.Request, u User) {
	conn, err := websocket.Accept(w, req, &websocket.AcceptOptions{InsecureSkipVerify: true, Subprotocols: []string{Subprotocol}})
	if err != nil {
		return // Accept already answered
	}
	conn.SetReadLimit(MaxMessageSize)
	c := NewClient(u)
	ctx, cancel := context.WithCancel(context.WithoutCancel(req.Context()))
	defer cancel()

	if !r.Join(c) {
		_ = conn.Close(websocket.StatusNormalClosure, "room closed")
		return
	}
	defer r.Leave(c)

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		defer cancel()
		ping := time.NewTicker(PingInterval)
		defer ping.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-c.Done():
				// Dropped for being slow, or the room closed: send what is left.
				for len(c.Outbox()) > 0 {
					wctx, wcancel := context.WithTimeout(ctx, WriteTimeout)
					err := conn.Write(wctx, websocket.MessageText, <-c.Outbox())
					wcancel()
					if err != nil {
						return
					}
				}
				_ = conn.Close(websocket.StatusNormalClosure, "")
				return
			case b := <-c.Outbox():
				wctx, wcancel := context.WithTimeout(ctx, WriteTimeout)
				err := conn.Write(wctx, websocket.MessageText, b)
				wcancel()
				if err != nil {
					return
				}
			case <-ping.C:
				pctx, pcancel := context.WithTimeout(ctx, PingTimeout)
				err := conn.Ping(pctx)
				pcancel()
				if err != nil {
					return
				}
			}
		}
	}()

	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			var ce websocket.CloseError
			if !errors.As(err, &ce) && ctx.Err() == nil {
				r.log().Debug("ws read", "err", err, "user", u.ID)
			}
			break
		}
		if typ != websocket.MessageText {
			continue
		}
		r.Handle(ctx, c, data)
	}
	cancel()
	<-writerDone
	_ = conn.Close(websocket.StatusNormalClosure, "")
}
