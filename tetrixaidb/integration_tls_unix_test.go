//go:build integration

package tetrixaidb

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// TLS integration tests — connect to daemon over TLS with real certificates
// ---------------------------------------------------------------------------

func tlsEndpoint() string {
	host := envOr("TETRIX_HOST", "127.0.0.1")
	port := envOr("TETRIX_PORT", "7779")
	return fmt.Sprintf("tls://%s:%s", host, port)
}

func tlsCertFile() string {
	return os.Getenv("TETRIX_TLS_CERT")
}

func skipIfNoTLS(t *testing.T) {
	t.Helper()
	if tlsCertFile() == "" {
		t.Skip("TETRIX_TLS_CERT not set — TLS integration tests require a cert file")
	}
}

func superadminTLSClient(t *testing.T) *Client {
	t.Helper()
	c := NewClient(Config{
		Endpoint:       tlsEndpoint(),
		Username:       "superadmin",
		Password:       envOr("TETRIX_SUPERADMIN_PASSWORD", "e2e-test-secret"),
		MaxConnections: 2,
		TimeoutMs:      30000,
		TLS:            &TLSConfig{CertFile: tlsCertFile()},
	})
	t.Cleanup(func() { c.Close() })
	return c
}

func userTLSClient(t *testing.T, username, password string) *Client {
	t.Helper()
	c := NewClient(Config{
		Endpoint:       tlsEndpoint(),
		Username:       username,
		Password:       password,
		MaxConnections: 2,
		TimeoutMs:      30000,
		TLS:            &TLSConfig{CertFile: tlsCertFile()},
	})
	t.Cleanup(func() { c.Close() })
	return c
}

func TestIntegration_TLS_Health(t *testing.T) {
	skipIfNoTLS(t)
	c := superadminTLSClient(t)
	ctx := context.Background()

	resp, err := c.Health(ctx)
	if err != nil {
		t.Fatalf("TLS health: %v", err)
	}
	if resp.Status != "healthy" && resp.Status != "degraded" {
		t.Errorf("unexpected status: %s", resp.Status)
	}
	if resp.UptimeSeconds <= 0 {
		t.Errorf("unexpected uptime: %d", resp.UptimeSeconds)
	}
}

func TestIntegration_TLS_AuthFailure(t *testing.T) {
	skipIfNoTLS(t)
	c := NewClient(Config{
		Endpoint:       tlsEndpoint(),
		Username:       "nonexistent",
		Password:       "wrong",
		MaxConnections: 1,
		TimeoutMs:      10000,
		TLS:            &TLSConfig{CertFile: tlsCertFile()},
	})
	defer c.Close()

	_, err := c.Health(context.Background())
	if err == nil {
		t.Fatal("expected auth error over TLS")
	}
}

func TestIntegration_TLS_DataLifecycle(t *testing.T) {
	skipIfNoTLS(t)
	admin := superadminTLSClient(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("tls-%d", time.Now().UnixNano()%1_000_000)

	org, err := admin.CreateOrg(ctx, "tls-org-"+suffix)
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	username := "tls-user-" + suffix
	password := "tls-pass-" + suffix
	user, err := admin.CreateUser(ctx, &CreateUserRequest{
		Username: username,
		Password: password,
		OrgID:    org.ID,
		Role:     "admin",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	c := userTLSClient(t, username, password)

	idxResp, err := c.Index(ctx, &IndexRequest{
		Entity: Entity{
			Type:     "document",
			Owner:    user.ID,
			Name:     "tls-doc-" + suffix,
			Metadata: map[string]any{"transport": "tls"},
		},
		Content:          EntityContent{Text: "TLS integration test document"},
		WriteConsistency: ConsistencyStrong,
	})
	if err != nil {
		t.Fatalf("TLS index: %v", err)
	}
	if idxResp.ID == "" {
		t.Fatal("expected non-empty entity ID")
	}

	getResp, err := c.Get(ctx, &GetRequest{
		ID:             idxResp.ID,
		IncludeContent: true,
	})
	if err != nil {
		t.Fatalf("TLS get: %v", err)
	}
	if getResp.Entity.Name != "tls-doc-"+suffix {
		t.Errorf("expected name tls-doc-%s, got %s", suffix, getResp.Entity.Name)
	}

	delResp, err := c.Delete(ctx, &DeleteRequest{
		ID:         idxResp.ID,
		DeleteMode: DeleteSoft,
	})
	if err != nil {
		t.Fatalf("TLS delete: %v", err)
	}
	if delResp.Status != "deleted" {
		t.Errorf("expected deleted, got %s", delResp.Status)
	}

	_ = admin.DeleteUser(ctx, user.ID)
	_ = admin.DeleteOrg(ctx, org.ID)
}

func TestIntegration_TLS_WithRetry(t *testing.T) {
	skipIfNoTLS(t)
	c := NewClient(Config{
		Endpoint:       tlsEndpoint(),
		Username:       "superadmin",
		Password:       envOr("TETRIX_SUPERADMIN_PASSWORD", "e2e-test-secret"),
		MaxConnections: 2,
		TimeoutMs:      10000,
		TLS:            &TLSConfig{CertFile: tlsCertFile()},
		Retry:          &RetryConfig{MaxRetries: 2, BaseDelayMs: 100, MaxDelayMs: 500},
	})
	t.Cleanup(func() { c.Close() })

	resp, err := c.Health(context.Background())
	if err != nil {
		t.Fatalf("TLS+retry health: %v", err)
	}
	if resp.Status != "healthy" && resp.Status != "degraded" {
		t.Errorf("unexpected status: %s", resp.Status)
	}
}

// ---------------------------------------------------------------------------
// Unix socket integration tests — connect to daemon over Unix domain socket
// ---------------------------------------------------------------------------

func unixSocketPath() string {
	return os.Getenv("TETRIX_UNIX_SOCKET")
}

func skipIfNoUnixSocket(t *testing.T) {
	t.Helper()
	path := unixSocketPath()
	if path == "" {
		t.Skip("TETRIX_UNIX_SOCKET not set — Unix socket integration tests require a socket path")
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skipf("Unix socket %s does not exist", path)
	}
}

func unixEndpoint() string {
	return fmt.Sprintf("unix://%s", unixSocketPath())
}

func superadminUnixClient(t *testing.T) *Client {
	t.Helper()
	c := NewClient(Config{
		Endpoint:       unixEndpoint(),
		Username:       "superadmin",
		Password:       envOr("TETRIX_SUPERADMIN_PASSWORD", "e2e-test-secret"),
		MaxConnections: 2,
		TimeoutMs:      30000,
	})
	t.Cleanup(func() { c.Close() })
	return c
}

func userUnixClient(t *testing.T, username, password string) *Client {
	t.Helper()
	c := NewClient(Config{
		Endpoint:       unixEndpoint(),
		Username:       username,
		Password:       password,
		MaxConnections: 2,
		TimeoutMs:      30000,
	})
	t.Cleanup(func() { c.Close() })
	return c
}

func TestIntegration_Unix_Health(t *testing.T) {
	skipIfNoUnixSocket(t)
	c := superadminUnixClient(t)
	ctx := context.Background()

	resp, err := c.Health(ctx)
	if err != nil {
		t.Fatalf("Unix health: %v", err)
	}
	if resp.Status != "healthy" && resp.Status != "degraded" {
		t.Errorf("unexpected status: %s", resp.Status)
	}
	if resp.UptimeSeconds <= 0 {
		t.Errorf("unexpected uptime: %d", resp.UptimeSeconds)
	}
}

func TestIntegration_Unix_AuthFailure(t *testing.T) {
	skipIfNoUnixSocket(t)
	c := NewClient(Config{
		Endpoint:       unixEndpoint(),
		Username:       "nonexistent",
		Password:       "wrong",
		MaxConnections: 1,
		TimeoutMs:      10000,
	})
	defer c.Close()

	_, err := c.Health(context.Background())
	if err == nil {
		t.Fatal("expected auth error over Unix socket")
	}
}

func TestIntegration_Unix_DataLifecycle(t *testing.T) {
	skipIfNoUnixSocket(t)
	admin := superadminUnixClient(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("unix-%d", time.Now().UnixNano()%1_000_000)

	org, err := admin.CreateOrg(ctx, "unix-org-"+suffix)
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	username := "unix-user-" + suffix
	password := "unix-pass-" + suffix
	user, err := admin.CreateUser(ctx, &CreateUserRequest{
		Username: username,
		Password: password,
		OrgID:    org.ID,
		Role:     "admin",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	c := userUnixClient(t, username, password)

	idxResp, err := c.Index(ctx, &IndexRequest{
		Entity: Entity{
			Type:     "document",
			Owner:    user.ID,
			Name:     "unix-doc-" + suffix,
			Metadata: map[string]any{"transport": "unix"},
		},
		Content:          EntityContent{Text: "Unix socket integration test document"},
		WriteConsistency: ConsistencyStrong,
	})
	if err != nil {
		t.Fatalf("Unix index: %v", err)
	}
	if idxResp.ID == "" {
		t.Fatal("expected non-empty entity ID")
	}

	getResp, err := c.Get(ctx, &GetRequest{
		ID:             idxResp.ID,
		IncludeContent: true,
	})
	if err != nil {
		t.Fatalf("Unix get: %v", err)
	}
	if getResp.Entity.Name != "unix-doc-"+suffix {
		t.Errorf("expected name unix-doc-%s, got %s", suffix, getResp.Entity.Name)
	}

	delResp, err := c.Delete(ctx, &DeleteRequest{
		ID:         idxResp.ID,
		DeleteMode: DeleteSoft,
	})
	if err != nil {
		t.Fatalf("Unix delete: %v", err)
	}
	if delResp.Status != "deleted" {
		t.Errorf("expected deleted, got %s", delResp.Status)
	}

	_ = admin.DeleteUser(ctx, user.ID)
	_ = admin.DeleteOrg(ctx, org.ID)
}

func TestIntegration_Unix_BatchAndSearch(t *testing.T) {
	skipIfNoUnixSocket(t)
	admin := superadminUnixClient(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("uxb-%d", time.Now().UnixNano()%1_000_000)

	org, err := admin.CreateOrg(ctx, "unix-batch-org-"+suffix)
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	username := "unix-batch-" + suffix
	password := "unix-batch-pass-" + suffix
	user, err := admin.CreateUser(ctx, &CreateUserRequest{
		Username: username,
		Password: password,
		OrgID:    org.ID,
		Role:     "admin",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	c := userUnixClient(t, username, password)

	items := make([]IndexBatchItem, 3)
	for i := range items {
		items[i] = IndexBatchItem{
			Entity: Entity{
				Type:  "unix-batch",
				Owner: user.ID,
				Name:  fmt.Sprintf("ux-item-%d-%s", i, suffix),
			},
			Content: EntityContent{Text: fmt.Sprintf("unix batch content %d", i)},
		}
	}

	batchResp, err := c.IndexBatch(ctx, &IndexBatchRequest{
		Items:   items,
		Options: IndexBatchOptions{WriteConsistency: ConsistencyStrong},
	})
	if err != nil {
		t.Fatalf("Unix index batch: %v", err)
	}
	if batchResp.TotalCount != 3 {
		t.Errorf("expected 3 total, got %d", batchResp.TotalCount)
	}
	if batchResp.FailedCount != 0 {
		t.Errorf("expected 0 failures, got %d", batchResp.FailedCount)
	}

	_ = admin.DeleteUser(ctx, user.ID)
	_ = admin.DeleteOrg(ctx, org.ID)
}
