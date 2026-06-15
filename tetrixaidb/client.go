package tetrixaidb

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"crypto/rand"
	"encoding/hex"
	mrand "math/rand/v2"
)

const protocolVersion = "1.0"

// Client is a thread-safe TetrixAIDb client with connection pooling.
// All public methods are safe for concurrent use.
type Client struct {
	cfg    Config
	pool   chan *conn
	mu     sync.Mutex
	active int
	closed atomic.Bool

	healthStop chan struct{}
	healthWg   sync.WaitGroup
}

type conn struct {
	nc net.Conn
	mu sync.Mutex
}

// NewClient creates a new TetrixAIDb client. Connections are established
// lazily on the first request. Call Close when done to release resources.
func NewClient(cfg Config) *Client {
	cfg.applyDefaults()
	c := &Client{
		cfg:  cfg,
		pool: make(chan *conn, cfg.MaxConnections),
	}

	if cfg.HealthCheckIntervalMs > 0 {
		c.healthStop = make(chan struct{})
		c.healthWg.Add(1)
		go c.backgroundHealthCheck()
	}

	return c
}

// Close releases all pooled connections. After Close, all methods return an error.
func (c *Client) Close() error {
	if !c.closed.CompareAndSwap(false, true) {
		return nil
	}

	if c.healthStop != nil {
		close(c.healthStop)
		c.healthWg.Wait()
	}

	close(c.pool)
	for cn := range c.pool {
		cn.nc.Close()
	}
	return nil
}

func (c *Client) getConn(ctx context.Context) (*conn, error) {
	if c.closed.Load() {
		return nil, newError(ErrConnectionError, "client is closed", false)
	}

	// Fast path: grab an idle connection.
	select {
	case cn, ok := <-c.pool:
		if !ok {
			return nil, newError(ErrConnectionError, "client is closed", false)
		}
		if c.isConnAlive(cn) {
			return cn, nil
		}
		cn.nc.Close()
		c.mu.Lock()
		c.active--
		c.mu.Unlock()
		// Fall through to create a new connection.
	default:
	}

	// Try to create a new connection if under the limit.
	c.mu.Lock()
	if c.active < c.cfg.MaxConnections {
		c.active++
		c.mu.Unlock()
		cn, err := c.dial(ctx)
		if err != nil {
			c.mu.Lock()
			c.active--
			c.mu.Unlock()
			return nil, err
		}
		return cn, nil
	}
	c.mu.Unlock()

	// At capacity — wait for an idle connection.
	select {
	case cn, ok := <-c.pool:
		if !ok {
			return nil, newError(ErrConnectionError, "client is closed", false)
		}
		if c.isConnAlive(cn) {
			return cn, nil
		}
		cn.nc.Close()
		c.mu.Lock()
		c.active--
		c.mu.Unlock()
		// Dial a replacement.
		c.mu.Lock()
		c.active++
		c.mu.Unlock()
		cn2, err := c.dial(ctx)
		if err != nil {
			c.mu.Lock()
			c.active--
			c.mu.Unlock()
			return nil, err
		}
		return cn2, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// isConnAlive performs on-checkout validation: set a very short read deadline,
// attempt a 1-byte read. If the connection is alive, we expect a timeout (no data).
// If the server closed the connection, we get EOF.
func (c *Client) isConnAlive(cn *conn) bool {
	cn.nc.SetReadDeadline(time.Now().Add(1 * time.Millisecond))
	buf := make([]byte, 1)
	_, err := cn.nc.Read(buf)
	cn.nc.SetReadDeadline(time.Time{})

	if err == nil {
		// Got unexpected data — connection is in unknown state.
		return false
	}
	if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
		return true // Timeout = no data waiting = connection is alive.
	}
	return false // EOF or other error = connection is dead.
}

func (c *Client) putConn(cn *conn, healthy bool) {
	if !healthy || c.closed.Load() {
		cn.nc.Close()
		c.mu.Lock()
		c.active--
		c.mu.Unlock()
		return
	}

	select {
	case c.pool <- cn:
	default:
		cn.nc.Close()
		c.mu.Lock()
		c.active--
		c.mu.Unlock()
	}
}

func (c *Client) dial(ctx context.Context) (*conn, error) {
	u, err := url.Parse(c.cfg.Endpoint)
	if err != nil {
		return nil, newError(ErrConnectionError, fmt.Sprintf("invalid endpoint: %v", err), false)
	}

	var nc net.Conn

	switch u.Scheme {
	case "unix":
		var d net.Dialer
		nc, err = d.DialContext(ctx, "unix", u.Path)

	case "tls":
		tlsCfg, tlsErr := c.buildTLSConfig()
		if tlsErr != nil {
			return nil, tlsErr
		}
		host := u.Host
		if host == "" {
			host = "localhost:7779"
		}
		var d net.Dialer
		plainConn, dialErr := d.DialContext(ctx, "tcp", host)
		if dialErr != nil {
			err = dialErr
			break
		}
		hostname, _, _ := net.SplitHostPort(host)
		tlsCfg.ServerName = hostname
		tlsConn := tls.Client(plainConn, tlsCfg)
		if handshakeErr := tlsConn.HandshakeContext(ctx); handshakeErr != nil {
			plainConn.Close()
			return nil, newError(ErrConnectionError, fmt.Sprintf("TLS handshake failed: %v", handshakeErr), true)
		}
		nc = tlsConn

	case "tcp", "":
		if c.cfg.TLS != nil {
			tlsCfg, tlsErr := c.buildTLSConfig()
			if tlsErr != nil {
				return nil, tlsErr
			}
			host := u.Host
			if host == "" {
				host = "localhost:7779"
			}
			var d net.Dialer
			plainConn, dialErr := d.DialContext(ctx, "tcp", host)
			if dialErr != nil {
				err = dialErr
				break
			}
			hostname, _, _ := net.SplitHostPort(host)
			tlsCfg.ServerName = hostname
			tlsConn := tls.Client(plainConn, tlsCfg)
			if handshakeErr := tlsConn.HandshakeContext(ctx); handshakeErr != nil {
				plainConn.Close()
				return nil, newError(ErrConnectionError, fmt.Sprintf("TLS handshake failed: %v", handshakeErr), true)
			}
			nc = tlsConn
		} else {
			host := u.Host
			if host == "" {
				host = "localhost:7779"
			}
			var d net.Dialer
			nc, err = d.DialContext(ctx, "tcp", host)
		}

	default:
		return nil, newError(ErrConnectionError, fmt.Sprintf("unsupported scheme %q", u.Scheme), false)
	}
	if err != nil {
		return nil, newError(ErrConnectionError, fmt.Sprintf("dial failed: %v", err), true)
	}

	cn := &conn{nc: nc}

	if authErr := c.authenticate(cn); authErr != nil {
		nc.Close()
		return nil, authErr
	}
	return cn, nil
}

func (c *Client) buildTLSConfig() (*tls.Config, *TetrixError) {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	tlsCfg := c.cfg.TLS
	if tlsCfg == nil {
		return cfg, nil
	}

	cfg.InsecureSkipVerify = tlsCfg.InsecureSkipVerify

	if tlsCfg.CertFile != "" {
		caCert, err := os.ReadFile(tlsCfg.CertFile)
		if err != nil {
			return nil, newError(ErrConnectionError, fmt.Sprintf("read CA cert: %v", err), false)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caCert) {
			return nil, newError(ErrConnectionError, "failed to parse CA certificate", false)
		}
		cfg.RootCAs = pool
	}

	return cfg, nil
}

func (c *Client) authenticate(cn *conn) error {
	req := authRequest{
		ProtocolVersion: protocolVersion,
		Op:              "AUTH",
		Username:        c.cfg.Username,
		Password:        c.cfg.Password,
	}

	if err := writeFrame(cn.nc, req); err != nil {
		return newError(ErrConnectionError, fmt.Sprintf("auth write failed: %v", err), true)
	}

	raw, err := readFrame(cn.nc, c.cfg.MaxFrameSize)
	if err != nil {
		return newError(ErrConnectionError, fmt.Sprintf("auth read failed: %v", err), true)
	}

	var resp authResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return newError(ErrConnectionError, fmt.Sprintf("auth decode failed: %v", err), false)
	}

	if resp.Status != "ok" {
		return newProtocolError(resp.Error)
	}
	return nil
}

// request sends a single request and returns the decoded payload.
// If retry is configured, retryable errors trigger automatic retry with backoff.
func (c *Client) request(ctx context.Context, op string, payload any) (json.RawMessage, error) {
	if c.cfg.Retry != nil {
		return c.requestWithRetry(ctx, op, payload)
	}
	return c.doRequest(ctx, op, payload)
}

func (c *Client) doRequest(ctx context.Context, op string, payload any) (json.RawMessage, error) {
	cn, err := c.getConn(ctx)
	if err != nil {
		return nil, err
	}

	healthy := true
	defer func() { c.putConn(cn, healthy) }()

	if c.cfg.TimeoutMs > 0 {
		deadline := time.Now().Add(time.Duration(c.cfg.TimeoutMs) * time.Millisecond)
		cn.nc.SetDeadline(deadline)
		defer cn.nc.SetDeadline(time.Time{})
	}

	envelope := requestEnvelope{
		ProtocolVersion: protocolVersion,
		RequestID:       generateRequestID(),
		Op:              op,
		Payload:         payload,
	}

	cn.mu.Lock()
	writeErr := writeFrame(cn.nc, envelope)
	if writeErr != nil {
		cn.mu.Unlock()
		healthy = false
		return nil, newError(ErrConnectionError, fmt.Sprintf("write failed: %v", writeErr), true)
	}

	raw, readErr := readFrame(cn.nc, c.cfg.MaxFrameSize)
	cn.mu.Unlock()

	if readErr != nil {
		healthy = false
		return nil, newError(ErrConnectionError, fmt.Sprintf("read failed: %v", readErr), true)
	}

	var resp responseEnvelope
	if err := json.Unmarshal(raw, &resp); err != nil {
		healthy = false
		return nil, newError(ErrInternal, fmt.Sprintf("decode response failed: %v", err), false)
	}

	if resp.Status == "error" {
		return nil, newProtocolError(resp.Error)
	}

	return resp.Payload, nil
}

func (c *Client) requestWithRetry(ctx context.Context, op string, payload any) (json.RawMessage, error) {
	rc := c.cfg.Retry
	var lastErr error

	for attempt := 0; attempt <= rc.MaxRetries; attempt++ {
		if attempt > 0 {
			delay := c.retryDelay(attempt, rc)
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		result, err := c.doRequest(ctx, op, payload)
		if err == nil {
			return result, nil
		}

		lastErr = err

		te, ok := err.(*TetrixError)
		if !ok || !c.isRetryable(te) {
			return nil, err
		}
	}

	return nil, lastErr
}

func (c *Client) isRetryable(te *TetrixError) bool {
	switch te.Code {
	case ErrRateLimited, ErrBackendUnavailable, ErrConnectionError:
		return true
	default:
		return te.Retryable
	}
}

func (c *Client) retryDelay(attempt int, rc *RetryConfig) time.Duration {
	base := float64(rc.BaseDelayMs) * math.Pow(2, float64(attempt-1))
	if base > float64(rc.MaxDelayMs) {
		base = float64(rc.MaxDelayMs)
	}
	jittered := base * mrand.Float64()
	return time.Duration(jittered) * time.Millisecond
}

// backgroundHealthCheck periodically probes idle connections and discards dead ones.
func (c *Client) backgroundHealthCheck() {
	defer c.healthWg.Done()
	interval := time.Duration(c.cfg.HealthCheckIntervalMs) * time.Millisecond
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-c.healthStop:
			return
		case <-ticker.C:
			c.probeIdleConnections()
		}
	}
}

func (c *Client) probeIdleConnections() {
	var checked []*conn
	// Drain all idle connections for checking.
	for {
		select {
		case cn, ok := <-c.pool:
			if !ok {
				return
			}
			checked = append(checked, cn)
		default:
			goto check
		}
	}
check:
	for _, cn := range checked {
		if c.isConnAlive(cn) {
			c.putConn(cn, true)
		} else {
			cn.nc.Close()
			c.mu.Lock()
			c.active--
			c.mu.Unlock()
		}
	}
}

// RawRequest sends a request with the given operation and payload, returning
// the raw JSON response payload. This is the low-level escape hatch used by
// RemoteDispatcher to forward arbitrary operations without typed wrappers.
func (c *Client) RawRequest(ctx context.Context, op string, payload any) (json.RawMessage, error) {
	return c.request(ctx, op, payload)
}

func generateRequestID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}
