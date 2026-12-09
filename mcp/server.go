package mcp

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/rapidforge-io/rapidforge/models"
)

const protocolVersion = "2025-06-18"

type Server struct {
	store   *models.Store
	version string
}

type resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MimeType    string `json:"mimeType"`
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func NewServer(store *models.Store) *Server {
	return NewServerWithVersion(store, "unknown")
}

func NewServerWithVersion(store *models.Store, version string) *Server {
	return &Server{store: store, version: version}
}

func EnabledMiddleware(store *models.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !store.IsMCPEnabled() {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "MCP server is disabled"})
			c.Abort()
			return
		}
		c.Next()
	}
}

func BearerAuthMiddleware(store *models.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		const bearerPrefix = "Bearer "
		if !strings.HasPrefix(authHeader, bearerPrefix) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "MCP bearer token required"})
			c.Abort()
			return
		}

		token, err := store.AuthenticateMCPToken(strings.TrimPrefix(authHeader, bearerPrefix))
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid MCP token"})
			c.Abort()
			return
		}

		c.Set("mcpToken", token)
		c.Next()
	}
}

func (s *Server) HandleHTTP(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		c.JSON(http.StatusOK, gin.H{
			"name":            "rapidforge",
			"protocolVersion": protocolVersion,
			"tools":           len(tools()),
			"resources":       len(resources()),
		})
		return
	}

	var raw json.RawMessage
	if err := c.ShouldBindJSON(&raw); err != nil {
		c.JSON(http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "Parse error"},
		})
		return
	}

	if len(raw) > 0 && raw[0] == '[' {
		var requests []rpcRequest
		if err := json.Unmarshal(raw, &requests); err != nil {
			c.JSON(http.StatusBadRequest, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "Parse error"}})
			return
		}
		responses := make([]rpcResponse, 0, len(requests))
		for _, req := range requests {
			if len(req.ID) == 0 {
				_, _ = s.handleRequest(c, req)
				continue
			}
			res, _ := s.handleRequest(c, req)
			responses = append(responses, res)
		}
		c.JSON(http.StatusOK, responses)
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		c.JSON(http.StatusBadRequest, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "Parse error"}})
		return
	}

	res, notification := s.handleRequest(c, req)
	if notification {
		c.Status(http.StatusAccepted)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) handleRequest(c *gin.Context, req rpcRequest) (rpcResponse, bool) {
	res := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	notification := len(req.ID) == 0

	switch req.Method {
	case "initialize":
		res.Result = gin.H{
			"protocolVersion": protocolVersion,
			"capabilities": gin.H{
				"tools":     gin.H{},
				"resources": gin.H{},
			},
			"serverInfo": gin.H{
				"name":    "rapidforge",
				"version": s.version,
			},
			"instructions": systemInstructions,
		}
	case "notifications/initialized":
		return res, notification
	case "ping":
		res.Result = gin.H{}
	case "tools/list":
		res.Result = gin.H{"tools": tools()}
	case "tools/call":
		result, err := s.callTool(c, req.Params)
		if err != nil {
			res.Error = &rpcError{Code: -32602, Message: err.Error()}
		} else {
			res.Result = toolTextResult(result)
		}
	case "resources/list":
		res.Result = gin.H{"resources": resources()}
	case "resources/read":
		result, err := readResource(req.Params)
		if err != nil {
			res.Error = &rpcError{Code: -32602, Message: err.Error()}
		} else {
			res.Result = result
		}
	default:
		res.Error = &rpcError{Code: -32601, Message: "Method not found"}
	}

	return res, notification
}

func toolTextResult(value any) gin.H {
	bytes, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		bytes = []byte(fmt.Sprintf("%v", value))
	}
	return gin.H{
		"content": []gin.H{
			{
				"type": "text",
				"text": string(bytes),
			},
		},
	}
}

func resources() []resource {
	return []resource{
		{
			URI:         "rapidforge://script-runtime-helpers",
			Name:        "RapidForge script runtime helpers",
			Description: "Runtime variables and helper functions available to bash, Lua, and mRuby endpoint/cronjob scripts.",
			MimeType:    "text/markdown",
		},
		{
			URI:         "rapidforge://page-canvas-state",
			Name:        "RapidForge page canvas state",
			Description: "Canvas state shape used by the RapidForge drag-and-drop page editor.",
			MimeType:    "text/markdown",
		},
	}
}

func readResource(rawParams json.RawMessage) (any, error) {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, fmt.Errorf("invalid resource read params: %w", err)
	}

	text, ok := resourceText(params.URI)
	if !ok {
		return nil, fmt.Errorf("unknown resource %q", params.URI)
	}

	return gin.H{
		"contents": []gin.H{
			{
				"uri":      params.URI,
				"mimeType": "text/markdown",
				"text":     text,
			},
		},
	}, nil
}

func resourceText(uri string) (string, bool) {
	switch uri {
	case "rapidforge://script-runtime-helpers":
		return scriptRuntimeHelpersResource, true
	case "rapidforge://page-canvas-state":
		return pageCanvasStateResource, true
	default:
		return "", false
	}
}

func tools() []tool {
	return []tool{
		{
			Name:        "rapidforge_list_blocks",
			Description: "List RapidForge blocks. Use a blockId from this tool when creating pages, endpoints, or cronjobs.",
			InputSchema: objectSchema(map[string]any{}),
		},
		{
			Name:        "rapidforge_create_block",
			Description: "Create a RapidForge block to group related pages, endpoints, and cronjobs.",
			InputSchema: objectSchema(map[string]any{
				"name":        stringSchema("Block name."),
				"description": stringSchema("Optional block description."),
				"active":      boolSchema("Whether the block is active. Defaults to true."),
				"env":         stringMapSchema("Optional environment variables inherited by endpoints and cronjobs in this block."),
			}, "name"),
		},
		{
			Name:        "rapidforge_create_page",
			Description: "Create a dynamic RapidForge page. Read the rapidforge://page-canvas-state resource to learn the component tree schema. Prefer passing canvasState so the page is fully editable in the drag-and-drop editor. Only use htmlOutput as a fallback when a component tree is not suitable.",
			InputSchema: objectSchema(map[string]any{
				"blockId":     intSchema("Parent RapidForge block ID."),
				"name":        stringSchema("Page name/title."),
				"path":        stringSchema("Public page path, without /page/."),
				"description": stringSchema("Optional page description."),
				"canvasState": map[string]any{"type": "object", "description": "Drag-and-drop editor component tree. Read rapidforge://page-canvas-state for the TreeNode schema and available component names. Pass either the full stored tree (with a root field) or a root TreeNode and RapidForge will wrap it. Preferred over htmlOutput."},
				"htmlOutput":  stringSchema("Rendered HTML body to serve for this page. Use only when canvasState is not suitable."),
				"active":      boolSchema("Whether the page is active. Defaults to true."),
				"protected":   boolSchema("Whether the public page requires RapidForge login."),
			}, "blockId", "path"),
		},
		{
			Name:        "rapidforge_create_endpoint",
			Description: "Create a working RapidForge HTTP endpoint. Before writing any code, read the rapidforge://script-runtime-helpers resource — it documents the exact env var names for form fields (FORM_{NAME}), query params (URL_PARAM_{NAME}), headers (HEADER_{NAME}), credentials (CRED_{NAME}), and all per-runtime helper functions for bash, Lua, and mRuby. The script stdout becomes the HTTP response body.",
			InputSchema: objectSchema(map[string]any{
				"blockId":          intSchema("Parent RapidForge block ID."),
				"name":             stringSchema("Endpoint name."),
				"description":      stringSchema("Optional endpoint description."),
				"path":             stringSchema("Endpoint path, without /webhook/."),
				"method":           enumSchema("HTTP method.", []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}),
				"programType":      enumSchema("Script runtime.", []string{"bash", "lua", "mruby"}),
				"code":             stringSchema("Business logic script. Print to stdout to set the HTTP response body."),
				"env":              stringMapSchema("Optional endpoint-specific environment variables."),
				"responseHeaders":  stringMapSchema("Optional response headers, e.g. Content-Type=application/json."),
				"cors":             arrayStringSchema("Optional allowed CORS origins. Use * to allow all."),
				"exitHttpPair":     objectNumberSchema("Optional exit-code to HTTP-status mapping, e.g. {\"0\": 200, \"1\": 500}."),
				"authConfig":       authConfigSchema(),
				"onFailScript":     stringSchema("Optional on-fail script, run when the endpoint exits non-zero."),
				"onFailScriptType": enumSchema("Runtime for onFailScript.", []string{"bash", "lua", "mruby"}),
				"onFailEnabled":    boolSchema("Whether the on-fail script runs. Defaults to false."),
				"active":           boolSchema("Whether the endpoint is active. Defaults to true."),
			}, "blockId", "path", "method", "programType", "code"),
		},
		{
			Name:        "rapidforge_create_cronjob",
			Description: "Create a working RapidForge scheduled task. The code field is the cronjob business logic in bash, lua, or mruby.",
			InputSchema: objectSchema(map[string]any{
				"blockId":          intSchema("Parent RapidForge block ID."),
				"name":             stringSchema("Cronjob name."),
				"description":      stringSchema("Optional cronjob description."),
				"cron":             stringSchema("Cron expression."),
				"programType":      enumSchema("Script runtime.", []string{"bash", "lua", "mruby"}),
				"code":             stringSchema("Business logic script."),
				"env":              stringMapSchema("Optional cronjob-specific environment variables."),
				"onFailScript":     stringSchema("Optional on-fail script, run when the task exits non-zero."),
				"onFailScriptType": enumSchema("Runtime for onFailScript.", []string{"bash", "lua", "mruby"}),
				"onFailEnabled":    boolSchema("Whether the on-fail script runs. Defaults to false."),
				"active":           boolSchema("Whether the cronjob is active. Defaults to true."),
			}, "blockId", "cron", "programType", "code"),
		},
		{
			Name:        "rapidforge_list_endpoints",
			Description: "Read every endpoint in a block, including its script, settings, auth config, and on-fail script. Use rapidforge_list_blocks to find a blockId.",
			InputSchema: objectSchema(map[string]any{
				"blockId": intSchema("Parent RapidForge block ID."),
			}, "blockId"),
		},
		{
			Name:        "rapidforge_get_endpoint",
			Description: "Read one endpoint by its public path, including its script, settings, auth config, and on-fail script.",
			InputSchema: objectSchema(map[string]any{
				"path": stringSchema("Endpoint path, with or without /webhook/."),
			}, "path"),
		},
		{
			Name:        "rapidforge_list_pages",
			Description: "Read every page in a block, including its canvas state and HTML output. Use rapidforge_list_blocks to find a blockId.",
			InputSchema: objectSchema(map[string]any{
				"blockId": intSchema("Parent RapidForge block ID."),
			}, "blockId"),
		},
		{
			Name:        "rapidforge_get_page",
			Description: "Read one page by its public path, including its canvas state and HTML output.",
			InputSchema: objectSchema(map[string]any{
				"path": stringSchema("Page path, with or without /page/."),
			}, "path"),
		},
		{
			Name:        "rapidforge_list_cronjobs",
			Description: "Read every cronjob in a block, including its script, cron expression, settings, and on-fail script. Use rapidforge_list_blocks to find a blockId.",
			InputSchema: objectSchema(map[string]any{
				"blockId": intSchema("Parent RapidForge block ID."),
			}, "blockId"),
		},
		{
			Name:        "rapidforge_get_cronjob",
			Description: "Read one cronjob by id, including its script, cron expression, settings, and on-fail script. Use rapidforge_list_cronjobs to find an id.",
			InputSchema: objectSchema(map[string]any{
				"cronjobId": intSchema("Cronjob ID."),
			}, "cronjobId"),
		},
	}
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             required,
		"additionalProperties": false,
	}
}

func stringSchema(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func boolSchema(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func intSchema(description string) map[string]any {
	return map[string]any{"type": "integer", "description": description}
}

func enumSchema(description string, values []string) map[string]any {
	return map[string]any{"type": "string", "description": description, "enum": values}
}

func stringMapSchema(description string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"description":          description,
		"additionalProperties": map[string]any{"type": "string"},
	}
}

func arrayStringSchema(description string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": description,
		"items":       map[string]any{"type": "string"},
	}
}

func objectNumberSchema(description string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"description":          description,
		"additionalProperties": map[string]any{"type": "integer"},
	}
}

func authConfigSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "Optional request authentication. When enabled, callers must send Authorization: Bearer <token> matching one of tokens.",
		"properties": map[string]any{
			"enabled": boolSchema("Whether authentication is required."),
			"tokens":  arrayStringSchema("Accepted bearer tokens."),
		},
		"required":             []string{"enabled", "tokens"},
		"additionalProperties": false,
	}
}

func (s *Server) callTool(c *gin.Context, rawParams json.RawMessage) (any, error) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return nil, fmt.Errorf("invalid tool call params: %w", err)
	}

	switch params.Name {
	case "rapidforge_list_blocks":
		return s.listBlocks(c)
	case "rapidforge_create_block":
		return s.createBlock(c, params.Arguments)
	case "rapidforge_create_page":
		return s.createPage(c, params.Arguments)
	case "rapidforge_create_endpoint":
		return s.createEndpoint(c, params.Arguments)
	case "rapidforge_create_cronjob":
		return s.createCronjob(c, params.Arguments)
	case "rapidforge_list_endpoints":
		return s.listEndpoints(c, params.Arguments)
	case "rapidforge_get_endpoint":
		return s.getEndpoint(c, params.Arguments)
	case "rapidforge_list_pages":
		return s.listPages(c, params.Arguments)
	case "rapidforge_get_page":
		return s.getPage(c, params.Arguments)
	case "rapidforge_list_cronjobs":
		return s.listCronjobs(c, params.Arguments)
	case "rapidforge_get_cronjob":
		return s.getCronjob(c, params.Arguments)
	default:
		return nil, fmt.Errorf("unknown tool %q", params.Name)
	}
}

func requireScope(c *gin.Context, scope string) error {
	token, ok := c.Get("mcpToken")
	if !ok {
		return fmt.Errorf("missing MCP token context")
	}
	mcpToken, ok := token.(*models.MCPToken)
	if !ok {
		return fmt.Errorf("invalid MCP token context")
	}
	if !mcpToken.HasScope(scope) {
		return fmt.Errorf("MCP token missing required scope %s", scope)
	}
	return nil
}

// requireAnyScope lets tokens created before the read scopes existed keep reading:
// a write scope implies read on the same entity.
func requireAnyScope(c *gin.Context, scopes ...string) error {
	token, ok := c.Get("mcpToken")
	if !ok {
		return fmt.Errorf("missing MCP token context")
	}
	mcpToken, ok := token.(*models.MCPToken)
	if !ok {
		return fmt.Errorf("invalid MCP token context")
	}
	for _, scope := range scopes {
		if mcpToken.HasScope(scope) {
			return nil
		}
	}
	return fmt.Errorf("MCP token missing required scope %s", strings.Join(scopes, " or "))
}

func (s *Server) listBlocks(c *gin.Context) (any, error) {
	if err := requireScope(c, "blocks:read"); err != nil {
		return nil, err
	}
	blocks, err := s.store.ListBlocks()
	if err != nil {
		return nil, err
	}
	return gin.H{"blocks": blocks}, nil
}

func (s *Server) createBlock(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireScope(c, "blocks:write"); err != nil {
		return nil, err
	}
	var args struct {
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Active      *bool             `json:"active"`
		Env         map[string]string `json:"env"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	active := defaultTrue(args.Active)
	id, err := s.store.CreateBlockFromSpec(models.BlockSpec{
		Name:         args.Name,
		Description:  args.Description,
		Active:       active,
		EnvVariables: keyValueLines(args.Env),
	})
	if err != nil {
		return nil, err
	}
	return gin.H{"blockId": id, "editUrl": fmt.Sprintf("/blocks/%d", id)}, nil
}

func (s *Server) createPage(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireScope(c, "pages:write"); err != nil {
		return nil, err
	}
	var args struct {
		BlockID     int64          `json:"blockId"`
		Name        string         `json:"name"`
		Path        string         `json:"path"`
		Description string         `json:"description"`
		CanvasState map[string]any `json:"canvasState"`
		HTMLOutput  string         `json:"htmlOutput"`
		Active      *bool          `json:"active"`
		Protected   bool           `json:"protected"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	id, err := s.store.CreatePageFromSpec(models.PageSpec{
		BlockID:     args.BlockID,
		Name:        args.Name,
		Path:        args.Path,
		Description: args.Description,
		CanvasState: args.CanvasState,
		HTMLOutput:  args.HTMLOutput,
		Active:      defaultTrue(args.Active),
		Protected:   args.Protected,
	})
	if err != nil {
		return nil, err
	}
	return gin.H{
		"pageId":    id,
		"publicUrl": models.PublicPageURL(args.Path),
		"editUrl":   fmt.Sprintf("/pages/%d", id),
	}, nil
}

func (s *Server) createEndpoint(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireScope(c, "webhooks:write"); err != nil {
		return nil, err
	}
	var args struct {
		BlockID          int64                     `json:"blockId"`
		Name             string                    `json:"name"`
		Description      string                    `json:"description"`
		Path             string                    `json:"path"`
		Method           string                    `json:"method"`
		ProgramType      string                    `json:"programType"`
		Code             string                    `json:"code"`
		Env              map[string]string         `json:"env"`
		ResponseHeaders  map[string]string         `json:"responseHeaders"`
		Cors             []string                  `json:"cors"`
		ExitHTTPPair     map[string]int            `json:"exitHttpPair"`
		AuthConfig       *models.WebhookAuthConfig `json:"authConfig"`
		OnFailScript     string                    `json:"onFailScript"`
		OnFailScriptType string                    `json:"onFailScriptType"`
		OnFailEnabled    bool                      `json:"onFailEnabled"`
		Active           *bool                     `json:"active"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	authConfig, err := webhookAuthConfig(args.AuthConfig)
	if err != nil {
		return nil, err
	}
	id, err := s.store.CreateEndpointFromSpec(models.EndpointSpec{
		BlockID:          args.BlockID,
		Name:             args.Name,
		Description:      args.Description,
		Path:             args.Path,
		HTTPMethod:       args.Method,
		ProgramType:      args.ProgramType,
		Code:             args.Code,
		EnvVariables:     keyValueLines(args.Env),
		ResponseHeaders:  keyValueLines(args.ResponseHeaders),
		Cors:             strings.Join(args.Cors, "\n"),
		ExitHTTPPair:     exitHTTPPair(args.ExitHTTPPair),
		AuthConfig:       authConfig,
		OnFailScript:     args.OnFailScript,
		OnFailScriptType: args.OnFailScriptType,
		OnFailEnabled:    args.OnFailEnabled,
		Active:           defaultTrue(args.Active),
	})
	if err != nil {
		return nil, err
	}
	return gin.H{
		"endpointId": id,
		"publicUrl":  models.PublicWebhookURL(args.Path),
		"editUrl":    fmt.Sprintf("/webhooks/%d", id),
		"body":       "The endpoint response body is produced by the script stdout.",
	}, nil
}

func (s *Server) createCronjob(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireScope(c, "cronjobs:write"); err != nil {
		return nil, err
	}
	var args struct {
		BlockID          int64             `json:"blockId"`
		Name             string            `json:"name"`
		Description      string            `json:"description"`
		Cron             string            `json:"cron"`
		ProgramType      string            `json:"programType"`
		Code             string            `json:"code"`
		Env              map[string]string `json:"env"`
		OnFailScript     string            `json:"onFailScript"`
		OnFailScriptType string            `json:"onFailScriptType"`
		OnFailEnabled    bool              `json:"onFailEnabled"`
		Active           *bool             `json:"active"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	id, err := s.store.CreateCronjobFromSpec(models.CronjobSpec{
		BlockID:          args.BlockID,
		Name:             args.Name,
		Description:      args.Description,
		Cron:             args.Cron,
		ProgramType:      args.ProgramType,
		Code:             args.Code,
		EnvVariables:     keyValueLines(args.Env),
		OnFailScript:     args.OnFailScript,
		OnFailScriptType: args.OnFailScriptType,
		OnFailEnabled:    args.OnFailEnabled,
		Active:           defaultTrue(args.Active),
	})
	if err != nil {
		return nil, err
	}
	return gin.H{"cronjobId": id, "editUrl": fmt.Sprintf("/periodic_tasks/%d", id)}, nil
}

func (s *Server) listEndpoints(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireAnyScope(c, "webhooks:read", "webhooks:write"); err != nil {
		return nil, err
	}
	var args struct {
		BlockID int64 `json:"blockId"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	webhooks, err := s.store.ListWebhooksByBlockID(args.BlockID)
	if err != nil {
		return nil, err
	}
	endpoints := make([]gin.H, 0, len(webhooks))
	for _, webhook := range webhooks {
		detail, err := s.store.SelectWebhookDetailsById(webhook.ID)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpointView(detail))
	}
	return gin.H{"endpoints": endpoints}, nil
}

func (s *Server) getEndpoint(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireAnyScope(c, "webhooks:read", "webhooks:write"); err != nil {
		return nil, err
	}
	var args struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	id, err := s.store.SelectWebhookIDByPath(args.Path)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("endpoint %q not found", args.Path)
	}
	if err != nil {
		return nil, err
	}
	detail, err := s.store.SelectWebhookDetailsById(id)
	if err != nil {
		return nil, err
	}
	return endpointView(detail), nil
}

func (s *Server) listPages(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireAnyScope(c, "pages:read", "pages:write"); err != nil {
		return nil, err
	}
	var args struct {
		BlockID int64 `json:"blockId"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	pages, err := s.store.ListPagesByBlockID(args.BlockID)
	if err != nil {
		return nil, err
	}
	views := make([]gin.H, 0, len(pages))
	for i := range pages {
		views = append(views, pageView(&pages[i]))
	}
	return gin.H{"pages": views}, nil
}

func (s *Server) getPage(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireAnyScope(c, "pages:read", "pages:write"); err != nil {
		return nil, err
	}
	var args struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	id, err := s.store.SelectPageIDByPath(args.Path)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("page %q not found", args.Path)
	}
	if err != nil {
		return nil, err
	}
	page, err := s.store.SelectPageById(id)
	if err != nil {
		return nil, err
	}
	return pageView(&page.Page), nil
}

func (s *Server) listCronjobs(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireAnyScope(c, "cronjobs:read", "cronjobs:write"); err != nil {
		return nil, err
	}
	var args struct {
		BlockID int64 `json:"blockId"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	tasks, err := s.store.ListPeriodicTasksByBlockID(args.BlockID)
	if err != nil {
		return nil, err
	}
	cronjobs := make([]gin.H, 0, len(tasks))
	for _, task := range tasks {
		detail, err := s.store.SelectPeriodicTaskDetailsById(task.ID)
		if err != nil {
			return nil, err
		}
		cronjobs = append(cronjobs, cronjobView(detail))
	}
	return gin.H{"cronjobs": cronjobs}, nil
}

func (s *Server) getCronjob(c *gin.Context, raw json.RawMessage) (any, error) {
	if err := requireAnyScope(c, "cronjobs:read", "cronjobs:write"); err != nil {
		return nil, err
	}
	var args struct {
		CronjobID int64 `json:"cronjobId"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	detail, err := s.store.SelectPeriodicTaskDetailsById(args.CronjobID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("cronjob %d not found", args.CronjobID)
	}
	if err != nil {
		return nil, err
	}
	return cronjobView(detail), nil
}

func endpointView(detail *models.WebhookDetail) gin.H {
	webhook := detail.Webhook
	return gin.H{
		"id":               webhook.ID,
		"name":             webhook.Name.String,
		"description":      webhook.Description.String,
		"blockId":          webhook.BlockID,
		"path":             webhook.Path,
		"method":           webhook.HttpMethod,
		"programType":      detail.Program.ProgramType,
		"active":           webhook.Active,
		"publicUrl":        models.PublicWebhookURL(webhook.Path),
		"code":             detail.File.Content,
		"env":              webhook.GetEnvVars(),
		"responseHeaders":  webhook.GetResponseHeaders(),
		"cors":             webhook.GetCors(),
		"exitHttpPair":     webhook.GetExitHttpPair(),
		"authConfig":       webhook.GetAuthConfig(),
		"onFailEnabled":    webhook.OnFailEnabled,
		"onFailScriptType": webhook.OnFailScriptType.String,
		"onFailScript":     webhook.OnFailScript.String,
	}
}

func pageView(page *models.Page) gin.H {
	return gin.H{
		"id":          page.ID,
		"name":        page.Name.String,
		"description": page.Description.String,
		"blockId":     page.BlockID,
		"path":        page.Path,
		"active":      page.Active,
		"protected":   page.Protected,
		"publicUrl":   models.PublicPageURL(page.Path),
		"canvasState": page.CanvasState,
		"htmlOutput":  page.HTMLOutput.String,
	}
}

func cronjobView(detail *models.PeriodicTaskDetail) gin.H {
	task := detail.PeriodicTask
	return gin.H{
		"id":               task.ID,
		"name":             task.Name.String,
		"description":      task.Description.String,
		"blockId":          task.BlockID,
		"cron":             task.Cron,
		"timezone":         task.Timezone,
		"nextRunAt":        task.NextRunAt,
		"active":           task.Active,
		"programType":      detail.Program.ProgramType,
		"code":             detail.File.Content,
		"env":              task.GetEnvVars(),
		"onFailEnabled":    task.OnFailEnabled,
		"onFailScriptType": task.OnFailScriptType.String,
		"onFailScript":     task.OnFailScript.String,
	}
}

func defaultTrue(value *bool) bool {
	if value == nil {
		return true
	}
	return *value
}

func keyValueLines(values map[string]string) string {
	lines := make([]string, 0, len(values))
	for _, key := range slices.Sorted(maps.Keys(values)) {
		if strings.TrimSpace(key) == "" {
			continue
		}
		lines = append(lines, key+"="+values[key])
	}
	return strings.Join(lines, "\n")
}

func webhookAuthConfig(config *models.WebhookAuthConfig) (string, error) {
	if config == nil {
		return "", nil
	}

	tokens := make([]string, 0, len(config.Tokens))
	for _, token := range config.Tokens {
		if token = strings.TrimSpace(token); token != "" {
			tokens = append(tokens, token)
		}
	}
	// handlers.go only enforces auth when enabled and at least one token is set,
	// so refuse a config that would silently leave the endpoint public.
	if config.Enabled && len(tokens) == 0 {
		return "", errors.New("authConfig.enabled requires at least one non-empty token")
	}

	encoded, err := json.Marshal(models.WebhookAuthConfig{Enabled: config.Enabled, Tokens: tokens})
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func exitHTTPPair(values map[string]int) string {
	keys := make([]int, 0, len(values))
	for key := range values {
		parsed, err := strconv.Atoi(key)
		if err == nil {
			keys = append(keys, parsed)
		}
	}
	slices.Sort(keys)
	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, fmt.Sprintf("%d=%d", key, values[strconv.Itoa(key)]))
	}
	return strings.Join(pairs, ";")
}
