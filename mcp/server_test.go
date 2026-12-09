package mcp

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/rapidforge-io/rapidforge/database"
	"github.com/rapidforge-io/rapidforge/models"
)

func TestWebhookAuthConfig(t *testing.T) {
	tests := []struct {
		name    string
		input   *models.WebhookAuthConfig
		want    string
		wantErr bool
	}{
		{"absent", nil, "", false},
		{"disabled", &models.WebhookAuthConfig{Enabled: false}, `{"enabled":false,"tokens":[]}`, false},
		{"enabled", &models.WebhookAuthConfig{Enabled: true, Tokens: []string{"test2"}}, `{"enabled":true,"tokens":["test2"]}`, false},
		{"tokens trimmed", &models.WebhookAuthConfig{Enabled: true, Tokens: []string{" a ", "", "  "}}, `{"enabled":true,"tokens":["a"]}`, false},
		{"enabled without token", &models.WebhookAuthConfig{Enabled: true}, "", true},
		{"enabled with blank tokens", &models.WebhookAuthConfig{Enabled: true, Tokens: []string{"", " "}}, "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := webhookAuthConfig(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("webhookAuthConfig() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("webhookAuthConfig() unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("webhookAuthConfig() = %q, want %q", got, tc.want)
			}
		})
	}
}

// create works through the real handlers, read reads the rows back.
func TestMCPCreateThenRead(t *testing.T) {
	db := database.GetDbConn(filepath.Join(t.TempDir(), "mcp.sqlite3"))
	db.RunMigrations()
	s := NewServer(models.NewModel(db))
	call := func(name string, args any) (any, error) {
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatalf("marshal args: %v", err)
		}
		params, err := json.Marshal(map[string]any{"name": name, "arguments": json.RawMessage(raw)})
		if err != nil {
			t.Fatalf("marshal params: %v", err)
		}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("mcpToken", &models.MCPToken{Scopes: models.NormalizeMCPScopes(nil)})
		return s.callTool(c, params)
	}

	if _, err := call("rapidforge_create_block", map[string]any{"name": "read test"}); err != nil {
		t.Fatalf("create block: %v", err)
	}
	blockID := int64(1)

	_, err := call("rapidforge_create_endpoint", map[string]any{
		"blockId": blockID, "name": "secure", "path": "secure-read", "method": "GET", "programType": "mruby",
		"code": "puts \"hello\"\n",
		"env":  map[string]string{"A": "1"},
		"authConfig": map[string]any{
			"enabled": true,
			"tokens":  []string{"test2"},
		},
		"onFailScript": "puts 1", "onFailScriptType": "mruby", "onFailEnabled": true,
	})
	if err != nil {
		t.Fatalf("create endpoint: %v", err)
	}

	if _, err := call("rapidforge_create_page", map[string]any{
		"blockId": blockID, "name": "p", "path": "read-page", "protected": true,
		"htmlOutput": "<h1>hi</h1>",
	}); err != nil {
		t.Fatalf("create page: %v", err)
	}

	if _, err := call("rapidforge_create_cronjob", map[string]any{
		"blockId": blockID, "name": "job", "cron": "* * * * *", "programType": "mruby",
		"code":         "puts 2\n",
		"onFailScript": "puts 3", "onFailScriptType": "mruby", "onFailEnabled": true,
	}); err != nil {
		t.Fatalf("create cronjob: %v", err)
	}

	t.Run("get endpoint by path", func(t *testing.T) {
		got, err := call("rapidforge_get_endpoint", map[string]any{"path": "/webhook/secure-read"})
		if err != nil {
			t.Fatalf("get endpoint: %v", err)
		}
		endpoint := got.(gin.H)
		if endpoint["code"] != "puts \"hello\"\n" {
			t.Errorf("code = %v", endpoint["code"])
		}
		if endpoint["method"] != "GET" || endpoint["programType"] != "mruby" || endpoint["active"] != true {
			t.Errorf("settings = %v", endpoint)
		}
		auth := endpoint["authConfig"].(*models.WebhookAuthConfig)
		if !auth.Enabled || len(auth.Tokens) != 1 || auth.Tokens[0] != "test2" {
			t.Errorf("authConfig = %+v", auth)
		}
		if endpoint["onFailScript"] != "puts 1" || endpoint["onFailEnabled"] != true {
			t.Errorf("on fail = %v", endpoint)
		}
	})

	t.Run("list endpoints", func(t *testing.T) {
		got, err := call("rapidforge_list_endpoints", map[string]any{"blockId": blockID})
		if err != nil {
			t.Fatalf("list endpoints: %v", err)
		}
		endpoints := got.(gin.H)["endpoints"].([]gin.H)
		if len(endpoints) != 1 || endpoints[0]["path"] != "secure-read" {
			t.Errorf("endpoints = %v", endpoints)
		}
	})

	t.Run("get page by path", func(t *testing.T) {
		got, err := call("rapidforge_get_page", map[string]any{"path": "read-page"})
		if err != nil {
			t.Fatalf("get page: %v", err)
		}
		page := got.(gin.H)
		if page["htmlOutput"] != "<h1>hi</h1>" || page["protected"] != true {
			t.Errorf("page = %v", page)
		}
		canvas, ok := page["canvasState"].(models.JSONRawString)
		if !ok || canvas["root"] == nil {
			t.Errorf("canvasState = %v", page["canvasState"])
		}
	})

	t.Run("list pages", func(t *testing.T) {
		got, err := call("rapidforge_list_pages", map[string]any{"blockId": blockID})
		if err != nil {
			t.Fatalf("list pages: %v", err)
		}
		if pages := got.(gin.H)["pages"].([]gin.H); len(pages) != 1 || pages[0]["path"] != "read-page" {
			t.Errorf("pages = %v", pages)
		}
	})

	t.Run("get cronjob", func(t *testing.T) {
		got, err := call("rapidforge_list_cronjobs", map[string]any{"blockId": blockID})
		if err != nil {
			t.Fatalf("list cronjobs: %v", err)
		}
		listed := got.(gin.H)["cronjobs"].([]gin.H)
		if len(listed) != 1 || listed[0]["cron"] != "* * * * *" {
			t.Fatalf("cronjobs = %v", listed)
		}

		got, err = call("rapidforge_get_cronjob", map[string]any{"cronjobId": listed[0]["id"]})
		if err != nil {
			t.Fatalf("get cronjob: %v", err)
		}
		job := got.(gin.H)
		if job["code"] != "puts 2\n" || job["onFailScript"] != "puts 3" {
			t.Errorf("cronjob = %v", job)
		}
	})

	t.Run("missing endpoint", func(t *testing.T) {
		if _, err := call("rapidforge_get_endpoint", map[string]any{"path": "nope"}); err == nil {
			t.Error("expected error for missing endpoint")
		}
	})

	t.Run("read scope required", func(t *testing.T) {
		readOnly, err := json.Marshal(map[string]any{
			"name":      "rapidforge_get_endpoint",
			"arguments": json.RawMessage(`{"path":"secure-read"}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("mcpToken", &models.MCPToken{Scopes: "blocks:read"})
		if _, err := s.callTool(c, readOnly); err == nil {
			t.Error("expected scope error for token without webhooks read or write")
		}
	})
}
