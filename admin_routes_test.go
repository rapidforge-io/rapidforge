package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rapidforge-io/rapidforge/database"
	"github.com/rapidforge-io/rapidforge/models"
	"github.com/rapidforge-io/rapidforge/services"
)

func TestAdminOnlyAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := database.GetDbConn(filepath.Join(t.TempDir(), "admin.sqlite3"))
	db.RunMigrations()
	store := models.NewModel(db)
	services.SetupService(store)
	if err := store.SetMCPEnabled(false); err != nil {
		t.Fatal(err)
	}
	defer store.SetMCPEnabled(false)

	suffix := time.Now().Format("150405.000000")
	adminName, memberName := "admin-"+suffix, "member-"+suffix
	if err := store.InsertUser(&models.User{Username: adminName, PasswordHash: "pw", Role: models.AdminRole}); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertUser(&models.User{Username: memberName, PasswordHash: "pw", Role: "user"}); err != nil {
		t.Fatal(err)
	}
	admin, err := store.GetUserByUsername(adminName)
	if err != nil {
		t.Fatal(err)
	}
	member, err := store.GetUserByUsername(memberName)
	if err != nil {
		t.Fatal(err)
	}

	svc := services.GetLoginService()
	adminCookie, err := svc.Login(adminName, "pw")
	if err != nil {
		t.Fatal(err)
	}
	memberCookie, err := svc.Login(memberName, "pw")
	if err != nil {
		t.Fatal(err)
	}

	engine := gin.New()
	engine.HTMLRender = createMyRender(viewsFS)
	setupRoutes(engine, store, staticFS)

	do := func(method, path, cookie, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "token", Value: cookie})
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w
	}

	for _, path := range []string{"/terminal-view", "/terminal"} {
		if w := do(http.MethodGet, path, "", ""); w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
			t.Errorf("%s anonymous = %d %q, want redirect to /login", path, w.Code, w.Header().Get("Location"))
		}
		if w := do(http.MethodGet, path, memberCookie, ""); w.Code != http.StatusFound || w.Header().Get("Location") != "/blocks" {
			t.Errorf("%s non-admin = %d %q, want redirect to /blocks", path, w.Code, w.Header().Get("Location"))
		}
	}
	if w := do(http.MethodGet, "/terminal-view", adminCookie, ""); w.Code != http.StatusOK {
		t.Errorf("/terminal-view admin = %d, want 200", w.Code)
	}

	if w := do(http.MethodGet, "/users/", "", ""); w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
		t.Errorf("/users/ anonymous = %d %q, want redirect to /login", w.Code, w.Header().Get("Location"))
	}
	if w := do(http.MethodGet, "/users/", memberCookie, ""); w.Code != http.StatusFound || w.Header().Get("Location") != "/blocks" {
		t.Errorf("/users/ non-admin = %d %q, want redirect to /blocks", w.Code, w.Header().Get("Location"))
	}
	if w := do(http.MethodGet, "/users/", adminCookie, ""); w.Code != http.StatusOK {
		t.Errorf("/users/ admin = %d, want 200", w.Code)
	}

	if w := do(http.MethodGet, "/settings/mcp", memberCookie, ""); w.Code != http.StatusFound || w.Header().Get("Location") != "/blocks" {
		t.Errorf("mcp settings non-admin = %d %q, want redirect to /blocks", w.Code, w.Header().Get("Location"))
	}
	if w := do(http.MethodGet, "/settings/mcp", adminCookie, ""); w.Code != http.StatusOK {
		t.Errorf("mcp settings admin = %d, want 200", w.Code)
	}

	if err := store.SetMCPEnabled(true); err != nil {
		t.Fatal(err)
	}
	adminToken, err := store.CreateMCPToken("admin token", nil, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	memberToken, err := store.CreateMCPToken("member token", nil, member.ID)
	if err != nil {
		t.Fatal(err)
	}

	if w := do(http.MethodGet, "/mcp", "", adminToken.Secret); w.Code != http.StatusOK {
		t.Errorf("/mcp admin token = %d %s, want 200", w.Code, w.Body.String())
	}
	if w := do(http.MethodGet, "/mcp", "", memberToken.Secret); w.Code != http.StatusUnauthorized {
		t.Errorf("/mcp non-admin token = %d %s, want 401", w.Code, w.Body.String())
	}
	if w := do(http.MethodGet, "/mcp", adminCookie, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("/mcp cookie session = %d, want 401 (membership token required)", w.Code)
	}

	// Demoting the admin revokes their token on the next request.
	if err := store.UpdateUser(&models.User{ID: admin.ID, Username: adminName, Role: "user"}); err != nil {
		t.Fatal(err)
	}
	if w := do(http.MethodGet, "/mcp", "", adminToken.Secret); w.Code != http.StatusUnauthorized {
		t.Errorf("/mcp demoted creator = %d, want 401", w.Code)
	}
	if !strings.Contains(do(http.MethodGet, "/mcp", "", adminToken.Secret).Body.String(), "Invalid MCP token") {
		t.Error("expected Invalid MCP token message")
	}
}
