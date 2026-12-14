package main

import (
	"embed"
	"encoding/json"
	"html/template"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/multitemplate"
	"github.com/gin-contrib/timeout"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/rapidforge-io/rapidforge/config"
	rapidmcp "github.com/rapidforge-io/rapidforge/mcp"
	"github.com/rapidforge-io/rapidforge/models"
	"github.com/rapidforge-io/rapidforge/services"
	"github.com/rapidforge-io/rapidforge/utils"
)

func createMyRender(viewsFS embed.FS) multitemplate.Renderer {
	r := multitemplate.NewRenderer()
	funcMap := template.FuncMap{
		"defaultString":  utils.DefaultHtml,
		"formatDateTime": utils.FormatDateTime,
		"inc": func(i int) int {
			return i + 1
		},
		"dec": func(i int) int {
			return i - 1
		},
		"toJSON": func(v any) template.JS {
			bytes, err := json.Marshal(v)
			if err != nil {
				return template.JS("[]")
			}
			return template.JS(bytes)
		},
		"maskToken": func(token string) string {
			if len(token) <= 4 {
				return "****"
			}
			return "****" + token[len(token)-4:]
		},
	}
	basePages := []string{"views/base.html", "views/navbar.html"}

	// Helper function to add templates with base pages
	addTemplateWithBase := func(name string, extraPages ...string) {
		allPages := append(basePages, extraPages...)
		tmpl := template.Must(template.New("base.html").Funcs(funcMap).ParseFS(viewsFS, allPages...))
		r.Add(name, tmpl)
	}

	// Helper function to add templates without base pages
	addTemplate := func(name, templateName string, extraPages ...string) {
		allPages := append([]string{templateName}, extraPages...)
		tmpl := template.Must(template.New(filepath.Base(templateName)).Funcs(funcMap).ParseFS(viewsFS, allPages...))
		r.Add(name, tmpl)
	}

	// Templates with base pages
	templatesWithBase := map[string][]string{
		"blocks_base":   {"views/blocks_base.html"},
		"block":         {"views/editableTitle.html", "views/card.html", "views/block.html"},
		"webhook":       {"views/editableTitle.html", "views/webhook.html", "views/cheatsheet.html"},
		"periodic_task": {"views/editableTitle.html", "views/periodic_task.html", "views/cheatsheet.html"},
		"info":          {"views/info.html"},
		"users":         {"views/users.html", "views/user_cards.html"},
		"credentials":   {"views/credentials.html"},
		"mcp_settings":  {"views/mcp_settings.html"},
		"error":         {"views/error.html"},
		"terminal-view": {"views/terminal.html"},
		"kv":            {"views/kv.html"},
	}


	for name, pages := range templatesWithBase {
		addTemplateWithBase(name, pages...)
	}

	// Templates without base pages
	templatesWithoutBase := map[string][]string{
		"blocks":          {"views/block_list.html", "views/card.html"},
		"page":            {"views/page.html"},
		"entities":        {"views/entities.html", "views/card.html"},
		"event_table":     {"views/event_table.html"},
		"login":           {"views/login.html"},
		"credential_list": {"views/credential_list.html", "views/card.html"},
		"user_cards":      {"views/user_cards.html"},
	}

	for name, pages := range templatesWithoutBase {
		addTemplate(name, pages[0], pages[1:]...)
	}

	return r
}

func AdminOnlyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		userInterface, exists := c.Get("user")
		if !exists {
			c.Redirect(http.StatusFound, "/blocks")
			c.Abort()
			return
		}

		user, ok := userInterface.(*models.User)
		if !ok {
			c.Redirect(http.StatusFound, "/blocks")
			c.Abort()
			return
		}

		if user.Role != models.AdminRole {
			c.Redirect(http.StatusFound, "/blocks")
			c.Abort()
			return
		}

		c.Next()
	}
}

func AuthMiddleware(loginService *services.LoginService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, err := c.Cookie("token")
		if err != nil {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		user, err := loginService.LoginWithToken(tokenString)
		if err != nil {
			c.Redirect(http.StatusFound, "/login")
			c.Abort()
			return
		}

		c.Set("user", user)
		c.Next()
	}
}

func TimeoutMiddleware() gin.HandlerFunc {
	return timeout.New(
		timeout.WithTimeout(30*time.Second),
		timeout.WithResponse(func(ctx *gin.Context) {
			ctx.String(http.StatusRequestTimeout, "timeout")
		}),
	)
}

// Middleware to skip logging for static file requests
func SkipLoggingForStatic() gin.HandlerFunc {
	return func(c *gin.Context) {

		if strings.HasPrefix(c.Request.URL.Path, "/static") || c.Request.URL.Path == "/static/"+c.Param("filepath") {
			gin.DefaultWriter = nil // Disable logging
		}
		c.Next()
	}
}

func setupRoutes(r *gin.Engine, store *models.Store, staticFS embed.FS) {
	loginService := services.GetLoginService()
	staticServer := http.FileServer(http.FS(staticFS))

	r.Use(otelgin.Middleware("rapidforge"))

	var corsConfig cors.Config

	if gin.Mode() == gin.ReleaseMode {
		// The app's own origin plus any subdomain of it. gin-contrib/cors treats
		// "*" here as a glob, so the bare origin needs its own entry, and the
		// port has to be present only when the app is actually served on one.
		base := config.BaseUrl()
		corsConfig = cors.Config{
			AllowOrigins:     []string{base, strings.Replace(base, "://", "://*.", 1)},
			AllowWildcard:    true, // without this the *. entry is matched literally
			AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
			ExposeHeaders:    []string{"Content-Length"},
			AllowCredentials: true,
			MaxAge:           12 * time.Hour,
		}
	} else {
		corsConfig = cors.Config{
			AllowOrigins:     []string{"*"},
			AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
			ExposeHeaders:    []string{"Content-Length"},
			AllowCredentials: true,
			MaxAge:           12 * time.Hour,
		}
	}

	r.GET("/static/*filepath", func(c *gin.Context) {
		cacheKey := config.Get().FECacheBuster
		c.Request.URL.Path = "static" + c.Param("filepath")

		// Hashed frontend bundles and the versioned vendor tree never change in
		// place, so they can be cached. Everything else (main.css, app js) is
		// revalidated so a rebuilt binary is picked up without a hard reload.
		if strings.HasPrefix(c.Param("filepath"), "/assets/") || strings.HasPrefix(c.Param("filepath"), "/vendor/") {
			c.Writer.Header().Set("Cache-Control", "public, max-age=3600")
		} else {
			c.Writer.Header().Set("Cache-Control", "no-cache")
		}
		c.Writer.Header().Set("ETag", cacheKey)

		if match := c.GetHeader("If-None-Match"); match == cacheKey {
			c.Status(http.StatusNotModified)
			return
		}
		staticServer.ServeHTTP(c.Writer, c.Request)
	})

	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, "/blocks")
	})

	r.GET("/health", func(c *gin.Context) {
		c.String(http.StatusOK, "OK")
	})

	// Authentication Routes
	r.GET("/login", loginHandler())
	r.GET("/logout", logoutHandler())
	r.POST("/login", doLoginHandler(loginService))
	r.GET("/credentials/callback", oAuth2CallbackHandler(store))

	// Public Routes
	r.Any("/webhook/*path", webhookHandlers(store))
	r.GET("/page/:path", pageHandler(store, loginService))

	mcpServer := rapidmcp.NewServer(store)
	r.Any("/mcp", rapidmcp.EnabledMiddleware(store), rapidmcp.BearerAuthMiddleware(store), mcpServer.HandleHTTP)

	r.GET("/terminal", AuthMiddleware(loginService), AdminOnlyMiddleware(), terminalHandler(store))
	r.GET("/terminal-view", AuthMiddleware(loginService), AdminOnlyMiddleware(), terminalViewHandler(store))

	// Block Routes
	blockGroup := r.Group("/blocks")
	blockGroup.Use(cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService))
	{
		blockGroup.GET("/list", blocksListHandler(store))
		blockGroup.GET("/search", blocksSearchHandler(store))
		blockGroup.GET("/:id", getBlockHandler(store))
		blockGroup.GET("/:id/entities/:type", getBlockEntitiesHandler(store))
		blockGroup.GET("/:id/entities/search", blocksEntitiesSearchHandler(store))
		blockGroup.POST("/create", createBlockHandler(store))
		blockGroup.PATCH("/:id", updateBlockHandler(store))
		blockGroup.GET("/", blocksBaseHandler)
	}

	// Webhook Routes
	webhookGroup := r.Group("/webhooks")
	webhookGroup.Use(cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService))
	{
		webhookGroup.POST("/create", createWebhookHandler(store))
		webhookGroup.PATCH("/:id", updateWebhookHandler(store))
		webhookGroup.GET("/:id", getWebhookHandler(store))
	}

	// Periodic Task Routes
	periodicTaskGroup := r.Group("/periodic_tasks")
	periodicTaskGroup.Use(TimeoutMiddleware(), AuthMiddleware(loginService))
	{
		periodicTaskGroup.GET("/:id", getPeriodicTaskHandler(store))
		periodicTaskGroup.POST("/create", createPeriodicTaskHandler(store))
		periodicTaskGroup.PATCH("/:id", updatePeriodicTaskHandler(store))
	}

	r.POST("/webhooks/:id/run", cors.New(corsConfig), AuthMiddleware(loginService), runWebhookNowHandler(store))
	r.POST("/periodic_tasks/:id/run", AuthMiddleware(loginService), runPeriodicTaskNowHandler(store))

	// Page Routes
	pageGroup := r.Group("/pages")
	pageGroup.Use(cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService))
	{
		pageGroup.POST("/create", createPageHandler(store))
		pageGroup.GET("/:id", pagesHandler(store))
		pageGroup.PATCH("/:id", updatePageHandler(store))
	}

	// Event Routes
	eventGroup := r.Group("/events")
	eventGroup.Use(cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService))
	{
		eventGroup.GET("/:type/:id", eventsHandler(store))
		eventGroup.GET("/details/:id", eventsDetailHandler(store))
	}

	// User Routes
	userGroup := r.Group("/users")
	userGroup.Use(cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService), AdminOnlyMiddleware())
	{
		userGroup.GET("/", usersHandler(store))
		userGroup.POST("/:id/edit", updateUserHandler(store))
		userGroup.DELETE("/:id/edit", deleteUserHandler(store))
		userGroup.POST("/new", createUserHandler(store))
		userGroup.GET("/search", usersSearchHandler(store))
		userGroup.GET("/:username/reset_login", resetUserLoginHandler(services.GetLoginService()))
	}

	// Credential Routes
	credentialGroup := r.Group("/credentials")
	credentialGroup.Use(cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService))
	{
		credentialGroup.GET("/", credentialsHandler())
		credentialGroup.POST("/create", credentialsCreateHandlerGenerated(store))
		credentialGroup.GET("/list", credentialsListHandler(store))
		credentialGroup.DELETE("/:id", credentialsDeleteHandler(store))
		credentialGroup.GET("/refresh/:id", refreshCredentialHandler(store))
		credentialGroup.PATCH("/:id", updateCredentialHandler(store))
		credentialGroup.GET("/search", credentialsSearchHandler(store))
	}

	// KV Store Routes
	kvGroup := r.Group("/kv")
	kvGroup.Use(cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService))
	{
		kvGroup.GET("/", kvViewHandler())
		kvGroup.GET("/data", kvDataHandler())
		kvGroup.POST("/set", kvSetHandler())
		kvGroup.POST("/del", kvDeleteHandler())
	}

	// Miscellaneous Routes

	r.GET("/info", cors.New(corsConfig), AuthMiddleware(loginService), infoHandler())
	r.GET("/settings/mcp", cors.New(corsConfig), AuthMiddleware(loginService), AdminOnlyMiddleware(), mcpSettingsHandler(store))
	r.POST("/settings/mcp/tokens", cors.New(corsConfig), AuthMiddleware(loginService), AdminOnlyMiddleware(), createMCPTokenHandler(store))
	r.POST("/settings/mcp/toggle", cors.New(corsConfig), AuthMiddleware(loginService), AdminOnlyMiddleware(), toggleMCPHandler(store))
	r.POST("/settings/mcp/tokens/:id/revoke", cors.New(corsConfig), AuthMiddleware(loginService), AdminOnlyMiddleware(), revokeMCPTokenHandler(store))
	r.POST("/feedback", cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService), feedbackHandler())
	r.DELETE("/delete/:type/:id", cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService), deleteHandler(store))
	r.PATCH("/rename/:type/:id", cors.New(corsConfig), TimeoutMiddleware(), AuthMiddleware(loginService), renameHandler(store))
}
