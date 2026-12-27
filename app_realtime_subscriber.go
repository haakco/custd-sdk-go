package custd

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// AppRealtimePath is the path of Custd's realtime WebSocket endpoint on an API origin.
const AppRealtimePath = "/api/v1/realtime"

const (
	wsGUID               = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsOpContinuation     = 0x0
	wsOpText             = 0x1
	wsOpBinary           = 0x2
	wsOpClose            = 0x8
	wsOpPing             = 0x9
	wsOpPong             = 0xA
	wsCloseNormal        = 1000
	wsCloseProtocolError = 1002
	wsCloseNoStatus      = 1005
	wsCloseRefused       = 1008
	wsCloseTryAgainLater = 1013
	wsCloseExpired       = 4001
	wsMaxControlPayload  = 125

	rtFrameHello       = "hello"
	rtFrameSubscribe   = "subscribe"
	rtFrameUnsubscribe = "unsubscribe"
	rtFrameRenew       = "renew"
	rtFramePing        = "ping"
	rtFrameReady       = "ready"
	rtFrameSubscribed  = "subscribed"
	rtFrameRefused     = "refused"
	rtFrameError       = "error"
	rtFramePong        = "pong"
	rtFrameChanged     = "channel.changed"

	rtModeApp = "app"

	rtRefusedGrantExpired = "grant_expired"
	rtRefusedLimit        = "subscription_limit"
	rtRefusedDuplicate    = "duplicate_subscription"

	defaultMinRetry        = 1 * time.Second
	defaultMaxRetry        = 30 * time.Second
	defaultRenewFraction   = 0.8
	defaultAnswerTimeout   = 15 * time.Second
	defaultHeartbeatPeriod = 25 * time.Second
	defaultMaxFrameBytes   = 64 * 1024
	defaultCloseTimeout    = 2 * time.Second
	defaultStableDuration  = 10 * time.Second
	grantReuseMargin       = 1 * time.Second
	maxRefusedRetries      = 3
	minRefusedRetryDelay   = 2 * time.Minute
	maxRefusedRetryDelay   = 5 * time.Minute
	changeBufferSize       = 64
	readerBufferSize       = 32
)

// AppRealtimeSubscriberState reports whether push updates are arriving.
type AppRealtimeSubscriberState string

const (
	AppRealtimeSubscriberConnecting AppRealtimeSubscriberState = "connecting"
	AppRealtimeSubscriberLive       AppRealtimeSubscriberState = "live"
	AppRealtimeSubscriberDown       AppRealtimeSubscriberState = "down"
)

// AppRealtimeChangeReason distinguishes an initial/re-established subscription
// snapshot from a subsequent pushed change notification.
type AppRealtimeChangeReason string

const (
	AppRealtimeChangeSubscribed AppRealtimeChangeReason = "subscribed"
	AppRealtimeChangePushed     AppRealtimeChangeReason = "pushed"
)

// AppRealtimeChannelChange is one change notification emitted for a watched channel.
type AppRealtimeChannelChange struct {
	Subscription string
	Channel      string
	Reason       AppRealtimeChangeReason
	Revision     *int64
}

// AppRealtimeGrantProvider fetches a short-lived listen-only grant for a channel.
type AppRealtimeGrantProvider func(ctx context.Context) (*AppRealtimeGrant, error)

// AppRealtimeSubscriberConfig configures an AppRealtimeSubscriber.
type AppRealtimeSubscriberConfig struct {
	// URL is the ws:// or wss:// realtime WebSocket endpoint (see AppRealtimeURL).
	URL string
	// Channel is an optional initial channel to subscribe to on start.
	// If set, GrantProvider must also be set.
	Channel string
	// GrantProvider fetches listen-only grants for Channel.
	GrantProvider AppRealtimeGrantProvider
	// MinRetry is the initial reconnect/grant-retry backoff cap (default 1s).
	MinRetry time.Duration
	// MaxRetry is the maximum reconnect/grant-retry backoff cap (default 30s).
	MaxRetry time.Duration
	// RenewFraction is the fraction of remaining grant TTL before sending renew (default 0.8).
	RenewFraction float64
	// AnswerTimeout bounds dial, grant fetches, ready, pong, and frame writes (default 15s).
	AnswerTimeout time.Duration
	// HeartbeatPeriod overrides the server's ready.heartbeatSeconds interval when > 0.
	HeartbeatPeriod time.Duration
	// MaxFrameBytes bounds incoming WebSocket message size (default 64 KiB).
	MaxFrameBytes int
	// TLSConfig configures TLS for wss:// connections.
	TLSConfig *tls.Config
	// Dialer configures the underlying TCP dialer.
	Dialer *net.Dialer
	// Headers specifies optional extra HTTP headers sent on the WebSocket upgrade (e.g. Origin).
	Headers http.Header
}

// AppRealtimeURL derives the ws:// or wss:// realtime WebSocket URL from a Custd API base URL.
func AppRealtimeURL(apiBaseURL string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(apiBaseURL), "/")
	if trimmed == "" {
		return "", errors.New("custd: api base URL is required")
	}
	parsed, err := url.Parse(trimmed + AppRealtimePath)
	if err != nil {
		return "", fmt.Errorf("custd: invalid api base URL: %w", err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "ws":
		parsed.Scheme = "ws"
	case "https", "wss":
		parsed.Scheme = "wss"
	default:
		return "", fmt.Errorf("custd: unsupported scheme for realtime URL: %s", parsed.Scheme)
	}
	if parsed.Host == "" {
		return "", errors.New("custd: realtime URL requires a host")
	}
	return parsed.String(), nil
}

type rtClientFrame struct {
	Type         string `json:"type"`
	Mode         string `json:"mode,omitempty"`
	Grant        string `json:"grant,omitempty"`
	Subscription string `json:"subscription,omitempty"`
	Channel      string `json:"channel,omitempty"`
}

type rtServerFrame struct {
	Type             string `json:"type"`
	Mode             string `json:"mode,omitempty"`
	Subscription     string `json:"subscription,omitempty"`
	Channel          string `json:"channel,omitempty"`
	Revision         *int64 `json:"revision,omitempty"`
	Code             string `json:"code,omitempty"`
	HeartbeatSeconds int    `json:"heartbeatSeconds,omitempty"`
	MaxSubscriptions int    `json:"maxSubscriptions,omitempty"`
}

type wsEventKind uint8

const (
	wsEventText wsEventKind = iota + 1
	wsEventPong
	wsEventPing
	wsEventClose
	wsEventError
)

type wsEvent struct {
	kind      wsEventKind
	payload   []byte
	closeCode int
	err       error
}

type wsConn struct {
	conn      net.Conn
	br        *bufio.Reader
	maxFrame  int
	writeMu   sync.Mutex
	closeSent bool
	closed    atomic.Bool

	fragActive bool
	fragOpcode byte
	fragBuf    []byte
}

func dialWS(ctx context.Context, rawURL string, cfg AppRealtimeSubscriberConfig) (*wsConn, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("custd: parse realtime URL: %w", err)
	}
	addr, err := wsDialAddress(parsed)
	if err != nil {
		return nil, err
	}
	dialer := cfg.Dialer
	if dialer == nil {
		dialer = &net.Dialer{Timeout: cfg.AnswerTimeout}
	}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("custd: dial realtime: %w", err)
	}
	conn, err := upgradeTLSIfNeeded(ctx, rawConn, parsed, cfg.TLSConfig)
	if err != nil {
		_ = rawConn.Close()
		return nil, err
	}
	br, err := performWSHandshake(ctx, conn, parsed, cfg.Headers, cfg.AnswerTimeout)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &wsConn{
		conn:     conn,
		br:       br,
		maxFrame: cfg.MaxFrameBytes,
	}, nil
}

func wsDialAddress(parsed *url.URL) (string, error) {
	if parsed.Host == "" {
		return "", errors.New("custd: realtime URL requires a host")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "ws":
		if parsed.Port() == "" {
			return net.JoinHostPort(parsed.Hostname(), "80"), nil
		}
		return parsed.Host, nil
	case "wss":
		if parsed.Port() == "" {
			return net.JoinHostPort(parsed.Hostname(), "443"), nil
		}
		return parsed.Host, nil
	default:
		return "", fmt.Errorf("custd: unsupported websocket scheme: %s", parsed.Scheme)
	}
}

func upgradeTLSIfNeeded(ctx context.Context, raw net.Conn, parsed *url.URL, base *tls.Config) (net.Conn, error) {
	if !strings.EqualFold(parsed.Scheme, "wss") {
		return raw, nil
	}
	var tlsCfg *tls.Config
	if base != nil {
		tlsCfg = base.Clone()
	} else {
		tlsCfg = &tls.Config{}
	}
	if tlsCfg.ServerName == "" {
		tlsCfg.ServerName = parsed.Hostname()
	}
	tlsConn := tls.Client(raw, tlsCfg)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		return nil, fmt.Errorf("custd: realtime TLS handshake: %w", err)
	}
	return tlsConn, nil
}

func performWSHandshake(
	ctx context.Context, conn net.Conn, parsed *url.URL, extra http.Header, timeout time.Duration,
) (*bufio.Reader, error) {
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, fmt.Errorf("custd: set handshake deadline: %w", err)
	}
	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		return nil, fmt.Errorf("custd: generate websocket key: %w", err)
	}
	wsKey := base64.StdEncoding.EncodeToString(keyBytes)

	httpScheme := "http"
	if strings.EqualFold(parsed.Scheme, "wss") {
		httpScheme = "https"
	}
	reqURL := *parsed
	reqURL.Scheme = httpScheme
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("custd: build handshake request: %w", err)
	}
	applyExtraHeaders(req.Header, extra)
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Sec-WebSocket-Key", wsKey)
	req.Header.Set("Sec-WebSocket-Version", "13")
	if err := req.Write(conn); err != nil {
		return nil, fmt.Errorf("custd: write handshake request: %w", err)
	}
	br := bufio.NewReaderSize(conn, 8192)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		return nil, fmt.Errorf("custd: read handshake response: %w", err)
	}
	if err := validateWSHandshakeResponse(resp, wsKey); err != nil {
		return nil, err
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return nil, fmt.Errorf("custd: clear handshake deadline: %w", err)
	}
	return br, nil
}

func applyExtraHeaders(dst, src http.Header) {
	for k, vals := range src {
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

func validateWSHandshakeResponse(resp *http.Response, wsKey string) error {
	if resp.StatusCode != http.StatusSwitchingProtocols {
		return fmt.Errorf("custd: websocket upgrade rejected with status %d", resp.StatusCode)
	}
	if !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") {
		return errors.New("custd: websocket upgrade missing Upgrade header")
	}
	if !headerContainsToken(resp.Header.Get("Connection"), "upgrade") {
		return errors.New("custd: websocket upgrade missing Connection: Upgrade header")
	}
	if resp.Header.Get("Sec-WebSocket-Accept") != expectedWSAccept(wsKey) {
		return errors.New("custd: websocket upgrade invalid Sec-WebSocket-Accept header")
	}
	return nil
}

func headerContainsToken(header, want string) bool {
	for _, part := range strings.Split(header, ",") {
		if strings.EqualFold(strings.TrimSpace(part), want) {
			return true
		}
	}
	return false
}

func expectedWSAccept(wsKey string) string {
	h := sha1.New()
	_, _ = io.WriteString(h, wsKey)
	_, _ = io.WriteString(h, wsGUID)
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func (w *wsConn) readNext(pongWriteTimeout time.Duration) wsEvent {
	for {
		fin, opcode, payload, err := w.readFrame()
		if err != nil {
			return wsEvent{kind: wsEventError, err: err}
		}
		if opcode >= wsOpClose {
			if ev, done := w.handleControlFrame(fin, opcode, payload, pongWriteTimeout); done {
				return ev
			}
			continue
		}
		ev, complete := w.handleDataFrame(fin, opcode, payload)
		if complete {
			return ev
		}
	}
}

func (w *wsConn) readFrame() (bool, byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(w.br, hdr[:]); err != nil {
		return false, 0, nil, err
	}
	if hdr[0]&0x70 != 0 {
		return false, 0, nil, errors.New("custd: websocket reserved bits set")
	}
	if hdr[1]&0x80 != 0 {
		return false, 0, nil, errors.New("custd: websocket server frame must not be masked")
	}
	fin := (hdr[0] & 0x80) != 0
	opcode := hdr[0] & 0x0F
	length, err := w.readPayloadLength(hdr[1] & 0x7F)
	if err != nil {
		return false, 0, nil, err
	}
	if err := w.checkFrameLength(opcode, fin, length); err != nil {
		return false, 0, nil, err
	}
	payload := make([]byte, int(length))
	if _, err := io.ReadFull(w.br, payload); err != nil {
		return false, 0, nil, err
	}
	return fin, opcode, payload, nil
}

func (w *wsConn) readPayloadLength(indicator byte) (uint64, error) {
	switch indicator {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(w.br, ext[:]); err != nil {
			return 0, err
		}
		return uint64(binary.BigEndian.Uint16(ext[:])), nil
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(w.br, ext[:]); err != nil {
			return 0, err
		}
		length := binary.BigEndian.Uint64(ext[:])
		if length>>63 != 0 {
			return 0, errors.New("custd: websocket frame length MSB must be zero")
		}
		return length, nil
	default:
		return uint64(indicator), nil
	}
}

func (w *wsConn) checkFrameLength(opcode byte, fin bool, length uint64) error {
	if opcode >= wsOpClose {
		if !fin {
			return errors.New("custd: websocket control frame must not be fragmented")
		}
		if length > wsMaxControlPayload {
			return errors.New("custd: websocket control frame exceeds 125 bytes")
		}
		return nil
	}
	if length > uint64(w.maxFrame) {
		return fmt.Errorf("custd: websocket frame exceeds limit of %d bytes", w.maxFrame)
	}
	if w.fragActive && uint64(len(w.fragBuf))+length > uint64(w.maxFrame) {
		return fmt.Errorf("custd: websocket fragmented message exceeds limit of %d bytes", w.maxFrame)
	}
	return nil
}

func (w *wsConn) handleControlFrame(fin bool, opcode byte, payload []byte, pongTimeout time.Duration) (wsEvent, bool) {
	_ = fin
	switch opcode {
	case wsOpPing:
		_ = w.writeFrame(wsOpPong, payload, pongTimeout)
		return wsEvent{kind: wsEventPing, payload: payload}, true
	case wsOpPong:
		return wsEvent{kind: wsEventPong, payload: payload}, true
	case wsOpClose:
		code := wsCloseNoStatus
		if len(payload) >= 2 {
			code = int(binary.BigEndian.Uint16(payload[:2]))
		}
		_ = w.sendClose(wsCloseNormal, "", pongTimeout)
		return wsEvent{kind: wsEventClose, closeCode: code}, true
	default:
		return wsEvent{kind: wsEventError, err: fmt.Errorf("custd: unknown websocket control opcode %d", opcode)}, true
	}
}

func (w *wsConn) handleDataFrame(fin bool, opcode byte, payload []byte) (wsEvent, bool) {
	switch opcode {
	case wsOpContinuation:
		if !w.fragActive {
			return wsEvent{kind: wsEventError, err: errors.New("custd: unexpected websocket continuation frame")}, true
		}
		w.fragBuf = append(w.fragBuf, payload...)
		if !fin {
			return wsEvent{}, false
		}
		out := w.fragBuf
		op := w.fragOpcode
		w.fragActive = false
		w.fragOpcode = 0
		w.fragBuf = nil
		if op == wsOpText {
			return wsEvent{kind: wsEventText, payload: out}, true
		}
		return wsEvent{}, false
	case wsOpText, wsOpBinary:
		if w.fragActive {
			return wsEvent{kind: wsEventError, err: errors.New("custd: websocket data frame inside fragmented message")}, true
		}
		if !fin {
			w.fragActive = true
			w.fragOpcode = opcode
			w.fragBuf = payload
			return wsEvent{}, false
		}
		if opcode == wsOpText {
			return wsEvent{kind: wsEventText, payload: payload}, true
		}
		return wsEvent{}, false
	default:
		return wsEvent{kind: wsEventError, err: fmt.Errorf("custd: unknown websocket opcode %d", opcode)}, true
	}
}

func (w *wsConn) writeJSON(v any, timeout time.Duration) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("custd: marshal realtime frame: %w", err)
	}
	return w.writeFrame(wsOpText, data, timeout)
}

func (w *wsConn) writeFrame(opcode byte, payload []byte, timeout time.Duration) error {
	w.writeMu.Lock()
	defer w.writeMu.Unlock()
	if w.closed.Load() {
		return net.ErrClosed
	}
	if opcode == wsOpClose {
		if w.closeSent {
			return nil
		}
		w.closeSent = true
	}
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return fmt.Errorf("custd: generate frame mask: %w", err)
	}
	buf := make([]byte, 0, 14+len(payload))
	buf = append(buf, 0x80|opcode)
	buf = appendMaskedHeader(buf, len(payload))
	buf = append(buf, mask[:]...)
	for i, b := range payload {
		buf = append(buf, b^mask[i&3])
	}
	if timeout > 0 {
		_ = w.conn.SetWriteDeadline(time.Now().Add(timeout))
	}
	_, err := w.conn.Write(buf)
	return err
}

func appendMaskedHeader(buf []byte, length int) []byte {
	switch {
	case length < 126:
		return append(buf, 0x80|byte(length))
	case length <= 65535:
		var ext [2]byte
		binary.BigEndian.PutUint16(ext[:], uint16(length))
		return append(buf, 0x80|126, ext[0], ext[1])
	default:
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(length))
		return append(buf, append([]byte{0x80 | 127}, ext[:]...)...)
	}
}

func (w *wsConn) sendClose(code uint16, reason string, timeout time.Duration) error {
	if len(reason) > wsMaxControlPayload-2 {
		reason = reason[:wsMaxControlPayload-2]
	}
	payload := make([]byte, 2+len(reason))
	binary.BigEndian.PutUint16(payload[:2], code)
	copy(payload[2:], reason)
	return w.writeFrame(wsOpClose, payload, timeout)
}

func (w *wsConn) close() error {
	if !w.closed.CompareAndSwap(false, true) {
		return nil
	}
	return w.conn.Close()
}

type subCommandKind uint8

const (
	subCmdSubscribe subCommandKind = iota + 1
	subCmdUnsubscribe
)

type subCommand struct {
	kind    subCommandKind
	id      string
	channel string
	grant   AppRealtimeGrantProvider
	reply   chan error
}

type channelEntry struct {
	name           string
	channel        string
	getGrant       AppRealtimeGrantProvider
	grant          *AppRealtimeGrant
	hasPlace       bool
	subscribed     bool
	grantRetries   int
	expiredRetried bool
	limitedUntil   time.Time
	renewAt        time.Time
	retryAt        time.Time
}

// AppRealtimeSubscriber maintains a grant-authenticated WebSocket connection
// to Custd's app realtime endpoint with automatic grant renewal, idle ping/pong
// detection, bounded jittered reconnect backoff, and clean shutdown.
type AppRealtimeSubscriber struct {
	cfg AppRealtimeSubscriberConfig

	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
	done      chan struct{}

	cmdCh   chan subCommand
	changes chan AppRealtimeChannelChange
	stateCh chan AppRealtimeSubscriberState

	stateMu          sync.RWMutex
	state            AppRealtimeSubscriberState
	maxSubscriptions atomic.Int64
	nextSubID        atomic.Int64

	// fields owned solely by the run goroutine
	entries         map[string]*channelEntry
	order           []string
	lastSeedName    string
	connectAttempts int
	refusedRetries  int
	forceFreshHello bool
}

// StartAppRealtimeSubscriber validates cfg, starts the background subscriber
// goroutine bound to ctx, and returns the live subscriber handle.
func StartAppRealtimeSubscriber(ctx context.Context, cfg AppRealtimeSubscriberConfig) (*AppRealtimeSubscriber, error) {
	normalized, err := normalizeSubscriberConfig(cfg)
	if err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	subCtx, cancel := context.WithCancel(ctx)
	s := &AppRealtimeSubscriber{
		cfg:     normalized,
		ctx:     subCtx,
		cancel:  cancel,
		done:    make(chan struct{}),
		cmdCh:   make(chan subCommand, 16),
		changes: make(chan AppRealtimeChannelChange, changeBufferSize),
		stateCh: make(chan AppRealtimeSubscriberState, 1),
		state:   AppRealtimeSubscriberConnecting,
		entries: make(map[string]*channelEntry),
	}
	if normalized.Channel != "" {
		id := s.allocSubID()
		s.entries[id] = &channelEntry{
			name:     id,
			channel:  normalized.Channel,
			getGrant: normalized.GrantProvider,
		}
		s.order = append(s.order, id)
	}
	go s.run()
	return s, nil
}

func normalizeSubscriberConfig(cfg AppRealtimeSubscriberConfig) (AppRealtimeSubscriberConfig, error) {
	cfg.URL = strings.TrimSpace(cfg.URL)
	if cfg.URL == "" {
		return cfg, errors.New("custd: realtime subscriber URL is required")
	}
	parsed, err := url.Parse(cfg.URL)
	if err != nil {
		return cfg, fmt.Errorf("custd: invalid realtime subscriber URL: %w", err)
	}
	if _, err := wsDialAddress(parsed); err != nil {
		return cfg, err
	}
	cfg.Channel = strings.TrimSpace(cfg.Channel)
	if cfg.Channel != "" && cfg.GrantProvider == nil {
		return cfg, errors.New("custd: grant provider is required when channel is set")
	}
	if cfg.MinRetry <= 0 {
		cfg.MinRetry = defaultMinRetry
	}
	if cfg.MaxRetry <= 0 {
		cfg.MaxRetry = defaultMaxRetry
	}
	if cfg.MaxRetry < cfg.MinRetry {
		cfg.MaxRetry = cfg.MinRetry
	}
	if cfg.RenewFraction <= 0 {
		cfg.RenewFraction = defaultRenewFraction
	}
	if cfg.RenewFraction < 0.1 {
		cfg.RenewFraction = 0.1
	} else if cfg.RenewFraction > 0.95 {
		cfg.RenewFraction = 0.95
	}
	if cfg.AnswerTimeout <= 0 {
		cfg.AnswerTimeout = defaultAnswerTimeout
	}
	if cfg.MaxFrameBytes <= 0 {
		cfg.MaxFrameBytes = defaultMaxFrameBytes
	}
	return cfg, nil
}

// Changes returns the channel receiving subscribed and pushed change notifications.
// It is closed when the subscriber stops.
func (s *AppRealtimeSubscriber) Changes() <-chan AppRealtimeChannelChange {
	return s.changes
}

// State returns the subscriber's current connection state.
func (s *AppRealtimeSubscriber) State() AppRealtimeSubscriberState {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	return s.state
}

// StateChanges returns a coalesced stream of state transitions; it is closed on shutdown.
func (s *AppRealtimeSubscriber) StateChanges() <-chan AppRealtimeSubscriberState {
	return s.stateCh
}

// MaxSubscriptions returns the last maxSubscriptions limit advertised by the server,
// or 0 if none was advertised yet.
func (s *AppRealtimeSubscriber) MaxSubscriptions() int {
	return int(s.maxSubscriptions.Load())
}

// Subscribe adds a channel subscription to the subscriber and returns its subscription ID.
func (s *AppRealtimeSubscriber) Subscribe(channel string, getGrant AppRealtimeGrantProvider) (string, error) {
	channel = strings.TrimSpace(channel)
	if channel == "" {
		return "", errors.New("custd: channel name is required")
	}
	if getGrant == nil {
		return "", errors.New("custd: grant provider is required")
	}
	id := s.allocSubID()
	reply := make(chan error, 1)
	cmd := subCommand{kind: subCmdSubscribe, id: id, channel: channel, grant: getGrant, reply: reply}
	select {
	case s.cmdCh <- cmd:
	case <-s.done:
		return "", errors.New("custd: realtime subscriber is closed")
	case <-s.ctx.Done():
		return "", s.ctx.Err()
	}
	select {
	case err := <-reply:
		if err != nil {
			return "", err
		}
		return id, nil
	case <-s.done:
		return "", errors.New("custd: realtime subscriber is closed")
	}
}

// Unsubscribe stops watching the named subscription ID.
func (s *AppRealtimeSubscriber) Unsubscribe(subscriptionID string) error {
	subscriptionID = strings.TrimSpace(subscriptionID)
	if subscriptionID == "" {
		return errors.New("custd: subscription ID is required")
	}
	reply := make(chan error, 1)
	cmd := subCommand{kind: subCmdUnsubscribe, id: subscriptionID, reply: reply}
	select {
	case s.cmdCh <- cmd:
	case <-s.done:
		return nil
	case <-s.ctx.Done():
		return nil
	}
	select {
	case err := <-reply:
		return err
	case <-s.done:
		return nil
	}
}

// Close unsubscribes active subscriptions, sends a normal WebSocket close (1000),
// and waits for the background goroutine to finish.
func (s *AppRealtimeSubscriber) Close() error {
	s.closeOnce.Do(s.cancel)
	<-s.done
	return nil
}

func (s *AppRealtimeSubscriber) allocSubID() string {
	return fmt.Sprintf("c%d", s.nextSubID.Add(1))
}

func (s *AppRealtimeSubscriber) setState(next AppRealtimeSubscriberState) {
	s.stateMu.Lock()
	if s.state == next {
		s.stateMu.Unlock()
		return
	}
	s.state = next
	s.stateMu.Unlock()

	select {
	case <-s.stateCh:
	default:
	}
	select {
	case s.stateCh <- next:
	default:
	}
}

func (s *AppRealtimeSubscriber) emitChange(ch AppRealtimeChannelChange) {
	select {
	case s.changes <- ch:
		return
	default:
	}
	select {
	case <-s.changes:
	default:
	}
	select {
	case s.changes <- ch:
	default:
	}
}

func (s *AppRealtimeSubscriber) run() {
	defer close(s.done)
	defer close(s.changes)
	defer close(s.stateCh)
	defer s.setState(AppRealtimeSubscriberDown)

	for {
		if s.ctx.Err() != nil {
			return
		}
		s.drainCommands(nil, false, 0)
		if len(s.entries) == 0 {
			if !s.waitForCommand() {
				return
			}
			continue
		}
		delay := s.runSession()
		if s.ctx.Err() != nil {
			return
		}
		if len(s.entries) == 0 {
			continue
		}
		if !sleepContext(s.ctx, delay, s.cmdCh, func(cmd subCommand) {
			s.applyCommand(cmd, nil, false, 0)
		}) {
			return
		}
	}
}

func (s *AppRealtimeSubscriber) waitForCommand() bool {
	select {
	case <-s.ctx.Done():
		return false
	case cmd := <-s.cmdCh:
		s.applyCommand(cmd, nil, false, 0)
		return true
	}
}

func (s *AppRealtimeSubscriber) runSession() time.Duration {
	grant, ok := s.acquireHelloGrant()
	if !ok {
		s.setState(AppRealtimeSubscriberDown)
		return s.nextReconnectDelay(false)
	}
	conn, err := dialWS(s.ctx, s.cfg.URL, s.cfg)
	if err != nil {
		s.setState(AppRealtimeSubscriberDown)
		return s.nextReconnectDelay(false)
	}
	defer conn.close()

	hello := rtClientFrame{Type: rtFrameHello, Mode: rtModeApp, Grant: grant.Token}
	if err := conn.writeJSON(hello, s.cfg.AnswerTimeout); err != nil {
		s.setState(AppRealtimeSubscriberDown)
		return s.nextReconnectDelay(false)
	}
	return s.serveSession(conn)
}

type sessionState struct {
	conn         *wsConn
	ready        bool
	maxSubs      int
	heartbeat    time.Duration
	awaitingPong bool
	idleDeadline time.Time
	pongDeadline time.Time
	stableAt     time.Time
	closeCode    int
	limited      bool
}

func (s *AppRealtimeSubscriber) serveSession(conn *wsConn) time.Duration {
	events := make(chan wsEvent, readerBufferSize)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			ev := conn.readNext(s.cfg.AnswerTimeout)
			select {
			case events <- ev:
			case <-s.ctx.Done():
				return
			}
			if ev.kind == wsEventClose || ev.kind == wsEventError {
				return
			}
		}
	}()
	defer func() {
		_ = conn.close()
		<-readerDone
	}()

	ss := &sessionState{
		conn:         conn,
		idleDeadline: time.Now().Add(s.cfg.AnswerTimeout),
	}
	for {
		if s.ctx.Err() != nil || len(s.entries) == 0 {
			s.closeGracefully(ss)
			return 0
		}
		waitDur := s.nextSessionDeadline(ss)
		timer := time.NewTimer(waitDur)
		keepGoing := s.stepSession(ss, events, timer.C)
		stopTimer(timer)
		if !keepGoing {
			break
		}
	}
	if len(s.entries) == 0 {
		s.closeGracefully(ss)
		s.handleSessionEnd(ss)
		return 0
	}
	s.handleSessionEnd(ss)
	return s.nextReconnectDelay(ss.limited)
}

func (s *AppRealtimeSubscriber) stepSession(ss *sessionState, events <-chan wsEvent, tick <-chan time.Time) bool {
	select {
	case <-s.ctx.Done():
		s.closeGracefully(ss)
		return false
	case cmd := <-s.cmdCh:
		s.applyCommand(cmd, ss.conn, ss.ready, ss.maxSubs)
		return len(s.entries) > 0
	case ev := <-events:
		return s.handleWSEvent(ss, ev)
	case <-tick:
		return s.handleTimers(ss)
	}
}

func (s *AppRealtimeSubscriber) handleWSEvent(ss *sessionState, ev wsEvent) bool {
	if ss.ready && ss.heartbeat > 0 {
		ss.awaitingPong = false
		ss.pongDeadline = time.Time{}
		ss.idleDeadline = time.Now().Add(ss.heartbeat)
	}
	switch ev.kind {
	case wsEventText:
		return s.handleTextFrame(ss, ev.payload)
	case wsEventPong, wsEventPing:
		return true
	case wsEventClose:
		ss.closeCode = ev.closeCode
		return false
	case wsEventError:
		return false
	default:
		return true
	}
}

func (s *AppRealtimeSubscriber) handleTextFrame(ss *sessionState, payload []byte) bool {
	var frame rtServerFrame
	if err := json.Unmarshal(payload, &frame); err != nil {
		return true
	}
	switch frame.Type {
	case rtFramePong:
		return true
	case rtFrameReady:
		return s.handleReady(ss, frame)
	case rtFrameSubscribed:
		s.handleSubscribed(ss, frame)
	case rtFrameChanged:
		s.handleChanged(frame)
	case rtFrameRefused, rtFrameError:
		s.handleRefused(ss, frame)
		if ss.limited {
			s.closeGracefully(ss)
			return false
		}
	}
	return true
}

func (s *AppRealtimeSubscriber) handleReady(ss *sessionState, frame rtServerFrame) bool {
	ss.ready = true
	s.forceFreshHello = false
	ss.heartbeat = s.effectiveHeartbeat(frame.HeartbeatSeconds)
	ss.idleDeadline = time.Now().Add(ss.heartbeat)
	if frame.MaxSubscriptions > 0 {
		ss.maxSubs = frame.MaxSubscriptions
		s.maxSubscriptions.Store(int64(frame.MaxSubscriptions))
	} else {
		ss.maxSubs = 0
	}
	for _, entry := range s.entries {
		entry.hasPlace = false
		entry.subscribed = false
	}
	return s.fillPlaces(ss)
}

func (s *AppRealtimeSubscriber) effectiveHeartbeat(serverSeconds int) time.Duration {
	if s.cfg.HeartbeatPeriod > 0 {
		return s.cfg.HeartbeatPeriod
	}
	if serverSeconds > 0 {
		return time.Duration(serverSeconds) * time.Second
	}
	return defaultHeartbeatPeriod
}

func (s *AppRealtimeSubscriber) handleSubscribed(ss *sessionState, frame rtServerFrame) {
	entry, ok := s.entries[frame.Subscription]
	if !ok {
		return
	}
	entry.subscribed = true
	entry.hasPlace = true
	entry.expiredRetried = false
	if entry.grant != nil && grantRemaining(entry.grant) > 0 {
		entry.grantRetries = 0
	}
	entry.retryAt = time.Time{}
	entry.renewAt = s.nextRenewTime(entry)
	if ss.stableAt.IsZero() {
		ss.stableAt = time.Now().Add(defaultStableDuration)
	}
	s.setState(AppRealtimeSubscriberLive)
	chName := entry.channel
	if frame.Channel != "" {
		chName = frame.Channel
	}
	s.emitChange(AppRealtimeChannelChange{
		Subscription: entry.name,
		Channel:      chName,
		Reason:       AppRealtimeChangeSubscribed,
		Revision:     frame.Revision,
	})
}

func (s *AppRealtimeSubscriber) handleChanged(frame rtServerFrame) {
	entry, ok := s.entries[frame.Subscription]
	if !ok {
		return
	}
	chName := entry.channel
	if frame.Channel != "" {
		chName = frame.Channel
	}
	s.emitChange(AppRealtimeChannelChange{
		Subscription: entry.name,
		Channel:      chName,
		Reason:       AppRealtimeChangePushed,
		Revision:     frame.Revision,
	})
}

func (s *AppRealtimeSubscriber) handleRefused(ss *sessionState, frame rtServerFrame) {
	entry, ok := s.entries[frame.Subscription]
	if !ok {
		if frame.Code == rtRefusedGrantExpired {
			s.invalidateAllGrants()
		}
		return
	}
	switch frame.Code {
	case rtRefusedDuplicate:
		entry.hasPlace = true
		entry.subscribed = true
		entry.renewAt = s.nextRenewTime(entry)
	case rtRefusedLimit:
		entry.hasPlace = false
		entry.subscribed = false
		entry.renewAt = time.Time{}
		delay := slowRetryDelay()
		entry.limitedUntil = time.Now().Add(delay)
		entry.retryAt = entry.limitedUntil
		if !s.anySubscribed() {
			s.setState(AppRealtimeSubscriberDown)
		}
		if len(s.entries) == 1 {
			ss.limited = true
		}
	case rtRefusedGrantExpired:
		entry.grant = nil
		entry.hasPlace = false
		entry.subscribed = false
		entry.renewAt = time.Time{}
		if !s.anySubscribed() {
			s.setState(AppRealtimeSubscriberDown)
		}
		if !entry.expiredRetried {
			entry.expiredRetried = true
			entry.retryAt = time.Now()
		} else {
			entry.retryAt = time.Now().Add(s.boundedBackoff(entry.grantRetries))
			entry.grantRetries++
		}
	default:
		entry.grant = nil
		entry.hasPlace = false
		entry.subscribed = false
		entry.renewAt = time.Time{}
		entry.retryAt = time.Now().Add(s.jitteredBackoff(entry.grantRetries))
		entry.grantRetries++
		if !s.anySubscribed() {
			s.setState(AppRealtimeSubscriberDown)
		}
	}
}

func (s *AppRealtimeSubscriber) handleTimers(ss *sessionState) bool {
	now := time.Now()
	if !ss.ready {
		return !now.After(ss.idleDeadline) && !now.Equal(ss.idleDeadline)
	}
	if ss.awaitingPong && !now.Before(ss.pongDeadline) {
		return false
	}
	if !ss.awaitingPong && !now.Before(ss.idleDeadline) {
		if err := ss.conn.writeJSON(rtClientFrame{Type: rtFramePing}, s.cfg.AnswerTimeout); err != nil {
			return false
		}
		ss.awaitingPong = true
		ss.pongDeadline = now.Add(s.cfg.AnswerTimeout)
	}
	if !ss.stableAt.IsZero() && !now.Before(ss.stableAt) {
		ss.stableAt = time.Time{}
		s.connectAttempts = 0
		s.refusedRetries = 0
	}
	for _, id := range s.order {
		entry := s.entries[id]
		if entry == nil {
			continue
		}
		if !entry.renewAt.IsZero() && !now.Before(entry.renewAt) {
			if !s.renewEntry(ss, entry) {
				return false
			}
		}
		if !entry.retryAt.IsZero() && !now.Before(entry.retryAt) {
			entry.retryAt = time.Time{}
			if !s.fillPlaces(ss) {
				return false
			}
		}
	}
	return true
}

func (s *AppRealtimeSubscriber) renewEntry(ss *sessionState, entry *channelEntry) bool {
	entry.renewAt = time.Time{}
	grant, err := s.fetchGrant(entry, true)
	if err != nil {
		if entry.grant == nil || grantRemaining(entry.grant) <= 0 {
			if !s.anyOtherSubscribed(entry.name) {
				s.setState(AppRealtimeSubscriberDown)
			}
		}
		entry.renewAt = time.Now().Add(s.jitteredBackoff(entry.grantRetries))
		entry.grantRetries++
		return true
	}
	entry.grantRetries = 0
	frame := rtClientFrame{Type: rtFrameRenew, Grant: grant.Token}
	if err := ss.conn.writeJSON(frame, s.cfg.AnswerTimeout); err != nil {
		return false
	}
	entry.renewAt = s.nextRenewTime(entry)
	return true
}

func (s *AppRealtimeSubscriber) fillPlaces(ss *sessionState) bool {
	used := 0
	for _, entry := range s.entries {
		if entry.hasPlace {
			used++
		}
	}
	now := time.Now()
	for _, id := range s.order {
		entry := s.entries[id]
		if entry == nil || entry.hasPlace || (!entry.retryAt.IsZero() && now.Before(entry.retryAt)) {
			continue
		}
		if !entry.limitedUntil.IsZero() && now.Before(entry.limitedUntil) {
			entry.retryAt = entry.limitedUntil
			continue
		}
		if ss.maxSubs > 0 && used >= ss.maxSubs {
			continue
		}
		grant, err := s.fetchGrant(entry, false)
		if err != nil {
			entry.retryAt = now.Add(s.jitteredBackoff(entry.grantRetries))
			entry.grantRetries++
			continue
		}
		used++
		entry.hasPlace = true
		frame := rtClientFrame{
			Type:         rtFrameSubscribe,
			Subscription: entry.name,
			Channel:      entry.channel,
			Grant:        grant.Token,
		}
		if err := ss.conn.writeJSON(frame, s.cfg.AnswerTimeout); err != nil {
			return false
		}
	}
	return true
}

func (s *AppRealtimeSubscriber) handleSessionEnd(ss *sessionState) {
	for _, entry := range s.entries {
		entry.hasPlace = false
		entry.subscribed = false
		entry.renewAt = time.Time{}
		entry.retryAt = time.Time{}
	}
	switch ss.closeCode {
	case wsCloseRefused:
		s.invalidateAllGrants()
		s.forceFreshHello = true
		s.refusedRetries++
	case wsCloseExpired:
		s.invalidateAllGrants()
		s.forceFreshHello = true
	}
	s.setState(AppRealtimeSubscriberDown)
}

func (s *AppRealtimeSubscriber) closeGracefully(ss *sessionState) {
	timeout := defaultCloseTimeout
	if s.cfg.AnswerTimeout < timeout {
		timeout = s.cfg.AnswerTimeout
	}
	if ss.ready {
		for _, id := range s.order {
			_ = ss.conn.writeJSON(rtClientFrame{Type: rtFrameUnsubscribe, Subscription: id}, timeout)
		}
	}
	_ = ss.conn.sendClose(wsCloseNormal, "subscriber closed", timeout)
}

func (s *AppRealtimeSubscriber) nextSessionDeadline(ss *sessionState) time.Duration {
	earliest := ss.idleDeadline
	if ss.awaitingPong && (earliest.IsZero() || ss.pongDeadline.Before(earliest)) {
		earliest = ss.pongDeadline
	}
	if !ss.stableAt.IsZero() && (earliest.IsZero() || ss.stableAt.Before(earliest)) {
		earliest = ss.stableAt
	}
	for _, entry := range s.entries {
		if !entry.renewAt.IsZero() && (earliest.IsZero() || entry.renewAt.Before(earliest)) {
			earliest = entry.renewAt
		}
		if !entry.retryAt.IsZero() && (earliest.IsZero() || entry.retryAt.Before(earliest)) {
			earliest = entry.retryAt
		}
	}
	if earliest.IsZero() {
		return s.cfg.AnswerTimeout
	}
	d := time.Until(earliest)
	if d < 0 {
		return 0
	}
	return d
}

func (s *AppRealtimeSubscriber) acquireHelloGrant() (*AppRealtimeGrant, bool) {
	ordered := s.orderedEntries()
	for _, entry := range ordered {
		s.lastSeedName = entry.name
		grant, err := s.fetchGrant(entry, s.forceFreshHello)
		if err == nil {
			return grant, true
		}
		if s.ctx.Err() != nil {
			return nil, false
		}
	}
	return nil, false
}

func (s *AppRealtimeSubscriber) fetchGrant(entry *channelEntry, forceFresh bool) (*AppRealtimeGrant, error) {
	if !forceFresh && entry.grant != nil && grantRemaining(entry.grant) > grantReuseMargin {
		return entry.grant, nil
	}
	fetchCtx, cancel := context.WithTimeout(s.ctx, s.cfg.AnswerTimeout)
	defer cancel()
	grant, err := entry.getGrant(fetchCtx)
	if err != nil {
		return nil, err
	}
	if grant == nil || strings.TrimSpace(grant.Token) == "" {
		return nil, errors.New("custd: grant provider returned empty grant")
	}
	entry.grant = grant
	return grant, nil
}

func (s *AppRealtimeSubscriber) nextRenewTime(entry *channelEntry) time.Time {
	remaining := grantRemaining(entry.grant)
	if remaining <= 0 {
		delay := s.boundedBackoff(entry.grantRetries)
		entry.grantRetries++
		return time.Now().Add(delay)
	}
	wait := time.Duration(float64(remaining) * s.cfg.RenewFraction)
	return time.Now().Add(wait)
}

func (s *AppRealtimeSubscriber) orderedEntries() []*channelEntry {
	list := make([]*channelEntry, 0, len(s.order))
	for _, id := range s.order {
		if entry, ok := s.entries[id]; ok {
			list = append(list, entry)
		}
	}
	if len(list) <= 1 || s.lastSeedName == "" {
		return list
	}
	idx := -1
	for i, entry := range list {
		if entry.name == s.lastSeedName {
			idx = i
			break
		}
	}
	if idx == -1 {
		return list
	}
	start := (idx + 1) % len(list)
	return append(list[start:], list[:start]...)
}

func (s *AppRealtimeSubscriber) drainCommands(conn *wsConn, ready bool, maxSubs int) {
	for {
		select {
		case cmd := <-s.cmdCh:
			s.applyCommand(cmd, conn, ready, maxSubs)
		default:
			return
		}
	}
}

func (s *AppRealtimeSubscriber) applyCommand(cmd subCommand, conn *wsConn, ready bool, maxSubs int) {
	switch cmd.kind {
	case subCmdSubscribe:
		entry := &channelEntry{
			name:     cmd.id,
			channel:  cmd.channel,
			getGrant: cmd.grant,
		}
		s.entries[cmd.id] = entry
		s.order = append(s.order, cmd.id)
		if ready && conn != nil {
			ss := &sessionState{conn: conn, ready: ready, maxSubs: maxSubs}
			_ = s.fillPlaces(ss)
		}
		cmd.reply <- nil
	case subCmdUnsubscribe:
		if _, ok := s.entries[cmd.id]; ok {
			delete(s.entries, cmd.id)
			s.removeOrder(cmd.id)
			if ready && conn != nil {
				_ = conn.writeJSON(rtClientFrame{Type: rtFrameUnsubscribe, Subscription: cmd.id}, s.cfg.AnswerTimeout)
			}
			if !s.anySubscribed() {
				s.setState(AppRealtimeSubscriberDown)
			}
		}
		cmd.reply <- nil
	}
}

func (s *AppRealtimeSubscriber) removeOrder(id string) {
	for i, cur := range s.order {
		if cur == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			return
		}
	}
}

func (s *AppRealtimeSubscriber) invalidateAllGrants() {
	for _, entry := range s.entries {
		entry.grant = nil
	}
}

func (s *AppRealtimeSubscriber) anySubscribed() bool {
	for _, entry := range s.entries {
		if entry.subscribed {
			return true
		}
	}
	return false
}

func (s *AppRealtimeSubscriber) anyOtherSubscribed(exclude string) bool {
	for _, entry := range s.entries {
		if entry.name != exclude && entry.subscribed {
			return true
		}
	}
	return false
}

func (s *AppRealtimeSubscriber) nextReconnectDelay(limited bool) time.Duration {
	var delay time.Duration
	if limited || s.refusedRetries > maxRefusedRetries {
		delay = slowRetryDelay()
	} else {
		delay = s.jitteredBackoff(s.connectAttempts)
	}
	s.connectAttempts++
	return delay
}

func (s *AppRealtimeSubscriber) boundedBackoff(attempt int) time.Duration {
	shift := attempt
	if shift > 30 {
		shift = 30
	}
	delay := s.cfg.MinRetry
	for i := 0; i < shift; i++ {
		if delay >= s.cfg.MaxRetry/2 {
			return s.cfg.MaxRetry
		}
		delay *= 2
	}
	if delay > s.cfg.MaxRetry {
		return s.cfg.MaxRetry
	}
	return delay
}

func (s *AppRealtimeSubscriber) jitteredBackoff(attempt int) time.Duration {
	capDelay := s.boundedBackoff(attempt)
	if capDelay <= 0 {
		return 0
	}
	return time.Duration(cryptoRandInt64(int64(capDelay) + 1))
}

func slowRetryDelay() time.Duration {
	spread := maxRefusedRetryDelay - minRefusedRetryDelay
	return minRefusedRetryDelay + time.Duration(cryptoRandInt64(int64(spread)+1))
}

func cryptoRandInt64(limit int64) int64 {
	if limit <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(limit))
	if err != nil {
		return limit / 2
	}
	return n.Int64()
}

func grantRemaining(grant *AppRealtimeGrant) time.Duration {
	if grant == nil || grant.ExpiresAt.IsZero() {
		return 0
	}
	rem := time.Until(grant.ExpiresAt)
	if rem < 0 {
		return 0
	}
	return rem
}

func sleepContext(ctx context.Context, d time.Duration, cmdCh <-chan subCommand, onCmd func(subCommand)) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer stopTimer(timer)
	for {
		select {
		case <-ctx.Done():
			return false
		case cmd := <-cmdCh:
			onCmd(cmd)
		case <-timer.C:
			return true
		}
	}
}

func stopTimer(t *time.Timer) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
}
