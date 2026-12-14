package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/rapidforge-io/rapidforge/database"
	"github.com/rapidforge-io/rapidforge/models"
)

func TestToggleMCPHandler(t *testing.T) {
	db := database.GetDbConn(filepath.Join(t.TempDir(), "toggle.sqlite3"))
	db.RunMigrations()
	store := models.NewModel(db)
	if store.IsMCPEnabled() {
		t.Fatal("expected MCP disabled by default")
	}

	toggle := func(value string) *httptest.ResponseRecorder {
		form := url.Values{"enabled": {value}}
		req := httptest.NewRequest(http.MethodPost, "/settings/mcp/toggle", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("user", &models.User{Role: models.AdminRole})
		toggleMCPHandler(store)(c)
		c.Writer.WriteHeaderNow()
		return w
	}

	if w := toggle("true"); w.Code != http.StatusFound {
		t.Logf("headers=%v body=%q", w.Header(), w.Body.String())
		t.Fatalf("enable status = %d", w.Code)
	}
	if !store.IsMCPEnabled() {
		t.Error("expected MCP enabled after toggle true")
	}
	if w := toggle("false"); w.Code != http.StatusFound {
		t.Fatalf("disable status = %d", w.Code)
	}
	if store.IsMCPEnabled() {
		t.Error("expected MCP disabled after toggle false")
	}
}
