package custd

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testWSServerConn struct {
	conn    net.Conn
	br      *bufio.Reader
	writeMu sync.Mutex
}

func (c *testWSServerConn) readFrame() (bool, byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
		return false, 0, nil, err
	}
	fin := (hdr[0] & 0x80) != 0
	opcode := hdr[0] & 0x0F
	masked := (hdr[1] & 0x80) != 0
	if !masked {
		return false, 0, nil, errors.New("client frame must be masked")
	}
	length := uint64(hdr[1] & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	var mask [4]byte
	if _, err := io.ReadFull(c.br, mask[:]); err != nil {
		return false, 0, nil, err
	}
	payload := make([]byte, int(length))
	if _, err := io.ReadFull(c.br, payload); err != nil {
		return false, 0, nil, err
	}
	for i := range payload {
		payload[i] ^= mask[i&3]
	}
	return fin, opcode, payload, nil
}

func (c *testWSServerConn) writeFrame(fin bool, opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	b0 := opcode
	if fin {
		b0 |= 0x80
	}
	buf := []byte{b0}
	switch {
	case len(payload) < 126:
		buf = append(buf, byte(len(payload)))
	case len(payload) <= 65535:
		var ext [2]byte
		binary.BigEndian.PutUint16(ext[:], uint16(len(payload)))
		buf = append(buf, 126, ext[0], ext[1])
	default:
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(len(payload)))
		buf = append(buf, append([]byte{127}, ext[:]...)...)
	}
	buf = append(buf, payload...)
	_, err := c.conn.Write(buf)
	return err
}

func (c *testWSServerConn) writeJSON(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.writeFrame(true, wsOpText, data)
}

func (c *testWSServerConn) writeClose(code uint16, reason string) error {
	payload := make([]byte, 2+len(reason))
	binary.BigEndian.PutUint16(payload[:2], code)
	copy(payload[2:], reason)
	return c.writeFrame(true, wsOpClose, payload)
}

func (c *testWSServerConn) readJSON(out any) (byte, int, error) {
	for {
		fin, op, payload, err := c.readFrame()
		if err != nil {
			return 0, 0, err
		}
		if !fin {
			return op, 0, errors.New("unexpected fragmented client frame")
		}
		switch op {
		case wsOpText:
			return op, 0, json.Unmarshal(payload, out)
		case wsOpClose:
			code := 0
			if len(payload) >= 2 {
				code = int(binary.BigEndian.Uint16(payload[:2]))
			}
			return op, code, nil
		default:
			return op, 0, nil
		}
	}
}

func (c *testWSServerConn) close() error {
	return c.conn.Close()
}

func upgradeTestWS(w http.ResponseWriter, r *http.Request) (*testWSServerConn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "missing upgrade", http.StatusBadRequest)
		return nil, errors.New("missing upgrade header")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	h := sha1.New()
	_, _ = io.WriteString(h, key)
	_, _ = io.WriteString(h, wsGUID)
	accept := base64.StdEncoding.EncodeToString(h.Sum(nil))

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijack unsupported", http.StatusInternalServerError)
		return nil, errors.New("hijack unsupported")
	}
	conn, rw, err := hijacker.Hijack()
	if err != nil {
		return nil, err
	}
	resp := fmt.Sprintf(
		"HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n",
		accept,
	)
	if _, err := rw.WriteString(resp); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &testWSServerConn{conn: conn, br: rw.Reader}, nil
}

func startTestWSServer(t *testing.T, handler func(conn *testWSServerConn)) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != AppRealtimePath {
			http.NotFound(w, r)
			return
		}
		ws, err := upgradeTestWS(w, r)
		if err != nil {
			return
		}
		defer func() { _ = ws.close() }()
		handler(ws)
	}))
	t.Cleanup(srv.Close)
	wsURL, err := AppRealtimeURL(srv.URL)
	if err != nil {
		t.Fatalf("AppRealtimeURL(%q): %v", srv.URL, err)
	}
	return srv, wsURL
}

func waitForChange(t *testing.T, ch <-chan AppRealtimeChannelChange, timeout time.Duration) AppRealtimeChannelChange {
	t.Helper()
	select {
	case got, ok := <-ch:
		if !ok {
			t.Fatal("changes channel closed unexpectedly")
		}
		return got
	case <-time.After(timeout):
		t.Fatal("timed out waiting for channel change")
		return AppRealtimeChannelChange{}
	}
}

func waitForState(t *testing.T, sub *AppRealtimeSubscriber, want AppRealtimeSubscriberState, timeout time.Duration) {
	t.Helper()
	if sub.State() == want {
		return
	}
	deadline := time.After(timeout)
	for {
		select {
		case got, ok := <-sub.StateChanges():
			if got == want {
				return
			}
			if !ok {
				t.Fatalf("state channel closed while waiting for %q (last=%q)", want, sub.State())
			}
		case <-deadline:
			t.Fatalf("timed out waiting for state %q (current=%q)", want, sub.State())
		}
	}
}

func TestAppRealtimeURL(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "https", in: "https://api.custd.com/", want: "wss://api.custd.com/api/v1/realtime"},
		{name: "http", in: "http://127.0.0.1:8100", want: "ws://127.0.0.1:8100/api/v1/realtime"},
		{name: "wss", in: "wss://api.custd.com", want: "wss://api.custd.com/api/v1/realtime"},
		{name: "ws", in: "ws://localhost:8080/", want: "ws://localhost:8080/api/v1/realtime"},
		{name: "empty", in: "   ", wantErr: true},
		{name: "bad scheme", in: "ftp://api.custd.com", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := AppRealtimeURL(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAppRealtimeSubscriberConnectReadyAndChange(t *testing.T) {
	helloCh := make(chan rtClientFrame, 1)
	subFrameCh := make(chan rtClientFrame, 1)
	_, wsURL := startTestWSServer(t, func(ws *testWSServerConn) {
		var hello rtClientFrame
		if _, _, err := ws.readJSON(&hello); err != nil {
			return
		}
		helloCh <- hello
		_ = ws.writeJSON(rtServerFrame{
			Type:             rtFrameReady,
			Mode:             rtModeApp,
			HeartbeatSeconds: 25,
			MaxSubscriptions: 8,
		})
		var sub rtClientFrame
		if _, _, err := ws.readJSON(&sub); err != nil {
			return
		}
		subFrameCh <- sub
		rev1 := int64(1)
		_ = ws.writeJSON(rtServerFrame{
			Type:         rtFrameSubscribed,
			Subscription: sub.Subscription,
			Channel:      sub.Channel,
			Revision:     &rev1,
		})
		// Deliver a fragmented text message for channel.changed.
		rev2 := int64(2)
		payload, _ := json.Marshal(rtServerFrame{
			Type:         rtFrameChanged,
			Subscription: sub.Subscription,
			Channel:      sub.Channel,
			Revision:     &rev2,
		})
		mid := len(payload) / 2
		_ = ws.writeFrame(false, wsOpText, payload[:mid])
		// Interleave a control ping between fragments.
		_ = ws.writeFrame(true, wsOpPing, []byte("frag"))
		_ = ws.writeFrame(true, wsOpContinuation, payload[mid:])
		// Wait for client pong + close.
		_, _, _, _ = ws.readFrame()
		_, _, _, _ = ws.readFrame()
	})

	sub, err := StartAppRealtimeSubscriber(context.Background(), AppRealtimeSubscriberConfig{
		URL:     wsURL,
		Channel: "run.42",
		GrantProvider: func(context.Context) (*AppRealtimeGrant, error) {
			return &AppRealtimeGrant{
				Token:     "tok-initial",
				ExpiresAt: time.Now().Add(5 * time.Minute),
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("StartAppRealtimeSubscriber: %v", err)
	}
	defer func() { _ = sub.Close() }()

	hello := <-helloCh
	if hello.Type != rtFrameHello || hello.Mode != rtModeApp || hello.Grant != "tok-initial" {
		t.Fatalf("unexpected hello frame: %+v", hello)
	}
	subFrame := <-subFrameCh
	if subFrame.Type != rtFrameSubscribe || subFrame.Channel != "run.42" || subFrame.Grant != "tok-initial" {
		t.Fatalf("unexpected subscribe frame: %+v", subFrame)
	}

	c1 := waitForChange(t, sub.Changes(), 2*time.Second)
	if c1.Reason != AppRealtimeChangeSubscribed || c1.Channel != "run.42" || c1.Revision == nil || *c1.Revision != 1 {
		t.Fatalf("unexpected subscribed change: %+v", c1)
	}
	if sub.State() != AppRealtimeSubscriberLive {
		t.Fatalf("expected state Live, got %q", sub.State())
	}
	if sub.MaxSubscriptions() != 8 {
		t.Fatalf("expected maxSubscriptions 8, got %d", sub.MaxSubscriptions())
	}

	c2 := waitForChange(t, sub.Changes(), 2*time.Second)
	if c2.Reason != AppRealtimeChangePushed || c2.Channel != "run.42" || c2.Revision == nil || *c2.Revision != 2 {
		t.Fatalf("unexpected pushed change: %+v", c2)
	}
}

func TestAppRealtimeSubscriberHeartbeatPingPong(t *testing.T) {
	pingSeen := make(chan struct{}, 1)
	serverPongEcho := make(chan string, 1)
	_, wsURL := startTestWSServer(t, func(ws *testWSServerConn) {
		var hello rtClientFrame
		if _, _, err := ws.readJSON(&hello); err != nil {
			return
		}
		_ = ws.writeJSON(rtServerFrame{
			Type:             rtFrameReady,
			Mode:             rtModeApp,
			HeartbeatSeconds: 1,
		})
		var sub rtClientFrame
		if _, _, err := ws.readJSON(&sub); err != nil {
			return
		}
		_ = ws.writeJSON(rtServerFrame{
			Type:         rtFrameSubscribed,
			Subscription: sub.Subscription,
			Channel:      sub.Channel,
		})
		// Test RFC 6455 control ping -> pong.
		_ = ws.writeFrame(true, wsOpPing, []byte("keepalive"))
		op, payload, err := func() (byte, []byte, error) {
			_, op, p, err := ws.readFrame()
			return op, p, err
		}()
		if err == nil && op == wsOpPong {
			serverPongEcho <- string(payload)
		}
		// Now wait for client JSON ping and answer with pong + change.
		var ping rtClientFrame
		if op, _, err := ws.readJSON(&ping); err != nil || op != wsOpText {
			return
		}
		if ping.Type == rtFramePing {
			pingSeen <- struct{}{}
			_ = ws.writeJSON(rtServerFrame{Type: rtFramePong})
			rev := int64(9)
			_ = ws.writeJSON(rtServerFrame{
				Type:         rtFrameChanged,
				Subscription: sub.Subscription,
				Channel:      sub.Channel,
				Revision:     &rev,
			})
		}
		_, _, _, _ = ws.readFrame()
	})

	sub, err := StartAppRealtimeSubscriber(context.Background(), AppRealtimeSubscriberConfig{
		URL:             wsURL,
		Channel:         "hb.1",
		HeartbeatPeriod: 60 * time.Millisecond,
		AnswerTimeout:   500 * time.Millisecond,
		GrantProvider: func(context.Context) (*AppRealtimeGrant, error) {
			return &AppRealtimeGrant{Token: "hb-tok", ExpiresAt: time.Now().Add(time.Minute)}, nil
		},
	})
	if err != nil {
		t.Fatalf("StartAppRealtimeSubscriber: %v", err)
	}
	defer func() { _ = sub.Close() }()

	_ = waitForChange(t, sub.Changes(), 2*time.Second)

	select {
	case got := <-serverPongEcho:
		if got != "keepalive" {
			t.Fatalf("unexpected pong payload: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for control pong")
	}

	select {
	case <-pingSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for client JSON ping")
	}

	c := waitForChange(t, sub.Changes(), 2*time.Second)
	if c.Reason != AppRealtimeChangePushed || c.Revision == nil || *c.Revision != 9 {
		t.Fatalf("unexpected change after pong: %+v", c)
	}
}

func TestAppRealtimeSubscriberBlackholedSocketDisconnects(t *testing.T) {
	var conns atomic.Int32
	reconnected := make(chan struct{}, 1)
	_, wsURL := startTestWSServer(t, func(ws *testWSServerConn) {
		n := conns.Add(1)
		var hello rtClientFrame
		if _, _, err := ws.readJSON(&hello); err != nil {
			return
		}
		_ = ws.writeJSON(rtServerFrame{Type: rtFrameReady, Mode: rtModeApp, HeartbeatSeconds: 1})
		var sub rtClientFrame
		if _, _, err := ws.readJSON(&sub); err != nil {
			return
		}
		rev := int64(n)
		_ = ws.writeJSON(rtServerFrame{
			Type:         rtFrameSubscribed,
			Subscription: sub.Subscription,
			Channel:      sub.Channel,
			Revision:     &rev,
		})
		if n == 1 {
			// Blackhole: read and drop client pings without replying pong.
			for {
				var frame rtClientFrame
				if _, _, err := ws.readJSON(&frame); err != nil {
					return
				}
			}
		}
		reconnected <- struct{}{}
		_, _, _, _ = ws.readFrame()
	})

	sub, err := StartAppRealtimeSubscriber(context.Background(), AppRealtimeSubscriberConfig{
		URL:             wsURL,
		Channel:         "bh.1",
		HeartbeatPeriod: 40 * time.Millisecond,
		AnswerTimeout:   120 * time.Millisecond,
		MinRetry:        20 * time.Millisecond,
		MaxRetry:        80 * time.Millisecond,
		GrantProvider: func(context.Context) (*AppRealtimeGrant, error) {
			return &AppRealtimeGrant{Token: "bh-tok", ExpiresAt: time.Now().Add(time.Minute)}, nil
		},
	})
	if err != nil {
		t.Fatalf("StartAppRealtimeSubscriber: %v", err)
	}
	defer func() { _ = sub.Close() }()

	c1 := waitForChange(t, sub.Changes(), 2*time.Second)
	if c1.Revision == nil || *c1.Revision != 1 {
		t.Fatalf("expected revision 1 on first conn, got %+v", c1)
	}
	waitForState(t, sub, AppRealtimeSubscriberDown, 2*time.Second)

	select {
	case <-reconnected:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for reconnect after blackholed socket")
	}
	c2 := waitForChange(t, sub.Changes(), 2*time.Second)
	if c2.Revision == nil || *c2.Revision != 2 {
		t.Fatalf("expected revision 2 after reconnect, got %+v", c2)
	}
}

func TestAppRealtimeSubscriberGrantRenewalAndExpiryRecovery(t *testing.T) {
	var grantCalls atomic.Int32
	initialSub := make(chan string, 1)
	renewed := make(chan string, 2)
	resubbed := make(chan string, 2)
	_, wsURL := startTestWSServer(t, func(ws *testWSServerConn) {
		var hello rtClientFrame
		if _, _, err := ws.readJSON(&hello); err != nil {
			return
		}
		_ = ws.writeJSON(rtServerFrame{Type: rtFrameReady, Mode: rtModeApp, HeartbeatSeconds: 25})
		var sub rtClientFrame
		if _, _, err := ws.readJSON(&sub); err != nil {
			return
		}
		initialSub <- sub.Grant
		_ = ws.writeJSON(rtServerFrame{
			Type:         rtFrameSubscribed,
			Subscription: sub.Subscription,
			Channel:      sub.Channel,
		})
		expiredSent := false
		for {
			var frame rtClientFrame
			op, _, err := ws.readJSON(&frame)
			if err != nil || op == wsOpClose {
				return
			}
			switch frame.Type {
			case rtFrameRenew:
				select {
				case renewed <- frame.Grant:
				default:
				}
				if !expiredSent {
					expiredSent = true
					// Force a single expired-grant refusal to prove recovery.
					_ = ws.writeJSON(rtServerFrame{
						Type:         rtFrameRefused,
						Subscription: sub.Subscription,
						Code:         rtRefusedGrantExpired,
					})
				}
			case rtFrameSubscribe:
				select {
				case resubbed <- frame.Grant:
				default:
				}
				_ = ws.writeJSON(rtServerFrame{
					Type:         rtFrameSubscribed,
					Subscription: sub.Subscription,
					Channel:      sub.Channel,
				})
			}
		}
	})

	sub, err := StartAppRealtimeSubscriber(context.Background(), AppRealtimeSubscriberConfig{
		URL:           wsURL,
		Channel:       "renew.1",
		RenewFraction: 0.1,
		MinRetry:      20 * time.Millisecond,
		MaxRetry:      50 * time.Millisecond,
		GrantProvider: func(context.Context) (*AppRealtimeGrant, error) {
			n := grantCalls.Add(1)
			return &AppRealtimeGrant{
				Token:     fmt.Sprintf("tok-%d", n),
				ExpiresAt: time.Now().Add(2500 * time.Millisecond),
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("StartAppRealtimeSubscriber: %v", err)
	}
	defer func() { _ = sub.Close() }()

	c1 := waitForChange(t, sub.Changes(), 2*time.Second)
	if c1.Reason != AppRealtimeChangeSubscribed {
		t.Fatalf("expected initial subscribed change, got %+v", c1)
	}
	var subTok string
	select {
	case subTok = <-initialSub:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial subscribe frame")
	}

	var renewTok string
	select {
	case renewTok = <-renewed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for grant renew frame")
	}
	if renewTok == "" || renewTok == subTok {
		t.Fatalf("expected fresh renew token distinct from subscribe token %q, got %q", subTok, renewTok)
	}

	var resubTok string
	select {
	case resubTok = <-resubbed:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for resubscribe after grant_expired")
	}
	if resubTok == "" || resubTok == renewTok {
		t.Fatalf("expected fresh resubscribe token distinct from renew token %q, got %q", renewTok, resubTok)
	}

	c2 := waitForChange(t, sub.Changes(), 2*time.Second)
	if c2.Reason != AppRealtimeChangeSubscribed {
		t.Fatalf("expected subscribed change after grant_expired recovery, got %+v", c2)
	}
	if subTok != "tok-1" || renewTok != "tok-2" || resubTok != "tok-3" {
		t.Fatalf("unexpected token sequence: sub=%q renew=%q resub=%q", subTok, renewTok, resubTok)
	}
}

func TestAppRealtimeSubscriberUnsubscribeAndClose(t *testing.T) {
	unsubSeen := make(chan string, 2)
	closeCodeSeen := make(chan int, 2)
	_, wsURL := startTestWSServer(t, func(ws *testWSServerConn) {
		var hello rtClientFrame
		if _, _, err := ws.readJSON(&hello); err != nil {
			return
		}
		_ = ws.writeJSON(rtServerFrame{Type: rtFrameReady, Mode: rtModeApp, HeartbeatSeconds: 25})
		for {
			var frame rtClientFrame
			op, code, err := ws.readJSON(&frame)
			if err != nil {
				return
			}
			if op == wsOpClose {
				closeCodeSeen <- code
				return
			}
			switch frame.Type {
			case rtFrameSubscribe:
				_ = ws.writeJSON(rtServerFrame{
					Type:         rtFrameSubscribed,
					Subscription: frame.Subscription,
					Channel:      frame.Channel,
				})
			case rtFrameUnsubscribe:
				unsubSeen <- frame.Subscription
			}
		}
	})

	sub, err := StartAppRealtimeSubscriber(context.Background(), AppRealtimeSubscriberConfig{
		URL:     wsURL,
		Channel: "ch.a",
		GrantProvider: func(context.Context) (*AppRealtimeGrant, error) {
			return &AppRealtimeGrant{Token: "tok-a", ExpiresAt: time.Now().Add(time.Minute)}, nil
		},
	})
	if err != nil {
		t.Fatalf("StartAppRealtimeSubscriber: %v", err)
	}
	defer func() { _ = sub.Close() }()

	cA := waitForChange(t, sub.Changes(), 2*time.Second)

	idB, err := sub.Subscribe("ch.b", func(context.Context) (*AppRealtimeGrant, error) {
		return &AppRealtimeGrant{Token: "tok-b", ExpiresAt: time.Now().Add(time.Minute)}, nil
	})
	if err != nil {
		t.Fatalf("Subscribe ch.b: %v", err)
	}
	_ = waitForChange(t, sub.Changes(), 2*time.Second)

	if err := sub.Unsubscribe(cA.Subscription); err != nil {
		t.Fatalf("Unsubscribe ch.a: %v", err)
	}
	select {
	case got := <-unsubSeen:
		if got != cA.Subscription {
			t.Fatalf("expected unsubscribe for %q, got %q", cA.Subscription, got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for unsubscribe frame")
	}

	// Unsubscribing the last channel should unsubscribe and cleanly close (1000).
	if err := sub.Unsubscribe(idB); err != nil {
		t.Fatalf("Unsubscribe ch.b: %v", err)
	}
	select {
	case got := <-unsubSeen:
		if got != idB {
			t.Fatalf("expected unsubscribe for %q, got %q", idB, got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for final unsubscribe frame")
	}
	select {
	case code := <-closeCodeSeen:
		if code != wsCloseNormal {
			t.Fatalf("expected close code %d, got %d", wsCloseNormal, code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for normal close frame")
	}
}

func TestAppRealtimeSubscriberContextCancellation(t *testing.T) {
	closeCodeSeen := make(chan int, 1)
	_, wsURL := startTestWSServer(t, func(ws *testWSServerConn) {
		var hello rtClientFrame
		if _, _, err := ws.readJSON(&hello); err != nil {
			return
		}
		_ = ws.writeJSON(rtServerFrame{Type: rtFrameReady, Mode: rtModeApp, HeartbeatSeconds: 25})
		var sub rtClientFrame
		if _, _, err := ws.readJSON(&sub); err != nil {
			return
		}
		_ = ws.writeJSON(rtServerFrame{
			Type:         rtFrameSubscribed,
			Subscription: sub.Subscription,
			Channel:      sub.Channel,
		})
		for {
			var frame rtClientFrame
			op, code, err := ws.readJSON(&frame)
			if err != nil {
				return
			}
			if op == wsOpClose {
				closeCodeSeen <- code
				return
			}
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	sub, err := StartAppRealtimeSubscriber(ctx, AppRealtimeSubscriberConfig{
		URL:     wsURL,
		Channel: "cancel.1",
		GrantProvider: func(context.Context) (*AppRealtimeGrant, error) {
			return &AppRealtimeGrant{Token: "tok-cancel", ExpiresAt: time.Now().Add(time.Minute)}, nil
		},
	})
	if err != nil {
		t.Fatalf("StartAppRealtimeSubscriber: %v", err)
	}
	_ = waitForChange(t, sub.Changes(), 2*time.Second)

	cancel()
	if err := sub.Close(); err != nil {
		t.Fatalf("Close after cancel: %v", err)
	}
	if sub.State() != AppRealtimeSubscriberDown {
		t.Fatalf("expected Down after cancel, got %q", sub.State())
	}
	select {
	case _, ok := <-sub.Changes():
		if ok {
			t.Fatal("expected changes channel to be closed")
		}
	case <-time.After(time.Second):
		t.Fatal("changes channel not closed after cancel")
	}
	select {
	case code := <-closeCodeSeen:
		if code != wsCloseNormal {
			t.Fatalf("expected close code %d, got %d", wsCloseNormal, code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for close frame on ctx cancellation")
	}
}

func TestAppRealtimeSubscriberRefusedCloseInvalidatesGrantAndTLS(t *testing.T) {
	var grantCalls atomic.Int32
	var seenHellos []string
	var mu sync.Mutex
	secondHello := make(chan string, 1)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgradeTestWS(w, r)
		if err != nil {
			return
		}
		defer func() { _ = ws.close() }()
		var hello rtClientFrame
		if _, _, err := ws.readJSON(&hello); err != nil {
			return
		}
		mu.Lock()
		seenHellos = append(seenHellos, hello.Grant)
		count := len(seenHellos)
		mu.Unlock()
		if count == 1 {
			_ = ws.writeClose(wsCloseRefused, "revoked")
			return
		}
		secondHello <- hello.Grant
		_ = ws.writeJSON(rtServerFrame{Type: rtFrameReady, Mode: rtModeApp, HeartbeatSeconds: 25})
		var sub rtClientFrame
		if _, _, err := ws.readJSON(&sub); err != nil {
			return
		}
		_ = ws.writeJSON(rtServerFrame{
			Type:         rtFrameSubscribed,
			Subscription: sub.Subscription,
			Channel:      sub.Channel,
		})
		_, _, _, _ = ws.readFrame()
	}))
	t.Cleanup(srv.Close)
	wsURL, err := AppRealtimeURL(srv.URL)
	if err != nil {
		t.Fatalf("AppRealtimeURL: %v", err)
	}

	sub, err := StartAppRealtimeSubscriber(context.Background(), AppRealtimeSubscriberConfig{
		URL:       wsURL,
		Channel:   "tls.1",
		MinRetry:  20 * time.Millisecond,
		MaxRetry:  50 * time.Millisecond,
		TLSConfig: srv.Client().Transport.(*http.Transport).TLSClientConfig,
		GrantProvider: func(context.Context) (*AppRealtimeGrant, error) {
			n := grantCalls.Add(1)
			return &AppRealtimeGrant{
				Token:     fmt.Sprintf("tls-tok-%d", n),
				ExpiresAt: time.Now().Add(time.Minute),
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("StartAppRealtimeSubscriber: %v", err)
	}
	defer func() { _ = sub.Close() }()

	select {
	case got := <-secondHello:
		if got != "tls-tok-2" {
			t.Fatalf("expected fresh grant tls-tok-2 after 1008 close, got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for second hello over wss")
	}
	_ = waitForChange(t, sub.Changes(), 2*time.Second)
}
