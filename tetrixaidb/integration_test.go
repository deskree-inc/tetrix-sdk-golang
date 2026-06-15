//go:build integration

package tetrixaidb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func testTLSConfig() *TLSConfig {
	cert := os.Getenv("TETRIX_TLS_CERT")
	if cert == "" {
		return nil
	}
	return &TLSConfig{CertFile: cert}
}

func testEndpoint() string {
	host := envOr("TETRIX_HOST", "127.0.0.1")
	port := envOr("TETRIX_PORT", "7779")
	scheme := "tcp"
	if testTLSConfig() != nil {
		scheme = "tls"
	}
	return fmt.Sprintf("%s://%s:%s", scheme, host, port)
}

func superadminClient(t *testing.T) *Client {
	t.Helper()
	c := NewClient(Config{
		Endpoint:       testEndpoint(),
		Username:       "superadmin",
		Password:       envOr("TETRIX_SUPERADMIN_PASSWORD", "e2e-test-secret"),
		MaxConnections: 2,
		TimeoutMs:      30000,
		TLS:            testTLSConfig(),
	})
	t.Cleanup(func() { c.Close() })
	return c
}

func userClient(t *testing.T, username, password string) *Client {
	t.Helper()
	c := NewClient(Config{
		Endpoint:       testEndpoint(),
		Username:       username,
		Password:       password,
		MaxConnections: 2,
		TimeoutMs:      30000,
		TLS:            testTLSConfig(),
	})
	t.Cleanup(func() { c.Close() })
	return c
}

func uniqueSuffix() string {
	return fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000)
}

// TestIntegration_AuthFailure verifies that bad credentials are rejected.
func TestIntegration_AuthFailure(t *testing.T) {
	c := NewClient(Config{
		Endpoint:       testEndpoint(),
		Username:       "nonexistent",
		Password:       "wrong",
		MaxConnections: 1,
		TimeoutMs:      5000,
		TLS:            testTLSConfig(),
	})
	defer c.Close()

	_, err := c.Health(context.Background())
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

// TestIntegration_Health verifies the HEALTH operation.
func TestIntegration_Health(t *testing.T) {
	c := superadminClient(t)
	ctx := context.Background()

	resp, err := c.Health(ctx)
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	if resp.Status != "healthy" && resp.Status != "degraded" {
		t.Errorf("unexpected status: %s", resp.Status)
	}
	if resp.UptimeSeconds <= 0 {
		t.Errorf("unexpected uptime: %d", resp.UptimeSeconds)
	}
}

// TestIntegration_DataLifecycle tests INDEX → GET → UPDATE → DELETE.
func TestIntegration_DataLifecycle(t *testing.T) {
	admin := superadminClient(t)
	ctx := context.Background()
	suffix := uniqueSuffix()

	// Create org + user.
	org, err := admin.CreateOrg(ctx, "sdk-test-org-"+suffix)
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	username := "sdk-user-" + suffix
	password := "sdk-pass-" + suffix
	user, err := admin.CreateUser(ctx, &CreateUserRequest{
		Username: username,
		Password: password,
		OrgID:    org.ID,
		Role:     "admin",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	c := userClient(t, username, password)

	t.Run("INDEX", func(t *testing.T) {
		resp, err := c.Index(ctx, &IndexRequest{
			Entity: Entity{
				Type:     "document",
				Owner:    user.ID,
				Name:     "test-doc-" + suffix,
				Metadata: map[string]any{"lang": "go"},
			},
			Content:          EntityContent{Text: "Go SDK integration test content"},
			WriteConsistency: ConsistencyStrong,
		})
		if err != nil {
			t.Fatalf("index: %v", err)
		}
		if resp.ID == "" {
			t.Fatal("expected non-empty entity ID")
		}

		t.Run("GET", func(t *testing.T) {
			getResp, err := c.Get(ctx, &GetRequest{
				ID:               resp.ID,
				IncludeContent:   true,
				IncludeRelations: true,
			})
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			if getResp.Entity.Name != "test-doc-"+suffix {
				t.Errorf("expected name test-doc-%s, got %s", suffix, getResp.Entity.Name)
			}
			if getResp.Entity.Type != "document" {
				t.Errorf("expected type document, got %s", getResp.Entity.Type)
			}
		})

		t.Run("UPDATE", func(t *testing.T) {
			updResp, err := c.Update(ctx, &UpdateRequest{
				ID:    resp.ID,
				Patch: &UpdatePatch{Name: "renamed-doc-" + suffix},
			})
			if err != nil {
				t.Fatalf("update: %v", err)
			}
			if updResp.Version == resp.Version {
				t.Error("expected version bump after update")
			}

			// Verify the update.
			getResp, err := c.Get(ctx, &GetRequest{ID: resp.ID})
			if err != nil {
				t.Fatalf("get after update: %v", err)
			}
			if getResp.Entity.Name != "renamed-doc-"+suffix {
				t.Errorf("expected renamed name, got %s", getResp.Entity.Name)
			}
		})

		t.Run("DELETE_soft", func(t *testing.T) {
			delResp, err := c.Delete(ctx, &DeleteRequest{
				ID:         resp.ID,
				DeleteMode: DeleteSoft,
			})
			if err != nil {
				t.Fatalf("soft delete: %v", err)
			}
			if delResp.Status != "deleted" {
				t.Errorf("expected status deleted, got %s", delResp.Status)
			}
		})
	})
}

// TestIntegration_IndexBatch tests batch indexing.
func TestIntegration_IndexBatch(t *testing.T) {
	admin := superadminClient(t)
	ctx := context.Background()
	suffix := uniqueSuffix()

	org, err := admin.CreateOrg(ctx, "sdk-batch-org-"+suffix)
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	username := "sdk-batch-user-" + suffix
	password := "sdk-batch-pass-" + suffix
	user, err := admin.CreateUser(ctx, &CreateUserRequest{
		Username: username,
		Password: password,
		OrgID:    org.ID,
		Role:     "admin",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	c := userClient(t, username, password)

	items := make([]IndexBatchItem, 5)
	for i := range items {
		items[i] = IndexBatchItem{
			Entity: Entity{
				Type:  "batch-item",
				Owner: user.ID,
				Name:  fmt.Sprintf("item-%d-%s", i, suffix),
			},
			Content: EntityContent{Text: fmt.Sprintf("batch content %d", i)},
		}
	}

	resp, err := c.IndexBatch(ctx, &IndexBatchRequest{
		Items:   items,
		Options: IndexBatchOptions{WriteConsistency: ConsistencyStrong},
	})
	if err != nil {
		t.Fatalf("index batch: %v", err)
	}
	if resp.TotalCount != 5 {
		t.Errorf("expected 5 total, got %d", resp.TotalCount)
	}
	if resp.FailedCount != 0 {
		t.Errorf("expected 0 failures, got %d", resp.FailedCount)
	}

	// Verify a random item via GET.
	if len(resp.Results) > 0 {
		getResp, err := c.Get(ctx, &GetRequest{ID: resp.Results[0].ID, IncludeContent: true})
		if err != nil {
			t.Fatalf("get batch item: %v", err)
		}
		if getResp.Entity.Type != "batch-item" {
			t.Errorf("expected type batch-item, got %s", getResp.Entity.Type)
		}
	}
}

// TestIntegration_IAM_Orgs tests org CRUD.
func TestIntegration_IAM_Orgs(t *testing.T) {
	admin := superadminClient(t)
	ctx := context.Background()
	suffix := uniqueSuffix()

	org, err := admin.CreateOrg(ctx, "iam-org-"+suffix)
	if err != nil {
		t.Fatalf("create org: %v", err)
	}
	if org.ID == "" || org.Name != "iam-org-"+suffix {
		t.Fatalf("unexpected org: %+v", org)
	}

	t.Run("GetOrg", func(t *testing.T) {
		got, err := admin.GetOrg(ctx, org.ID)
		if err != nil {
			t.Fatalf("get org: %v", err)
		}
		if got.Name != org.Name {
			t.Errorf("expected name %s, got %s", org.Name, got.Name)
		}
	})

	t.Run("UpdateOrg", func(t *testing.T) {
		updated, err := admin.UpdateOrg(ctx, org.ID, "renamed-"+suffix)
		if err != nil {
			t.Fatalf("update org: %v", err)
		}
		if updated.Name != "renamed-"+suffix {
			t.Errorf("expected renamed, got %s", updated.Name)
		}
	})

	t.Run("ListOrgs", func(t *testing.T) {
		list, err := admin.ListOrgs(ctx)
		if err != nil {
			t.Fatalf("list orgs: %v", err)
		}
		if list.Total == 0 {
			t.Error("expected at least 1 org")
		}
	})

	t.Run("DeleteOrg", func(t *testing.T) {
		if err := admin.DeleteOrg(ctx, org.ID); err != nil {
			t.Fatalf("delete org: %v", err)
		}
	})
}

// TestIntegration_IAM_UsersTeams tests user and team management.
func TestIntegration_IAM_UsersTeams(t *testing.T) {
	admin := superadminClient(t)
	ctx := context.Background()
	suffix := uniqueSuffix()

	org, err := admin.CreateOrg(ctx, "iam-ut-org-"+suffix)
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	// CREATE_USER
	user, err := admin.CreateUser(ctx, &CreateUserRequest{
		Username: "iam-user-" + suffix,
		Password: "pass-" + suffix,
		OrgID:    org.ID,
		Role:     "member",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if user.Username != "iam-user-"+suffix {
		t.Errorf("expected username iam-user-%s, got %s", suffix, user.Username)
	}

	t.Run("GetUser", func(t *testing.T) {
		got, err := admin.GetUser(ctx, user.ID)
		if err != nil {
			t.Fatalf("get user: %v", err)
		}
		if got.Username != user.Username {
			t.Errorf("expected %s, got %s", user.Username, got.Username)
		}
	})

	t.Run("ListUsers", func(t *testing.T) {
		list, err := admin.ListUsers(ctx, org.ID)
		if err != nil {
			t.Fatalf("list users: %v", err)
		}
		if list.Total == 0 {
			t.Error("expected at least 1 user")
		}
	})

	// CREATE_TEAM
	team, err := admin.CreateTeam(ctx, "iam-team-"+suffix, org.ID)
	if err != nil {
		t.Fatalf("create team: %v", err)
	}

	t.Run("AddListRemoveTeamMember", func(t *testing.T) {
		if err := admin.AddTeamMember(ctx, team.ID, user.ID, "member"); err != nil {
			t.Fatalf("add member: %v", err)
		}

		members, err := admin.ListTeamMembers(ctx, team.ID)
		if err != nil {
			t.Fatalf("list members: %v", err)
		}
		if members.Total != 1 {
			t.Errorf("expected 1 member, got %d", members.Total)
		}

		if err := admin.RemoveTeamMember(ctx, team.ID, user.ID); err != nil {
			t.Fatalf("remove member: %v", err)
		}
	})

	// Cleanup
	_ = admin.DeleteTeam(ctx, team.ID)
	_ = admin.DeleteUser(ctx, user.ID)
	_ = admin.DeleteOrg(ctx, org.ID)
}

// TestIntegration_IAM_Permissions tests permission grant/revoke/list.
func TestIntegration_IAM_Permissions(t *testing.T) {
	admin := superadminClient(t)
	ctx := context.Background()
	suffix := uniqueSuffix()

	org, err := admin.CreateOrg(ctx, "perm-org-"+suffix)
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	userA, err := admin.CreateUser(ctx, &CreateUserRequest{
		Username: "perm-a-" + suffix,
		Password: "pass-" + suffix,
		OrgID:    org.ID,
		Role:     "admin",
	})
	if err != nil {
		t.Fatalf("create user A: %v", err)
	}

	userB, err := admin.CreateUser(ctx, &CreateUserRequest{
		Username: "perm-b-" + suffix,
		Password: "pass-" + suffix,
		OrgID:    org.ID,
		Role:     "member",
	})
	if err != nil {
		t.Fatalf("create user B: %v", err)
	}

	// User A indexes an entity.
	clientA := userClient(t, "perm-a-"+suffix, "pass-"+suffix)
	idxResp, err := clientA.Index(ctx, &IndexRequest{
		Entity: Entity{
			Type:  "perm-test",
			Owner: userA.ID,
			Name:  "shared-doc-" + suffix,
		},
		Content:          EntityContent{Text: "permission test"},
		WriteConsistency: ConsistencyStrong,
	})
	if err != nil {
		t.Fatalf("index: %v", err)
	}

	// Grant read to user B.
	if err := clientA.GrantPermission(ctx, idxResp.ID, "user", userB.ID, "read"); err != nil {
		t.Fatalf("grant: %v", err)
	}

	// List permissions.
	perms, err := clientA.ListPermissions(ctx, idxResp.ID)
	if err != nil {
		t.Fatalf("list permissions: %v", err)
	}
	found := false
	for _, p := range perms.Permissions {
		if p.GranteeID == userB.ID && p.Permission == "read" {
			found = true
		}
	}
	if !found {
		t.Error("expected to find read permission for user B")
	}

	// User B can now GET the entity.
	clientB := userClient(t, "perm-b-"+suffix, "pass-"+suffix)
	getResp, err := clientB.Get(ctx, &GetRequest{ID: idxResp.ID})
	if err != nil {
		t.Fatalf("user B get: %v", err)
	}
	if getResp.Entity.ID != idxResp.ID {
		t.Errorf("expected entity %s, got %s", idxResp.ID, getResp.Entity.ID)
	}

	// Revoke and verify user B can no longer see it.
	if err := clientA.RevokePermission(ctx, idxResp.ID, "user", userB.ID); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	_, err = clientB.Get(ctx, &GetRequest{ID: idxResp.ID})
	if err == nil {
		t.Fatal("expected error after permission revoked")
	}

	// Cleanup
	_ = admin.DeleteUser(ctx, userA.ID)
	_ = admin.DeleteUser(ctx, userB.ID)
	_ = admin.DeleteOrg(ctx, org.ID)
}

// TestIntegration_NotFound verifies NOT_FOUND errors.
func TestIntegration_NotFound(t *testing.T) {
	c := superadminClient(t)
	ctx := context.Background()

	_, err := c.Get(ctx, &GetRequest{ID: "nonexistent-entity-id"})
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
}

// TestIntegration_RetryOnBackendError verifies the retry logic against a real daemon.
// The daemon may return BACKEND_UNAVAILABLE or similar transient errors; the retry
// config should handle them transparently. This test at minimum proves the retry
// config integrates cleanly with real protocol exchanges.
func TestIntegration_RetryConfig(t *testing.T) {
	c := NewClient(Config{
		Endpoint:       testEndpoint(),
		Username:       "superadmin",
		Password:       envOr("TETRIX_SUPERADMIN_PASSWORD", "e2e-test-secret"),
		MaxConnections: 2,
		TimeoutMs:      30000,
		TLS:            testTLSConfig(),
		Retry:          &RetryConfig{MaxRetries: 2, BaseDelayMs: 100, MaxDelayMs: 500},
	})
	t.Cleanup(func() { c.Close() })

	ctx := context.Background()

	resp, err := c.Health(ctx)
	if err != nil {
		t.Fatalf("health with retry config: %v", err)
	}
	if resp.Status != "healthy" && resp.Status != "degraded" {
		t.Errorf("unexpected status: %s", resp.Status)
	}

	// Also verify a NOT_FOUND does NOT trigger retry (non-retryable).
	_, err = c.Get(ctx, &GetRequest{ID: "nonexistent-retry-test"})
	if err == nil {
		t.Fatal("expected NOT_FOUND error")
	}
	var te *TetrixError
	if !errors.As(err, &te) {
		t.Fatalf("expected TetrixError, got %T: %v", err, err)
	}
	if te.Code != ErrNotFound {
		t.Errorf("expected NOT_FOUND, got %s", te.Code)
	}
}
