package tetrixaidb

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"crypto/rand"
)

// mockServer is a minimal TCP server that speaks the TetrixAIDb protocol.
type mockServer struct {
	ln      net.Listener
	handler func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError)
	wg      sync.WaitGroup
	closed  chan struct{}
}

func newMockServer(t *testing.T, handler func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError)) *mockServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &mockServer{ln: ln, handler: handler, closed: make(chan struct{})}
	s.wg.Add(1)
	go s.serve(t)
	return s
}

func (s *mockServer) addr() string {
	return "tcp://" + s.ln.Addr().String()
}

func (s *mockServer) close() {
	close(s.closed)
	s.ln.Close()
	s.wg.Wait()
}

func (s *mockServer) serve(t *testing.T) {
	defer s.wg.Done()
	for {
		nc, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go s.handleConn(t, nc)
	}
}

func (s *mockServer) handleConn(t *testing.T, nc net.Conn) {
	defer s.wg.Done()
	defer nc.Close()

	// Read AUTH frame.
	raw, err := readTestFrame(nc)
	if err != nil {
		return
	}
	var auth authRequest
	json.Unmarshal(raw, &auth)

	if auth.Username == "baduser" {
		writeTestFrame(nc, authResponse{
			ProtocolVersion: "1.0",
			Status:          "error",
			Error:           &protocolError{Code: "UNAUTHENTICATED", Message: "bad credentials"},
		})
		return
	}

	writeTestFrame(nc, authResponse{ProtocolVersion: "1.0", Status: "ok"})

	// Request loop.
	for {
		raw, err := readTestFrame(nc)
		if err != nil {
			return
		}
		var env requestEnvelope
		json.Unmarshal(raw, &env)

		var payloadRaw json.RawMessage
		if b, err := json.Marshal(env.Payload); err == nil {
			payloadRaw = b
		}

		status, respPayload, respErr := s.handler(env.Op, payloadRaw)
		resp := struct {
			ProtocolVersion string          `json:"protocolVersion"`
			RequestID       string          `json:"requestId"`
			Op              string          `json:"op"`
			Status          string          `json:"status"`
			Payload         json.RawMessage `json:"payload,omitempty"`
			Error           *protocolError  `json:"error,omitempty"`
		}{
			ProtocolVersion: "1.0",
			RequestID:       env.RequestID,
			Op:              env.Op,
			Status:          status,
			Payload:         respPayload,
			Error:           respErr,
		}
		writeTestFrame(nc, resp)
	}
}

func readTestFrame(r io.Reader) (json.RawMessage, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(header)
	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return body, nil
}

func writeTestFrame(w io.Writer, v any) error {
	data, _ := json.Marshal(v)
	header := make([]byte, 4)
	binary.BigEndian.PutUint32(header, uint32(len(data)))
	w.Write(header)
	w.Write(data)
	return nil
}

func testClient(t *testing.T, addr string) *Client {
	t.Helper()
	return NewClient(Config{
		Endpoint:       addr,
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 2,
		TimeoutMs:      5000,
	})
}

// =================================================================
// Tests
// =================================================================

func TestAuth_Success(t *testing.T) {
	srv := newMockServer(t, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		return "ok", json.RawMessage(`{}`), nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	resp, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
}

func TestAuth_Failure(t *testing.T) {
	srv := newMockServer(t, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		return "ok", nil, nil
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       srv.addr(),
		Username:       "baduser",
		Password:       "wrong",
		MaxConnections: 1,
	})
	defer client.Close()

	_, err := client.Health(context.Background())
	if err == nil {
		t.Fatal("expected auth error")
	}
	var te *TetrixError
	if !errors.As(err, &te) {
		t.Fatalf("expected TetrixError, got %T: %v", err, err)
	}
	if te.Code != ErrUnauthenticated {
		t.Fatalf("expected UNAUTHENTICATED, got %s", te.Code)
	}
}

func TestIndex_RoundTrip(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		if op != "INDEX" {
			t.Errorf("expected INDEX, got %s", op)
		}

		var req IndexRequest
		json.Unmarshal(payload, &req)
		if req.Entity.Type != "code_symbol" {
			t.Errorf("expected type code_symbol, got %s", req.Entity.Type)
		}

		resp, _ := json.Marshal(IndexResponse{
			ID:               "ent-123",
			Version:          "1",
			CreatedAt:        "2026-03-05T10:00:00Z",
			WriteConsistency: ConsistencyStrong,
		})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	resp, err := client.Index(context.Background(), &IndexRequest{
		Entity: Entity{
			Type:  "code_symbol",
			Owner: "user-1",
			Name:  "main.go",
		},
		Content:          EntityContent{Text: "package main"},
		WriteConsistency: ConsistencyStrong,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "ent-123" {
		t.Errorf("expected id ent-123, got %s", resp.ID)
	}
	if resp.WriteConsistency != ConsistencyStrong {
		t.Errorf("expected strong consistency, got %s", resp.WriteConsistency)
	}
}

func TestGet_RoundTrip(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		var req GetRequest
		json.Unmarshal(payload, &req)

		resp, _ := json.Marshal(GetResponse{
			Entity: Entity{
				ID:   req.ID,
				Type: "document",
				Name: "readme.md",
			},
			Content: &EntityContent{Text: "Hello world"},
		})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	resp, err := client.Get(context.Background(), &GetRequest{
		ID:             "ent-123",
		IncludeContent: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Entity.ID != "ent-123" {
		t.Errorf("expected id ent-123, got %s", resp.Entity.ID)
	}
	if resp.Content == nil || resp.Content.Text != "Hello world" {
		t.Error("expected content text 'Hello world'")
	}
}

func TestDelete_RoundTrip(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(DeleteResponse{
			ID:        "ent-123",
			Status:    "deleted",
			DeletedAt: "2026-03-05T10:00:00Z",
		})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	resp, err := client.Delete(context.Background(), &DeleteRequest{
		ID:         "ent-123",
		DeleteMode: DeleteHard,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "deleted" {
		t.Errorf("expected status deleted, got %s", resp.Status)
	}
}

func TestUpdate_RoundTrip(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(UpdateResponse{
			ID:        "ent-123",
			Version:   "2",
			UpdatedAt: "2026-03-05T11:00:00Z",
		})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	newText := "updated text"
	resp, err := client.Update(context.Background(), &UpdateRequest{
		ID:           "ent-123",
		Patch:        &UpdatePatch{Name: "renamed.md"},
		ContentPatch: &ContentPatch{Text: &newText},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Version != "2" {
		t.Errorf("expected version 2, got %s", resp.Version)
	}
}

func TestSemanticSearch_RoundTrip(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(SemanticSearchResponse{
			Items: []SearchResultItem{
				{
					Entity: Entity{ID: "ent-1", Type: "doc", Name: "result"},
					Score:  0.95,
					Source: "vector",
				},
			},
			Total: 1,
		})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	resp, err := client.SemanticSearch(context.Background(), &SemanticSearchRequest{
		Text:    "authentication logic",
		Options: SearchOptions{TopK: 10, UseKeyword: true},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(resp.Items))
	}
	if resp.Items[0].Score != 0.95 {
		t.Errorf("expected score 0.95, got %f", resp.Items[0].Score)
	}
}

func TestIndexBatch_RoundTrip(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(IndexBatchResponse{
			Results: []IndexBatchResultItem{
				{ID: "ent-1", Version: "1", Status: "created"},
				{ID: "ent-2", Version: "1", Status: "created"},
			},
			TotalCount: 2,
		})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	resp, err := client.IndexBatch(context.Background(), &IndexBatchRequest{
		Items: []IndexBatchItem{
			{Entity: Entity{Type: "doc", Owner: "u1", Name: "a"}, Content: EntityContent{Text: "hello"}},
			{Entity: Entity{Type: "doc", Owner: "u1", Name: "b"}, Content: EntityContent{Text: "world"}},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.TotalCount != 2 {
		t.Errorf("expected 2 total, got %d", resp.TotalCount)
	}
}

func TestServerError_Propagated(t *testing.T) {
	srv := newMockServer(t, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		return "error", nil, &protocolError{
			Code:      "NOT_FOUND",
			Message:   "entity not found",
			Retryable: false,
		}
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	_, err := client.Get(context.Background(), &GetRequest{ID: "nonexistent"})
	if err == nil {
		t.Fatal("expected error")
	}
	var te *TetrixError
	if !errors.As(err, &te) {
		t.Fatalf("expected TetrixError, got %T: %v", err, err)
	}
	if te.Code != ErrNotFound {
		t.Errorf("expected NOT_FOUND, got %s", te.Code)
	}
	if te.Retryable {
		t.Error("expected non-retryable")
	}
}

func TestConcurrent_Requests(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		time.Sleep(10 * time.Millisecond)
		resp, _ := json.Marshal(HealthResponse{Status: "healthy", UptimeSeconds: 42})
		return "ok", resp, nil
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       srv.addr(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 4,
		TimeoutMs:      5000,
	})
	defer client.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := client.Health(context.Background())
			if err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		t.Errorf("concurrent request failed: %v", err)
	}
}

func TestConnectionPool_Reuse(t *testing.T) {
	connCount := 0
	var mu sync.Mutex

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			connCount++
			mu.Unlock()

			go func(c net.Conn) {
				defer c.Close()
				// AUTH
				raw, err := readTestFrame(c)
				if err != nil {
					return
				}
				_ = raw
				writeTestFrame(c, authResponse{ProtocolVersion: "1.0", Status: "ok"})
				// Serve requests
				for {
					_, err := readTestFrame(c)
					if err != nil {
						return
					}
					resp, _ := json.Marshal(HealthResponse{Status: "healthy"})
					writeTestFrame(c, struct {
						ProtocolVersion string          `json:"protocolVersion"`
						RequestID       string          `json:"requestId"`
						Op              string          `json:"op"`
						Status          string          `json:"status"`
						Payload         json.RawMessage `json:"payload"`
					}{"1.0", "1", "HEALTH", "ok", resp})
				}
			}(nc)
		}
	}()

	client := NewClient(Config{
		Endpoint:       "tcp://" + ln.Addr().String(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
	})
	defer client.Close()

	// Sequential requests on a single-connection pool should reuse the connection.
	for i := 0; i < 5; i++ {
		_, err := client.Health(context.Background())
		if err != nil {
			t.Fatalf("request %d failed: %v", i, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if connCount != 1 {
		t.Errorf("expected 1 connection, got %d", connCount)
	}
}

func TestContext_Cancellation(t *testing.T) {
	srv := newMockServer(t, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		time.Sleep(2 * time.Second)
		return "ok", nil, nil
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       srv.addr(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
	})
	defer client.Close()

	// First call will succeed (AUTH) but the handler sleeps 2s.
	// Use a short timeout so we time out waiting for pool.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := client.Health(ctx)
	// Either context error or timeout — both are acceptable.
	if err == nil {
		t.Fatal("expected timeout/cancellation error")
	}
}

func TestIAM_CreateOrg(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		if op != "CREATE_ORG" {
			t.Errorf("expected CREATE_ORG, got %s", op)
		}
		var req map[string]string
		json.Unmarshal(payload, &req)
		if req["name"] != "Acme Corp" {
			t.Errorf("expected name 'Acme Corp', got %s", req["name"])
		}
		resp, _ := json.Marshal(Organization{ID: "org-1", Name: "Acme Corp"})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	org, err := client.CreateOrg(context.Background(), "Acme Corp")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if org.ID != "org-1" || org.Name != "Acme Corp" {
		t.Errorf("unexpected org: %+v", org)
	}
}

func TestIAM_CreateUser(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(User{ID: "usr-1", Username: "alice", OrgID: "org-1", Role: "admin"})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	user, err := client.CreateUser(context.Background(), &CreateUserRequest{
		Username: "alice",
		Password: "pass123",
		OrgID:    "org-1",
		Role:     "admin",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.Username != "alice" || user.Role != "admin" {
		t.Errorf("unexpected user: %+v", user)
	}
}

func TestIAM_TeamWorkflow(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		switch op {
		case "CREATE_TEAM":
			resp, _ := json.Marshal(Team{ID: "team-1", Name: "Backend", OrgID: "org-1"})
			return "ok", resp, nil
		case "ADD_TEAM_MEMBER":
			return "ok", json.RawMessage(`{}`), nil
		case "LIST_TEAM_MEMBERS":
			resp, _ := json.Marshal(ListTeamMembersResponse{
				TeamID:  "team-1",
				Members: []TeamMember{{UserID: "usr-1", Username: "alice", Role: "member"}},
				Total:   1,
			})
			return "ok", resp, nil
		default:
			return "error", nil, &protocolError{Code: "UNKNOWN", Message: "unexpected op: " + op}
		}
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	ctx := context.Background()

	team, err := client.CreateTeam(ctx, "Backend", "org-1")
	if err != nil {
		t.Fatalf("create team: %v", err)
	}
	if team.ID != "team-1" {
		t.Errorf("unexpected team: %+v", team)
	}

	if err := client.AddTeamMember(ctx, "team-1", "usr-1", "member"); err != nil {
		t.Fatalf("add member: %v", err)
	}

	members, err := client.ListTeamMembers(ctx, "team-1")
	if err != nil {
		t.Fatalf("list members: %v", err)
	}
	if members.Total != 1 || members.Members[0].Username != "alice" {
		t.Errorf("unexpected members: %+v", members)
	}
}

func TestIAM_Permissions(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		switch op {
		case "GRANT_PERMISSION":
			return "ok", json.RawMessage(`{}`), nil
		case "LIST_PERMISSIONS":
			resp, _ := json.Marshal(ListPermissionsResponse{
				EntityID: "ent-1",
				Permissions: []Permission{
					{GranteeType: "user", GranteeID: "usr-2", Permission: "read", GrantedBy: "usr-1"},
				},
				Total: 1,
			})
			return "ok", resp, nil
		case "REVOKE_PERMISSION":
			return "ok", json.RawMessage(`{}`), nil
		default:
			return "error", nil, &protocolError{Code: "UNKNOWN", Message: "unexpected: " + op}
		}
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	ctx := context.Background()

	if err := client.GrantPermission(ctx, "ent-1", "user", "usr-2", "read"); err != nil {
		t.Fatalf("grant: %v", err)
	}

	perms, err := client.ListPermissions(ctx, "ent-1")
	if err != nil {
		t.Fatalf("list permissions: %v", err)
	}
	if perms.Total != 1 || perms.Permissions[0].GranteeID != "usr-2" {
		t.Errorf("unexpected permissions: %+v", perms)
	}

	if err := client.RevokePermission(ctx, "ent-1", "user", "usr-2"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
}

func TestClose_Idempotent(t *testing.T) {
	client := NewClient(Config{Endpoint: "tcp://localhost:9999"})
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Fatal("second close should be no-op:", err)
	}
}

func TestDeleteBatch_RoundTrip(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(DeleteBatchResponse{
			Results: []DeleteBatchResultItem{
				{ID: "ent-1", Status: "deleted"},
				{ID: "ent-2", Status: "not_found"},
			},
			FailedCount: 0,
			TotalCount:  2,
		})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	resp, err := client.DeleteBatch(context.Background(), &DeleteBatchRequest{
		IDs:        []string{"ent-1", "ent-2"},
		DeleteMode: DeleteSoft,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.TotalCount != 2 {
		t.Errorf("expected 2 total, got %d", resp.TotalCount)
	}
}

func TestMetrics_RoundTrip(t *testing.T) {
	srv := newMockServer(t, func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(MetricsResponse{
			Timestamp: "2026-03-05T10:00:00Z",
			Metrics:   MetricsData{RequestsPerSecond: 100.5, LatencyMsP50: 5.2},
		})
		return "ok", resp, nil
	})
	defer srv.close()

	client := testClient(t, srv.addr())
	defer client.Close()

	resp, err := client.Metrics(context.Background(), &MetricsRequest{Scope: "global"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Metrics.RequestsPerSecond != 100.5 {
		t.Errorf("expected 100.5 rps, got %f", resp.Metrics.RequestsPerSecond)
	}
}

// =================================================================
// TLS Tests
// =================================================================

func generateTestCert(t *testing.T) (certFile, keyFile string, tlsCert tls.Certificate) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}

	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyDER, _ := x509.MarshalECPrivateKey(key)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	cf, _ := os.CreateTemp(t.TempDir(), "cert-*.pem")
	cf.Write(certPEM)
	cf.Close()

	kf, _ := os.CreateTemp(t.TempDir(), "key-*.pem")
	kf.Write(keyPEM)
	kf.Close()

	tlsCert, _ = tls.X509KeyPair(certPEM, keyPEM)
	return cf.Name(), kf.Name(), tlsCert
}

func newTLSMockServer(t *testing.T, tlsCert tls.Certificate, handler func(op string, payload json.RawMessage) (string, json.RawMessage, *protocolError)) *mockServer {
	t.Helper()
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{tlsCert},
		MinVersion:   tls.VersionTLS12,
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", tlsCfg)
	if err != nil {
		t.Fatal(err)
	}
	s := &mockServer{ln: ln, handler: handler, closed: make(chan struct{})}
	s.wg.Add(1)
	go s.serve(t)
	return s
}

func TestTLS_WithCertFile(t *testing.T) {
	certFile, _, tlsCert := generateTestCert(t)
	srv := newTLSMockServer(t, tlsCert, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(HealthResponse{Status: "healthy", UptimeSeconds: 1})
		return "ok", resp, nil
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       "tls://" + srv.ln.Addr().String(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      5000,
		TLS:            &TLSConfig{CertFile: certFile},
	})
	defer client.Close()

	resp, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("TLS health check failed: %v", err)
	}
	if resp.Status != "healthy" {
		t.Errorf("expected healthy, got %s", resp.Status)
	}
}

func TestTLS_InsecureSkipVerify(t *testing.T) {
	_, _, tlsCert := generateTestCert(t)
	srv := newTLSMockServer(t, tlsCert, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(HealthResponse{Status: "healthy", UptimeSeconds: 1})
		return "ok", resp, nil
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       "tls://" + srv.ln.Addr().String(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      5000,
		TLS:            &TLSConfig{InsecureSkipVerify: true},
	})
	defer client.Close()

	resp, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("TLS insecure health check failed: %v", err)
	}
	if resp.Status != "healthy" {
		t.Errorf("expected healthy, got %s", resp.Status)
	}
}

func TestTLS_BadCert_Fails(t *testing.T) {
	_, _, tlsCert := generateTestCert(t)
	srv := newTLSMockServer(t, tlsCert, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		return "ok", nil, nil
	})
	defer srv.close()

	// No CertFile, no InsecureSkipVerify → self-signed cert should fail verification.
	client := NewClient(Config{
		Endpoint:       "tls://" + srv.ln.Addr().String(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      5000,
		TLS:            &TLSConfig{},
	})
	defer client.Close()

	_, err := client.Health(context.Background())
	if err == nil {
		t.Fatal("expected TLS verification error")
	}
}

func TestTLS_TCPSchemeWithTLSConfig(t *testing.T) {
	certFile, _, tlsCert := generateTestCert(t)
	srv := newTLSMockServer(t, tlsCert, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		resp, _ := json.Marshal(HealthResponse{Status: "healthy", UptimeSeconds: 1})
		return "ok", resp, nil
	})
	defer srv.close()

	// Using tcp:// scheme but with TLS config → should still use TLS.
	client := NewClient(Config{
		Endpoint:       "tcp://" + srv.ln.Addr().String(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      5000,
		TLS:            &TLSConfig{CertFile: certFile},
	})
	defer client.Close()

	resp, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("TLS via tcp:// with config failed: %v", err)
	}
	if resp.Status != "healthy" {
		t.Errorf("expected healthy, got %s", resp.Status)
	}
}

// =================================================================
// Retry Tests
// =================================================================

func TestRetry_RetryableError_EventualSuccess(t *testing.T) {
	var attempt atomic.Int32
	srv := newMockServer(t, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		n := attempt.Add(1)
		if n <= 2 {
			return "error", nil, &protocolError{Code: "RATE_LIMITED", Message: "slow down", Retryable: true}
		}
		resp, _ := json.Marshal(HealthResponse{Status: "healthy", UptimeSeconds: 1})
		return "ok", resp, nil
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       srv.addr(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 2,
		TimeoutMs:      10000,
		Retry:          &RetryConfig{MaxRetries: 3, BaseDelayMs: 10, MaxDelayMs: 50},
	})
	defer client.Close()

	resp, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("expected success after retries, got: %v", err)
	}
	if resp.Status != "healthy" {
		t.Errorf("expected healthy, got %s", resp.Status)
	}
	if attempt.Load() != 3 {
		t.Errorf("expected 3 attempts (2 retries), got %d", attempt.Load())
	}
}

func TestRetry_NonRetryable_FailsImmediately(t *testing.T) {
	var attempt atomic.Int32
	srv := newMockServer(t, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		attempt.Add(1)
		return "error", nil, &protocolError{Code: "NOT_FOUND", Message: "entity not found", Retryable: false}
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       srv.addr(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      5000,
		Retry:          &RetryConfig{MaxRetries: 3, BaseDelayMs: 10, MaxDelayMs: 50},
	})
	defer client.Close()

	_, err := client.Get(context.Background(), &GetRequest{ID: "nonexistent"})
	if err == nil {
		t.Fatal("expected error")
	}
	if attempt.Load() != 1 {
		t.Errorf("expected 1 attempt (no retry), got %d", attempt.Load())
	}
}

func TestRetry_MaxRetriesExhausted(t *testing.T) {
	var attempt atomic.Int32
	srv := newMockServer(t, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		attempt.Add(1)
		return "error", nil, &protocolError{Code: "BACKEND_UNAVAILABLE", Message: "neo4j down", Retryable: true}
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       srv.addr(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      10000,
		Retry:          &RetryConfig{MaxRetries: 2, BaseDelayMs: 10, MaxDelayMs: 50},
	})
	defer client.Close()

	_, err := client.Health(context.Background())
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	var te *TetrixError
	if !errors.As(err, &te) {
		t.Fatalf("expected TetrixError, got %T: %v", err, err)
	}
	if te.Code != ErrBackendUnavailable {
		t.Errorf("expected BACKEND_UNAVAILABLE, got %s", te.Code)
	}
	// 1 initial + 2 retries = 3 total attempts
	if attempt.Load() != 3 {
		t.Errorf("expected 3 total attempts, got %d", attempt.Load())
	}
}

func TestRetry_ContextCancellation_DuringBackoff(t *testing.T) {
	srv := newMockServer(t, func(op string, _ json.RawMessage) (string, json.RawMessage, *protocolError) {
		return "error", nil, &protocolError{Code: "RATE_LIMITED", Message: "slow down", Retryable: true}
	})
	defer srv.close()

	client := NewClient(Config{
		Endpoint:       srv.addr(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      10000,
		Retry:          &RetryConfig{MaxRetries: 10, BaseDelayMs: 5000, MaxDelayMs: 10000},
	})
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := client.Health(ctx)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected error")
	}
	if elapsed > 2*time.Second {
		t.Errorf("retry should have been interrupted by context, took %v", elapsed)
	}
}

func TestRetry_ConnectionError_RedialsConnection(t *testing.T) {
	var connCount atomic.Int32
	var reqCount atomic.Int32

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			connCount.Add(1)

			go func(c net.Conn) {
				defer c.Close()
				raw, err := readTestFrame(c)
				if err != nil {
					return
				}
				_ = raw
				writeTestFrame(c, authResponse{ProtocolVersion: "1.0", Status: "ok"})

				for {
					_, err := readTestFrame(c)
					if err != nil {
						return
					}
					n := reqCount.Add(1)
					if n == 1 {
						// First request: close the connection to simulate failure.
						c.Close()
						return
					}
					resp, _ := json.Marshal(HealthResponse{Status: "healthy"})
					writeTestFrame(c, struct {
						ProtocolVersion string          `json:"protocolVersion"`
						RequestID       string          `json:"requestId"`
						Op              string          `json:"op"`
						Status          string          `json:"status"`
						Payload         json.RawMessage `json:"payload"`
					}{"1.0", "1", "HEALTH", "ok", resp})
				}
			}(nc)
		}
	}()

	client := NewClient(Config{
		Endpoint:       "tcp://" + ln.Addr().String(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      5000,
		Retry:          &RetryConfig{MaxRetries: 3, BaseDelayMs: 50, MaxDelayMs: 200},
	})
	defer client.Close()

	resp, err := client.Health(context.Background())
	if err != nil {
		t.Fatalf("expected success after connection retry, got: %v", err)
	}
	if resp.Status != "healthy" {
		t.Errorf("expected healthy, got %s", resp.Status)
	}
	if connCount.Load() < 2 {
		t.Errorf("expected at least 2 connections (re-dial), got %d", connCount.Load())
	}
}

// =================================================================
// Connection Health Checking Tests
// =================================================================

func TestHealthCheck_DeadConnectionReplacedOnCheckout(t *testing.T) {
	var connCount atomic.Int32

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			n := connCount.Add(1)

			go func(c net.Conn, connNum int32) {
				defer c.Close()
				raw, err := readTestFrame(c)
				if err != nil {
					return
				}
				_ = raw
				writeTestFrame(c, authResponse{ProtocolVersion: "1.0", Status: "ok"})

				for {
					_, err := readTestFrame(c)
					if err != nil {
						return
					}
					resp, _ := json.Marshal(HealthResponse{Status: "healthy"})
					writeTestFrame(c, struct {
						ProtocolVersion string          `json:"protocolVersion"`
						RequestID       string          `json:"requestId"`
						Op              string          `json:"op"`
						Status          string          `json:"status"`
						Payload         json.RawMessage `json:"payload"`
					}{"1.0", "1", "HEALTH", "ok", resp})

					// First connection: close after serving one request to simulate server restart.
					if connNum == 1 {
						c.Close()
						return
					}
				}
			}(nc, n)
		}
	}()

	client := NewClient(Config{
		Endpoint:       "tcp://" + ln.Addr().String(),
		Username:       "admin",
		Password:       "secret",
		MaxConnections: 1,
		TimeoutMs:      5000,
	})
	defer client.Close()

	// First request: succeeds, connection returned to pool.
	_, err = client.Health(context.Background())
	if err != nil {
		t.Fatalf("first request failed: %v", err)
	}

	// Wait for the server to close the connection.
	time.Sleep(50 * time.Millisecond)

	// Second request: on-checkout detects dead connection, dials a new one.
	_, err = client.Health(context.Background())
	if err != nil {
		t.Fatalf("second request failed (expected transparent reconnect): %v", err)
	}

	if connCount.Load() < 2 {
		t.Errorf("expected at least 2 connections, got %d", connCount.Load())
	}
}
