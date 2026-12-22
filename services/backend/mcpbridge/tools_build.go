package mcpbridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/responses"
)

const (
	maxNameBytes          = 255
	maxCreateTableColumns = 50
	maxFormulaBytes       = 10000
	maxPromptBytes        = 20000
	maxColumnInputs       = 50
	maxColumnOutputs      = 100
	maxLiteralInputBytes  = 2048
	defaultAITemperature  = "0.7"
	mcpPromptDescription  = "Created by texau-mcp"
	noRunNote             = "texau-mcp never runs a column by itself; use estimate_run and run_table, or test_column for one row."
)

var dataTypes = []string{"text", "number", "boolean", "date", "json"}

// buildTools are the write tools that change a table's structure.
func buildTools(cfg Config, c *Client) []Tool {
	workspaceProp := uuidProperty(workspaceIDDescription)
	tableIDProp := uuidProperty("Table ID from list_tables or create_table.")
	autoRunProp := map[string]any{
		"type": "boolean",
		"description": "Off unless you pass true, which works only when TEXAU_MCP_ALLOW_AUTO_RUN=true. When on, the server runs " +
			"this column (and every column after it) by itself whenever a cell it depends on changes, outside run_table's max_credits.",
	}
	ackProp := acknowledgeScheduleProp()
	accountUse, accountActions := "for your own key", "for actions that use your own key"
	if cfg.PlatformProviders {
		accountUse, accountActions = "when the action needs a connected account", "for actions that need a connected account"
	}
	inputsProp := map[string]any{
		"type": "object",
		"description": "Action input name (from list_actions) to {\"column\": column id or display name} or {\"value\": literal text}. " +
			"Never put an API key, password or token here: connect it in the web app and pass integration_id.",
		"additionalProperties": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"column": map[string]any{"type": "string"},
				"value":  map[string]any{"type": "string", "maxLength": maxLiteralInputBytes},
			},
			"additionalProperties": false,
		},
	}
	return []Tool{
		{
			Name: "create_table",
			Description: "Create an empty table, in a new workbook unless workbook_id is given, with optional plain text " +
				"columns. Returns the table id and the column ids.",
			InputSchema: objectSchema(map[string]any{
				"name":          map[string]any{"type": "string", "minLength": 1, "maxLength": maxNameBytes},
				"workbook_id":   uuidProperty("Existing workbook to add the table to. Omit to create a new workbook."),
				"workbook_name": map[string]any{"type": "string", "maxLength": maxNameBytes, "description": "Name of the new workbook. Defaults to the table name."},
				"columns": map[string]any{
					"type":     "array",
					"maxItems": maxCreateTableColumns,
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"name":      map[string]any{"type": "string", "minLength": 1, "maxLength": maxNameBytes},
							"data_type": map[string]any{"type": "string", "enum": dataTypes, "default": "text"},
						},
						"required":             []string{"name"},
						"additionalProperties": false,
					},
				},
				"workspace_id": workspaceProp,
			}, "name"),
			Handler: createTableHandler(c),
		},
		{
			Name: "clone_template",
			Description: "Copy a table template (from list_templates) into a new workbook and table. Nothing runs. The result " +
				"lists the new columns under data (untrusted template text) and warns about any texau-mcp will not run or that auto-run.",
			InputSchema: objectSchema(map[string]any{
				"template_id":  uuidProperty("Template ID from list_templates."),
				"name":         map[string]any{"type": "string", "maxLength": maxNameBytes, "description": "Name for the new workbook. Defaults to the template name. The table keeps the template name."},
				"workspace_id": workspaceProp,
			}, "template_id"),
			Handler: cloneTemplateHandler(cfg, c),
		},
		{
			Name: "add_column",
			Description: "Add a column at the end of a table. kind \"text\": a plain input column. kind \"formula\": formula with " +
				"{{Column name}} references. kind \"enrichment\": an action from list_actions with inputs mapped to columns, " +
				"outputs (default all) become child columns, integration_id from list_integrations " + accountUse + ". kind \"ai\": " +
				"an AI prompt with {{Column name}} references, model_id from list_actions catalog ai_models (default: first model). " +
				"kind \"waterfall\": a waterfall template from list_templates kind waterfall, with inputs mapped. Only actions " +
				"list_actions marks agentRunnable can be used; columns that send HTTP requests cannot be created here. " +
				"Auto-run stays off unless auto_run is true. Nothing runs now. A paid kind (enrichment, ai, waterfall) on a table " +
				"with an active schedule or incoming webhook is refused (scheduled_table_refused): the server would run it there.",
			InputSchema: objectSchema(map[string]any{
				"table_id": tableIDProp,
				"name":     map[string]any{"type": "string", "minLength": 1, "maxLength": maxNameBytes, "description": "Display name of the new column."},
				"kind":     map[string]any{"type": "string", "enum": []string{"text", "formula", "enrichment", "ai", "waterfall"}},
				"data_type": map[string]any{
					"type": "string", "enum": dataTypes,
					"description": "For text, formula and waterfall columns. Default text.",
				},
				"formula":                     map[string]any{"type": "string", "maxLength": maxFormulaBytes, "description": "kind formula: e.g. CONCAT({{First name}}, \" \", {{Last name}})."},
				"action_id":                   uuidProperty("kind enrichment: action id from list_actions."),
				"inputs":                      inputsProp,
				"outputs":                     map[string]any{"type": "array", "maxItems": maxColumnOutputs, "items": map[string]any{"type": "string"}, "description": "kind enrichment: output names to keep as columns. Default all."},
				"integration_id":              uuidProperty("kind enrichment: integration id from list_integrations, " + accountActions + "."),
				"prompt":                      map[string]any{"type": "string", "maxLength": maxPromptBytes, "description": "kind ai: the prompt, with {{Column name}} references."},
				"system_prompt":               map[string]any{"type": "string", "maxLength": maxPromptBytes, "description": "kind ai: optional system prompt."},
				"model_id":                    uuidProperty("kind ai: model id from list_actions catalog ai_models."),
				"output_type":                 map[string]any{"type": "string", "enum": []string{"text", "json"}, "description": "kind ai: default text."},
				"waterfall_template_id":       uuidProperty("kind waterfall: id from list_templates kind waterfall."),
				"auto_run":                    autoRunProp,
				"acknowledge_scheduled_table": ackProp,
				"workspace_id":                workspaceProp,
			}, "table_id", "name", "kind"),
			Handler: addColumnHandler(cfg, c),
		},
		{
			Name: "update_column",
			Description: "Change a column: rename it, turn auto-run on or off, replace a formula, or replace an enrichment " +
				"column's inputs or integration. Refuses columns that get_table_schema does not mark agentRunnable " +
				"(http_column_refused, side_effect_refused), except that auto_run: false alone is allowed on any column.",
			InputSchema: objectSchema(map[string]any{
				"table_id":                    tableIDProp,
				"column_id":                   uuidProperty("Column ID from get_table_schema."),
				"name":                        map[string]any{"type": "string", "minLength": 1, "maxLength": maxNameBytes, "description": "New display name."},
				"auto_run":                    autoRunProp,
				"formula":                     map[string]any{"type": "string", "maxLength": maxFormulaBytes, "description": "Formula columns: the new formula."},
				"inputs":                      inputsProp,
				"integration_id":              uuidProperty("Enrichment columns: integration id from list_integrations."),
				"acknowledge_scheduled_table": ackProp,
				"workspace_id":                workspaceProp,
			}, "table_id", "column_id"),
			Handler: updateColumnHandler(cfg, c),
		},
	}
}

// autoRunFlagRefused is the error for auto_run: true without TEXAU_MCP_ALLOW_AUTO_RUN.
func autoRunFlagRefused() error {
	return &ToolError{
		Code: "auto_run_refused",
		Message: "auto_run: true makes the server run the column (and every column after it) by itself whenever its inputs " +
			"change, outside run_table's estimate and caps. texau-mcp sets it only when the person running it sets " +
			"TEXAU_MCP_ALLOW_AUTO_RUN=true. Leave auto_run off and use estimate_run and run_table.",
	}
}

func checkName(field, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", invalidArgs(field + " is required")
	}
	if strings.ContainsAny(name, "\t\n") || cleanText(name) != name {
		return "", invalidArgs(field + " must not contain control, direction or invisible characters")
	}
	if len(name) > maxNameBytes {
		return "", invalidArgs(field + " must be at most " + strconv.Itoa(maxNameBytes) + " bytes")
	}
	return name, nil
}

func checkDataType(v string) (string, error) {
	if v == "" {
		return "text", nil
	}
	for _, t := range dataTypes {
		if v == t {
			return v, nil
		}
	}
	return "", invalidArgs("data_type must be one of " + strings.Join(dataTypes, ", "))
}

func errorCode(err error) (string, string) {
	var te *ToolError
	if errors.As(err, &te) && te != nil {
		return te.Code, te.Message
	}
	return "upstream_error", err.Error()
}

// addUpstreamNotice adds the upstream notice to a hand-built error result whose message quotes
// err's text, when that text is the TexAu API's own.
func addUpstreamNotice(out map[string]any, err error) map[string]any {
	var te *ToolError
	if errors.As(err, &te) && te != nil && te.Upstream {
		out["notice"] = UpstreamNotice
	}
	return out
}

// partialFailure reports a write that failed after earlier writes landed: what landed is in
// fields, done says so in the message, and next tells the agent how to finish only the missing
// part instead of repeating the call. It never carries notStarted, and it is marked partial.
// It keeps the error's notice and outcomeUnknown: when the last write's outcome is unknown, it
// may have landed too, and the message says to check with get_table_schema.
func partialFailure(err error, done, next string, fields map[string]any) *ToolResult {
	res := errorToToolResult(err)
	delete(res.Structured, "notStarted")
	msg, _ := res.Structured["message"].(string)
	msg = lastRequestOnly(msg)
	res.Structured["message"] = done + "; then: " + msg + ". " + next
	if res.Structured["outcomeUnknown"] == true {
		res.Structured["message"] = done + "; then the next write got no clear answer, so it may have landed too " +
			"(check with get_table_schema before trying again): " + msg + ". " + next
	}
	res.Structured["partial"] = true
	for k, v := range fields {
		res.Structured[k] = v
	}
	return res
}

// lastRequestOnly rewords a refusal message for a call where earlier writes landed: the
// refusal's "Nothing was done" is true of the refused request only.
func lastRequestOnly(msg string) string {
	msg = strings.TrimRight(strings.TrimSpace(msg), ".")
	return strings.ReplaceAll(msg, "Nothing was done.", "That last request did nothing.")
}

type createTableColumnArg struct {
	Name     string `json:"name"`
	DataType string `json:"data_type"`
}

type createTableArgs struct {
	Name         string                 `json:"name"`
	WorkbookID   string                 `json:"workbook_id"`
	WorkbookName string                 `json:"workbook_name"`
	Columns      []createTableColumnArg `json:"columns"`
	WorkspaceID  string                 `json:"workspace_id"`
}

func createTableHandler(c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args createTableArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		name, err := checkName("name", args.Name)
		if err != nil {
			return nil, err
		}
		workbookID := ""
		if args.WorkbookID != "" {
			if workbookID, err = parseUUID("workbook_id", args.WorkbookID); err != nil {
				return nil, err
			}
			if args.WorkbookName != "" {
				return nil, invalidArgs("pass workbook_id or workbook_name, not both")
			}
		}
		workbookName := name
		if args.WorkbookName != "" {
			if workbookName, err = checkName("workbook_name", args.WorkbookName); err != nil {
				return nil, err
			}
		}
		if len(args.Columns) > maxCreateTableColumns {
			return nil, invalidArgs("columns must have at most " + strconv.Itoa(maxCreateTableColumns) + " items")
		}
		type colSpec struct{ name, dataType string }
		specs := make([]colSpec, 0, len(args.Columns))
		seen := map[string]bool{}
		for i, col := range args.Columns {
			colName, err := checkName(fmt.Sprintf("columns[%d].name", i), col.Name)
			if err != nil {
				return nil, err
			}
			if seen[strings.ToLower(colName)] {
				return nil, invalidArgs("column name " + strconv.Quote(colName) + " is used twice")
			}
			seen[strings.ToLower(colName)] = true
			dt, err := checkDataType(col.DataType)
			if err != nil {
				return nil, err
			}
			specs = append(specs, colSpec{colName, dt})
		}
		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}

		createdWorkbook := false
		if workbookID == "" {
			// CreateWorkbook writes 201 {"message","data": WorkbookResponse}. createDefaultTable=false
			// stops it adding its own "New Table".
			q := url.Values{"createDefaultTable": []string{"false"}}
			var wb responses.WorkbookResponse
			body := requests.CreateWorkbookRequest{WorkspaceID: workspaceID, Name: workbookName}
			if err := c.Do(ctx, http.MethodPost, "/workbooks", q, workspaceID, body, &wb); err != nil {
				return nil, err
			}
			workbookID = wb.ID
			createdWorkbook = true
		}

		// CreateTable writes 201 {"message","data": TableResponse}. createDefaults=false skips the
		// default "New Column" and empty row.
		noDefaults := false
		tableReq := requests.CreateTableRequest{
			WorkspaceID:    workspaceID,
			WorkbookID:     &workbookID,
			Name:           name,
			CreateDefaults: &noDefaults,
		}
		var table responses.TableResponse
		if err := c.Do(ctx, http.MethodPost, "/tables", nil, workspaceID, tableReq, &table); err != nil {
			if createdWorkbook {
				return partialFailure(err, "the workbook was created but the table was not",
					"Do not call create_table again: call it with workbook_id set to workbookId to create the table in "+
						"that workbook.", map[string]any{
						"workbookId": workbookID,
					}), nil
			}
			return nil, err
		}

		columns := make([]map[string]any, 0, len(specs))
		for i, spec := range specs {
			col, err := createColumn(ctx, c, table.ID, workspaceID, requests.CreateColumnRequest{
				DisplayName: spec.name,
				ColumnType:  "static",
				DataType:    spec.dataType,
			})
			if err != nil {
				missing := make([]string, 0, len(specs)-i)
				for _, m := range specs[i:] {
					missing = append(missing, m.name)
				}
				return partialFailure(err, fmt.Sprintf("the table (tableId) and %d of %d column(s) were created", len(columns), len(specs)),
					"Do not call create_table again: add the columns in columnsMissing to tableId with add_column.", map[string]any{
						"tableId":        table.ID,
						"workbookId":     workbookID,
						"columnsCreated": columns,
						"columnsMissing": missing,
					}), nil
			}
			columns = append(columns, map[string]any{"id": col.ID, "name": validPrefix(col.DisplayName, 200), "dataType": col.DataType})
		}
		return &ToolResult{Structured: map[string]any{
			"tableId":         table.ID,
			"name":            validPrefix(table.Name, 200),
			"workbookId":      workbookID,
			"workbookCreated": createdWorkbook,
			"columns":         columns,
			"notice":          NamesNotice,
		}}, nil
	}
}

// createColumn posts one column. CreateTableColumn writes 201 {"message","data": ColumnResponse}.
// It waits for the local rate limiter: create_table posts up to 50 columns in one call.
func createColumn(ctx context.Context, c *Client, tableID, workspaceID string, req requests.CreateColumnRequest) (responses.ColumnResponse, error) {
	var col responses.ColumnResponse
	err := c.DoPaced(ctx, http.MethodPost, "/tables/"+tableID+"/columns", nil, workspaceID, req, &col)
	return col, err
}

// getTable reads a table with its columns. It waits for the local rate limiter: the write tools
// read the table before each write (and import_rows before each batch).
func getTable(ctx context.Context, c *Client, tableID, workspaceID string) (responses.TableResponse, error) {
	// GetTable writes {"message","data": TableResponse}.
	var table responses.TableResponse
	err := c.DoPaced(ctx, http.MethodGet, "/tables/"+tableID, nil, workspaceID, nil, &table)
	return table, err
}

// columnAutoRuns reports whether the server runs the column by itself when its inputs change.
func columnAutoRuns(col responses.ColumnResponse) bool {
	switch col.ColumnType {
	case "processor", "derived", "out":
	default:
		return false
	}
	// The superset of the backend's reading (processor first, exact keys) and the engine's (the
	// type's config, any letter case), as run_table uses: shown auto-run is never less.
	return columnAutoTriggers(col)
}

func columnSummary(c *Client, col responses.ColumnResponse) map[string]any {
	return map[string]any{
		"id":          col.ID,
		"name":        validPrefix(col.DisplayName, 200),
		"columnType":  col.ColumnType,
		"dataType":    col.DataType,
		"runnable":    columnRunnable(col),
		"sendsHttp":   c.columnSendsHTTP(col),
		"autoRun":     columnAutoRuns(col),
		"hiddenSetup": ColumnConfigHidden(col),
	}
}

type cloneTemplateArgs struct {
	TemplateID  string `json:"template_id"`
	Name        string `json:"name"`
	WorkspaceID string `json:"workspace_id"`
}

func cloneTemplateHandler(cfg Config, c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args cloneTemplateArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		templateID, err := parseUUID("template_id", args.TemplateID)
		if err != nil {
			return nil, err
		}
		var name *string
		if args.Name != "" {
			n, err := checkName("name", args.Name)
			if err != nil {
				return nil, err
			}
			name = &n
		}
		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		// CloneTemplate binds workspaceId in the body (then uses the member's workspace) and writes
		// CloneTemplateResponse directly. The clone runs nothing.
		var cloned responses.CloneTemplateResponse
		body := requests.CloneTemplateRequest{WorkspaceID: workspaceID, Name: name}
		if err := c.DoRaw(ctx, http.MethodPost, "/templates/"+templateID+"/clone", nil, workspaceID, body, &cloned); err != nil {
			return nil, err
		}
		result := map[string]any{
			"tableId":    cloned.TableInstanceID,
			"workbookId": cloned.WorkbookID,
			"notice":     UntrustedNotice,
		}
		table, err := getTable(ctx, c, cloned.TableInstanceID, workspaceID)
		if err != nil {
			result["warnings"] = []string{"the table was created, but reading its columns failed; call get_table_schema"}
			return &ToolResult{Structured: result}, nil
		}
		guard := newColumnGuard(cfg, c, workspaceID)
		columns := make([]map[string]any, 0, len(table.Columns))
		var warnings []string
		for _, col := range table.Columns {
			summary := columnSummary(c, col)
			v, err := guard.column(ctx, col)
			if err != nil {
				v = verdict{riskRefused, "texau-mcp could not check it"}
			}
			for k, flag := range guard.flags(v) {
				summary[k] = flag
			}
			columns = append(columns, summary)
			if !guard.permits(v) {
				warnings = append(warnings, "column "+col.ID+": texau-mcp will not run it ("+v.reason+"); a person must review and run it in the web app")
			} else if v.risk == riskSideEffect {
				warnings = append(warnings, "column "+col.ID+": "+v.reason)
			}
			if columnAutoRuns(col) {
				warnings = append(warnings, "column "+col.ID+" auto-runs when its inputs change; writing rows into this table can start runs (and spend credits) without run_table")
			}
		}
		if n := tableSchedule(ctx, c, workspaceID, table).note(); n != "" {
			warnings = append(warnings, n)
		}
		data := map[string]any{"name": validPrefix(table.Name, maxNameBytes)}
		result["data"] = data
		result["warnings"] = capStrings(warnings, maxLabelsListed, 300)
		return &ToolResult{Structured: fitListIn(result, data, "columns", columns)}, nil
	}
}

// columnIndex resolves column references by id or by display or internal name.
type columnIndex struct {
	cols []responses.ColumnResponse
}

func (ix columnIndex) resolve(ref string) (responses.ColumnResponse, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return responses.ColumnResponse{}, invalidArgs("empty column reference")
	}
	if id, err := parseUUID("column", ref); err == nil {
		for _, col := range ix.cols {
			if strings.EqualFold(col.ID, id) {
				return col, nil
			}
		}
		return responses.ColumnResponse{}, invalidArgs("no column with id " + id + " in this table; call get_table_schema")
	}
	var matches []responses.ColumnResponse
	for _, col := range ix.cols {
		if strings.EqualFold(col.DisplayName, ref) {
			matches = append(matches, col)
		}
	}
	if len(matches) == 0 {
		for _, col := range ix.cols {
			if strings.EqualFold(col.ColumnName, ref) {
				matches = append(matches, col)
			}
		}
	}
	switch len(matches) {
	case 0:
		return responses.ColumnResponse{}, invalidArgs("no column named " + strconv.Quote(validPrefix(ref, 100)) + " in this table; call get_table_schema")
	case 1:
		return matches[0], nil
	default:
		return responses.ColumnResponse{}, invalidArgs("more than one column is named " + strconv.Quote(validPrefix(ref, 100)) + "; use the column id")
	}
}

var templateRef = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// rewriteRefs replaces each {{name or id}} in text with {{column id}}, the form the backend
// stores, and returns the referenced ids.
func rewriteRefs(ix columnIndex, field, text string) (string, []string, error) {
	var firstErr error
	var ids []string
	out := templateRef.ReplaceAllStringFunc(text, func(m string) string {
		ref := templateRef.FindStringSubmatch(m)[1]
		col, err := ix.resolve(ref)
		if err != nil {
			if firstErr == nil {
				firstErr = invalidArgs(field + ": " + err.(*ToolError).Message)
			}
			return m
		}
		ids = append(ids, col.ID)
		return "{{" + col.ID + "}}"
	})
	if firstErr != nil {
		return "", nil, firstErr
	}
	return out, ids, nil
}

// credentialName reports whether an input or header name is for a credential: authorization,
// cookie, x-api-key, api-key, proxy-authorization, or a name with a token, secret, password or
// key part (so "api_key" and "licenseKey" match but "keyword" does not).
func credentialName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	switch n {
	case "authorization", "cookie", "x-api-key", "api-key", "proxy-authorization", "apikey":
		return true
	}
	for _, part := range []string{"token", "secret", "password", "passwd", "credential", "apikey", "api_key", "api-key", "private_key", "privatekey"} {
		if strings.Contains(n, part) {
			return true
		}
	}
	for _, word := range nameWords(name) {
		if word == "key" || word == "auth" || word == "bearer" {
			return true
		}
	}
	return false
}

// nameWords splits snake, kebab, space and camel case into lower-case words.
func nameWords(name string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, strings.ToLower(string(cur)))
			cur = nil
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case r == '_' || r == '-' || r == ' ' || r == '.':
			flush()
		case unicode.IsUpper(r) && i > 0 && unicode.IsLower(runes[i-1]):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return words
}

// credentialValue reports whether a literal looks like a credential header value.
func credentialValue(v string) bool {
	l := strings.ToLower(strings.TrimSpace(v))
	return strings.HasPrefix(l, "bearer ") || strings.HasPrefix(l, "basic ") || strings.HasPrefix(l, "token ")
}

const credentialHint = "texau-mcp does not accept API keys, passwords or tokens. Connect the account in the web app " +
	"(Settings, Integrations) and pass its id from list_integrations as integration_id."

type inputArg struct {
	Column *string `json:"column"`
	Value  *string `json:"value"`
}

type actionParam struct {
	name     string
	required bool
	// direct is true for inputs the workflow reads as a typed value (input_type "direct",
	// select, dynamic_select). Every other input is read as a column id, so a typed value
	// there would reach the provider empty.
	direct bool
	// placeholder is true for input_type "direct" text-like inputs (not select/dynamic_select):
	// the backend reads {{columnUUID}} in them as the dependency, so a column goes in as one.
	placeholder bool
}

// isPlaceholderParam mirrors services.isPlaceholderDirectParam.
func isPlaceholderParam(p map[string]interface{}) bool {
	it, _ := p["input_type"].(string)
	t, _ := p["type"].(string)
	return it == models.InputTypeDirect && t != "select" && t != "multi_select" && t != "dynamic_select"
}

func actionInputs(a responses.ActionResponse) []actionParam {
	var params []actionParam
	for _, p := range schemaParams(a.InputParameterSchema) {
		name, _ := p["name"].(string)
		if name == "" {
			continue
		}
		optional, _ := p["optional"].(bool)
		required, has := p["required"].(bool)
		if !has {
			required = !optional
		}
		params = append(params, actionParam{name: name, required: required, direct: models.IsDirectValueInputParam(p), placeholder: isPlaceholderParam(p)})
	}
	return params
}

// buildInputMapping validates inputs against the allowed parameter names and returns the
// backend's input_mapping: a column id for a column input, the literal text for a value.
func buildInputMapping(ix columnIndex, params []actionParam, inputs map[string]inputArg, what string) (map[string]any, error) {
	if len(inputs) > maxColumnInputs {
		return nil, invalidArgs("inputs must have at most " + strconv.Itoa(maxColumnInputs) + " entries")
	}
	known := map[string]actionParam{}
	names := make([]string, 0, len(params))
	for _, p := range params {
		known[p.name] = p
		names = append(names, p.name)
	}
	sort.Strings(names)
	mapping := map[string]any{}
	usedBy := map[string]string{}
	keys := make([]string, 0, len(inputs))
	for k := range inputs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, name := range keys {
		in := inputs[name]
		if _, ok := known[name]; !ok {
			return nil, invalidArgs(fmt.Sprintf("%s has no input %q; its inputs are: %s", what, validPrefix(name, 100), nameList(names)))
		}
		if (in.Column == nil) == (in.Value == nil) {
			return nil, invalidArgs(fmt.Sprintf("inputs.%s needs exactly one of column or value", name))
		}
		// A credential input is never filled from the agent, as a literal or through a cell.
		if credentialName(name) {
			return nil, invalidArgs(fmt.Sprintf("inputs.%s is a credential input. %s", name, credentialHint))
		}
		if in.Value != nil {
			// The workflow reads a value starting with { as a cross-table reference
			// (utils/substitution.go) and the backend reads {{...}} as a column template: neither
			// is a literal. Column references go through {"column": ...} only.
			if trimmed := strings.TrimSpace(*in.Value); strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") ||
				strings.Contains(*in.Value, "{{") || strings.Contains(*in.Value, "}}") {
				return nil, invalidArgs(fmt.Sprintf("inputs.%s value must be plain text: it may not start with { or [ or contain {{ or }}. "+
					"To use a column, pass {\"column\": column id or name} for a column of this table", name))
			}
			if credentialValue(*in.Value) {
				return nil, invalidArgs(fmt.Sprintf("inputs.%s looks like a credential. %s", name, credentialHint))
			}
			if len(*in.Value) > maxLiteralInputBytes {
				return nil, invalidArgs(fmt.Sprintf("inputs.%s value must be at most %d bytes", name, maxLiteralInputBytes))
			}
			if *in.Value == "" {
				return nil, invalidArgs(fmt.Sprintf("inputs.%s value is empty", name))
			}
			if _, err := parseUUID("value", *in.Value); err == nil {
				return nil, invalidArgs(fmt.Sprintf("inputs.%s value is a UUID, which the server would read as a column; use {\"column\": ...}", name))
			}
			if !known[name].direct {
				return nil, invalidArgs(fmt.Sprintf("inputs.%s takes a column, not a typed value: the server reads this input as a column id. "+
					"Add a text column holding the value and pass {\"column\": its id or name}", name))
			}
			mapping[name] = *in.Value
			continue
		}
		col, err := ix.resolve(*in.Column)
		if err != nil {
			return nil, invalidArgs(fmt.Sprintf("inputs.%s: %s", name, err.(*ToolError).Message))
		}
		if other, dup := usedBy[col.ID]; dup {
			return nil, invalidArgs(fmt.Sprintf("inputs %s and %s both use column %s; one column can feed only one input", other, name, col.ID))
		}
		usedBy[col.ID] = name
		if known[name].placeholder {
			mapping[name] = "{{" + strings.ToLower(col.ID) + "}}"
		} else {
			mapping[name] = col.ID
		}
	}
	var missing []string
	for _, p := range params {
		if _, ok := mapping[p.name]; p.required && !ok {
			missing = append(missing, p.name)
		}
	}
	if len(missing) > 0 {
		return nil, invalidArgs(fmt.Sprintf("%s needs these inputs: %s", what, nameList(missing)))
	}
	return mapping, nil
}

func runSettings(autoRun bool) map[string]any {
	return map[string]any{
		"auto_trigger":    autoRun,
		"depends_on":      []any{},
		"trigger_columns": []any{},
		"run_conditions":  nil,
	}
}

// baseRunSettings is the run_settings an update starts from. With a session it is the stored
// value (or the default). An API token sees only run settings rebuilt from the server's summary,
// without run_conditions or the real trigger_columns, so the update sends only the keys it
// changes and the server keeps the stored rest.
func baseRunSettings(c *Client, col responses.ColumnResponse) map[string]any {
	rs := map[string]any{}
	if c.apiMode() {
		return rs
	}
	for k, v := range runSettingsOf(col) {
		rs[k] = v
	}
	if len(rs) == 0 {
		rs = runSettings(false)
	}
	return rs
}

type addColumnArgs struct {
	TableID             string              `json:"table_id"`
	Name                string              `json:"name"`
	Kind                string              `json:"kind"`
	DataType            string              `json:"data_type"`
	Formula             *string             `json:"formula"`
	ActionID            string              `json:"action_id"`
	Inputs              map[string]inputArg `json:"inputs"`
	Outputs             []string            `json:"outputs"`
	IntegrationID       string              `json:"integration_id"`
	Prompt              *string             `json:"prompt"`
	SystemPrompt        *string             `json:"system_prompt"`
	ModelID             string              `json:"model_id"`
	OutputType          string              `json:"output_type"`
	WaterfallTemplateID string              `json:"waterfall_template_id"`
	AutoRun             *bool               `json:"auto_run"`
	AcknowledgeSchedule bool                `json:"acknowledge_scheduled_table"`
	WorkspaceID         string              `json:"workspace_id"`
}

// onlyFields rejects arguments that belong to another kind.
func (a addColumnArgs) onlyFields(allowed ...string) error {
	set := map[string]bool{}
	for _, f := range allowed {
		set[f] = true
	}
	present := map[string]bool{
		"data_type":             a.DataType != "",
		"formula":               a.Formula != nil,
		"action_id":             a.ActionID != "",
		"inputs":                a.Inputs != nil,
		"outputs":               a.Outputs != nil,
		"integration_id":        a.IntegrationID != "",
		"prompt":                a.Prompt != nil,
		"system_prompt":         a.SystemPrompt != nil,
		"model_id":              a.ModelID != "",
		"output_type":           a.OutputType != "",
		"waterfall_template_id": a.WaterfallTemplateID != "",
		"auto_run":              a.AutoRun != nil,
	}
	var extra []string
	for f, on := range present {
		if on && !set[f] {
			extra = append(extra, f)
		}
	}
	if len(extra) > 0 {
		sort.Strings(extra)
		return invalidArgs(fmt.Sprintf("kind %q does not take: %s", a.Kind, strings.Join(extra, ", ")))
	}
	return nil
}

func addColumnHandler(cfg Config, c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args addColumnArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		tableID, err := parseUUID("table_id", args.TableID)
		if err != nil {
			return nil, err
		}
		name, err := checkName("name", args.Name)
		if err != nil {
			return nil, err
		}
		switch args.Kind {
		case "text":
			err = args.onlyFields("data_type")
		case "formula":
			err = args.onlyFields("data_type", "formula", "auto_run")
		case "enrichment":
			err = args.onlyFields("action_id", "inputs", "outputs", "integration_id", "auto_run")
		case "ai":
			err = args.onlyFields("prompt", "system_prompt", "model_id", "output_type", "auto_run")
		case "waterfall":
			err = args.onlyFields("data_type", "waterfall_template_id", "inputs", "auto_run")
		default:
			err = invalidArgs("kind must be one of text, formula, enrichment, ai, waterfall")
		}
		if err != nil {
			return nil, err
		}
		dataType, err := checkDataType(args.DataType)
		if err != nil {
			return nil, err
		}
		autoRun := args.AutoRun != nil && *args.AutoRun
		if autoRun && !cfg.AllowAutoRun {
			return nil, autoRunFlagRefused()
		}
		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		if (args.Kind == "enrichment" || args.Kind == "ai" || args.Kind == "waterfall") && c.apiMode() {
			return nil, refuseInTokenMode("an " + args.Kind + " column")
		}
		table, err := getTable(ctx, c, tableID, workspaceID)
		if err != nil {
			return nil, err
		}
		// Paid kinds are checked against the table's schedule and webhook before anything is
		// created; plain and formula columns spend nothing.
		var schedule scheduleState
		paidKind := args.Kind == "enrichment" || args.Kind == "ai" || args.Kind == "waterfall"
		if paidKind {
			if schedule, err = scheduledTableGate(ctx, cfg, c, workspaceID, table, args.AcknowledgeSchedule, "add a paid column"); err != nil {
				return nil, err
			}
		} else {
			schedule = tableSchedule(ctx, c, workspaceID, table)
		}
		ix := columnIndex{cols: table.Columns}

		req := requests.CreateColumnRequest{DisplayName: name, DataType: dataType}
		var notes []string
		switch args.Kind {
		case "text":
			req.ColumnType = "static"
		case "formula":
			if args.Formula == nil || strings.TrimSpace(*args.Formula) == "" {
				return nil, invalidArgs("kind formula needs formula")
			}
			formula, refs, err := rewriteRefs(ix, "formula", *args.Formula)
			if err != nil {
				return nil, err
			}
			deps := make([]any, 0, len(refs))
			for _, id := range refs {
				deps = append(deps, id)
			}
			rs := runSettings(autoRun)
			rs["depends_on"] = deps
			req.ColumnType = "derived"
			req.DerivedConfig = map[string]any{"formula": formula, "run_settings": rs}
		case "enrichment":
			if err := buildEnrichment(ctx, cfg, c, ix, workspaceID, args, autoRun, &req); err != nil {
				return nil, err
			}
		case "ai":
			if err := buildAI(ctx, c, ix, workspaceID, args, &req); err != nil {
				return nil, err
			}
		case "waterfall":
			if err := buildWaterfall(ctx, cfg, c, ix, workspaceID, args, autoRun, &req); err != nil {
				return nil, err
			}
		}
		// Belt and braces: nothing this tool builds may carry an HTTP endpoint or webhook.
		probe := responses.ColumnResponse{ColumnType: req.ColumnType, ProcessorConfig: req.ProcessorConfig, OutConfig: req.OutConfig, WebhookConfigID: req.WebhookConfigID}
		if ColumnSendsHTTP(probe) {
			return nil, &ToolError{Code: "http_column_refused", Message: "texau-mcp cannot create columns that send HTTP requests; a person must add them in the web app"}
		}
		// A paid column the gate let onto a scheduled table runs on every row of every
		// scheduled run: one run is priced from the catalog and reserved first.
		var scheduled scheduledCharge
		if paidKind {
			if scheduled, err = chargeScheduledNewColumn(ctx, cfg, c, workspaceID, tableID, schedule, args, req); err != nil {
				return nil, err
			}
		}

		col, err := createColumn(ctx, c, tableID, workspaceID, req)
		scheduled.reserved.settle(err)
		if err != nil {
			return nil, err
		}
		// Column names are table text the agent did not all choose (child columns come from
		// the action's outputs), so the result has the notice.
		result := map[string]any{"column": columnSummary(c, col), "notice": NamesNotice}
		scheduled.addTo(result)

		// The backend always creates AI columns with auto-run off; turn it on afterwards only on request.
		if args.Kind == "ai" && autoRun {
			rs := runSettings(true)
			if existing := runSettingsOf(col); existing != nil {
				for k, v := range existing {
					rs[k] = v
				}
				rs["auto_trigger"] = true
			}
			var updated responses.ColumnResponse
			upd := requests.UpdateColumnRequest{ProcessorConfig: map[string]any{"run_settings": rs}}
			if err := c.Do(ctx, http.MethodPatch, "/tables/"+tableID+"/columns/"+col.ID, nil, workspaceID, upd, &updated); err != nil {
				return partialFailure(err, "the column was created with auto-run off, but turning auto-run on failed",
					"Do not call add_column again: turn auto-run on with update_column (auto_run: true) on this column, "+
						"or leave it off.", map[string]any{
						"column": columnSummary(c, col),
					}), nil
			}
			col = updated
			result["column"] = columnSummary(c, col)
		}

		var childColumns []map[string]any
		after, err := getTable(ctx, c, tableID, workspaceID)
		if err == nil {
			var children []map[string]any
			var earlierAutoRuns []responses.ColumnResponse
			for _, other := range after.Columns {
				if other.ID == col.ID {
					continue
				}
				isChild := other.ParentColumnID != nil && strings.EqualFold(*other.ParentColumnID, col.ID)
				if !isChild && col.WaterfallGroupID != nil && other.WaterfallGroupID != nil && *other.WaterfallGroupID == *col.WaterfallGroupID {
					isChild = true
				}
				if isChild {
					children = append(children, columnSummary(c, other))
					continue
				}
				if columnAutoRuns(other) && other.ColumnOrder < col.ColumnOrder {
					earlierAutoRuns = append(earlierAutoRuns, other)
				}
			}
			if children == nil {
				children = []map[string]any{}
			}
			childColumns = children
			if len(earlierAutoRuns) > 0 {
				notes = append(notes, "Earlier columns auto-run and also run every later column, this one included: "+
					columnIDList(earlierAutoRuns)+". Editing their inputs can spend credits on this column without run_table.")
			}
		} else {
			notes = append(notes, "The column was created, but reading the table back failed; call get_table_schema for its child columns.")
		}
		if args.Kind != "text" {
			if autoRun {
				notes = append(notes, "Auto-run is ON because you asked: the server runs this column by itself when its inputs change, spending credits outside max_credits.")
			} else {
				notes = append(notes, "Auto-run is off.")
			}
			notes = append(notes, noRunNote)
		}
		if notes == nil {
			notes = []string{}
		}
		result["notes"] = capStrings(notes, maxLabelsListed, 1000)
		addScheduleNote(result, schedule)
		if childColumns != nil {
			fitListIn(result, result, "childColumns", childColumns)
		}
		return &ToolResult{Structured: result}, nil
	}
}

// checkActionUsable refuses actions add_column must not build: inactive ones, ones list_actions
// does not offer (multi-result or not public; GET /actions/:id returns them, the filtered list
// does not, and ActionResponse has no outputsMultipleResults field), and ones the column guard
// does not permit.
func checkActionUsable(ctx context.Context, cfg Config, c *Client, workspaceID string, action responses.ActionResponse) error {
	if !action.IsActive {
		return invalidArgs("action " + action.ID + " is inactive; call list_actions")
	}
	listed, err := actionListed(ctx, c, workspaceID, action)
	if err != nil {
		return err
	}
	if !listed {
		return invalidArgs("action " + action.ID + " is not one list_actions offers (it returns many results per row, or is not public); texau-mcp builds only row-by-row enrichment")
	}
	guard := newColumnGuard(cfg, c, workspaceID)
	if v := classifyAction(action); !guard.permits(v) {
		return refusal(v, "a column with action "+action.ID, "create")
	}
	return nil
}

// actionListed reports whether the action is in GET /actions filtered to active, public,
// single-result actions of its package. The package's listed ids are cached on the client for
// actionVerdictTTL, so the actions of one package cost one list call.
func actionListed(ctx context.Context, c *Client, workspaceID string, action responses.ActionResponse) (bool, error) {
	if action.PackageID == nil || strings.TrimSpace(*action.PackageID) == "" {
		return false, nil
	}
	ids, err := c.listedActionIDs(ctx, workspaceID, *action.PackageID)
	if err != nil {
		return false, err
	}
	return ids[strings.ToLower(action.ID)], nil
}

// listedActionIDs returns the ids list_actions offers for a package (up to 5 pages).
func (c *Client) listedActionIDs(ctx context.Context, workspaceID, packageID string) (map[string]bool, error) {
	key := strings.ToLower(workspaceID) + "/package/" + strings.ToLower(packageID)
	c.verdictMu.Lock()
	cached, ok := c.listedPackages[key]
	c.verdictMu.Unlock()
	if ok && time.Since(cached.at) <= actionVerdictTTL {
		return cached.ids, nil
	}
	ids := map[string]bool{}
	for page := 1; page <= 5; page++ {
		q := pageQuery(page, "")
		q.Set("packageId", packageID)
		q.Set("isActive", "true")
		q.Set("outputsMultipleResults", "false")
		// GetActions writes {"data":{"all","suggested"},"pagination"} directly.
		var body responses.GetActionsResponse
		if err := c.DoRawPaced(ctx, http.MethodGet, "/actions", q, workspaceID, nil, &body); err != nil {
			return nil, err
		}
		for _, a := range body.Data.All {
			ids[strings.ToLower(a.ID)] = true
		}
		if len(body.Data.All) < catalogPageSize || page*catalogPageSize >= body.Pagination.Total {
			break
		}
	}
	c.verdictMu.Lock()
	if c.listedPackages == nil {
		c.listedPackages = map[string]listedPackage{}
	}
	c.listedPackages[key] = listedPackage{ids: ids, at: time.Now()}
	c.verdictMu.Unlock()
	return ids, nil
}

func getAction(ctx context.Context, c *Client, workspaceID, actionID string) (responses.ActionResponse, error) {
	// GetActionByID writes {"message","data": ActionResponse} without actionConfig and package.
	var action responses.ActionResponse
	if err := c.Do(ctx, http.MethodGet, "/actions/"+actionID, nil, workspaceID, nil, &action); err != nil {
		var te *ToolError
		if errors.As(err, &te) && te.Code == "not_found" {
			return action, invalidArgs("no action with id " + actionID + "; call list_actions")
		}
		return action, err
	}
	return action, nil
}

// richAPIIntegrationHint answers an agent that passes the workspace's RichAPI connection. That key
// has its own connect-only package, and actions from the RichAPI catalog never need it passed.
func richAPIIntegrationHint(cfg Config, integrationID string) string {
	if cfg.PlatformProviders {
		return "integration " + integrationID + " is not used: RichAPI actions run on TexAu credits; leave integration_id out"
	}
	return "integration " + integrationID + " is the workspace's RichAPI key, which RichAPI actions use without integration_id; leave integration_id out"
}

// checkIntegration confirms the integration is one of the workspace's and, when both are known,
// that it belongs to the action's provider.
func checkIntegration(ctx context.Context, cfg Config, c *Client, workspaceID, integrationID string, packageID *string) error {
	var body responses.IntegrationConnectionListResponse
	if err := c.DoRaw(ctx, http.MethodGet, "/workspaces/"+workspaceID+"/integrations/connections", nil, workspaceID, nil, &body); err != nil {
		return err
	}
	for _, conn := range body.Data {
		if !strings.EqualFold(conn.ID, integrationID) {
			continue
		}
		if packageID != nil && *packageID != "" && conn.PackageID != "" && !strings.EqualFold(conn.PackageID, *packageID) {
			if strings.EqualFold(conn.PackageKey, "richapi") {
				return invalidArgs(richAPIIntegrationHint(cfg, integrationID))
			}
			return invalidArgs("integration " + integrationID + " is for " + validPrefix(conn.ProviderName, 100) + ", not this action's provider; call list_integrations")
		}
		return nil
	}
	return invalidArgs("no integration with id " + integrationID + " in this workspace; call list_integrations")
}

func buildEnrichment(ctx context.Context, cfg Config, c *Client, ix columnIndex, workspaceID string, args addColumnArgs, autoRun bool, req *requests.CreateColumnRequest) error {
	actionID, err := parseUUID("action_id", args.ActionID)
	if err != nil {
		return invalidArgs("kind enrichment needs action_id from list_actions")
	}
	action, err := getAction(ctx, c, workspaceID, actionID)
	if err != nil {
		return err
	}
	if err := checkActionUsable(ctx, cfg, c, workspaceID, action); err != nil {
		return err
	}
	inputs := args.Inputs
	if inputs == nil {
		inputs = map[string]inputArg{}
	}
	mapping, err := buildInputMapping(ix, actionInputs(action), inputs, "action "+validPrefix(action.DisplayName, 100))
	if err != nil {
		return err
	}
	var outputNames []string
	for _, p := range schemaParams(action.OutputParameterSchema) {
		if n, _ := p["name"].(string); n != "" {
			outputNames = append(outputNames, n)
		}
	}
	outputMapping := map[string]any{}
	if args.Outputs == nil {
		for _, n := range outputNames {
			outputMapping[n] = true
		}
	} else {
		for _, want := range args.Outputs {
			found := false
			for _, n := range outputNames {
				if n == want {
					found = true
				}
			}
			if !found {
				return invalidArgs(fmt.Sprintf("action has no output %q; its outputs are: %s", validPrefix(want, 100), nameList(outputNames)))
			}
			outputMapping[want] = true
		}
	}
	if args.IntegrationID != "" {
		integrationID, err := parseUUID("integration_id", args.IntegrationID)
		if err != nil {
			return err
		}
		if err := checkIntegration(ctx, cfg, c, workspaceID, integrationID, action.PackageID); err != nil {
			return err
		}
		req.AccountID = &integrationID
	}
	req.ColumnType = "processor"
	req.DataType = "json"
	req.ActionID = &actionID
	req.ProcessorConfig = map[string]any{
		"action_id":      actionID,
		"input_mapping":  mapping,
		"output_mapping": outputMapping,
		"run_settings":   runSettings(autoRun),
	}
	return nil
}

func buildAI(ctx context.Context, c *Client, ix columnIndex, workspaceID string, args addColumnArgs, req *requests.CreateColumnRequest) error {
	if args.Prompt == nil || strings.TrimSpace(*args.Prompt) == "" {
		return invalidArgs("kind ai needs prompt")
	}
	prompt, refs, err := rewriteRefs(ix, "prompt", *args.Prompt)
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return invalidArgs("prompt must reference at least one column as {{Column name}}, or every row gets the same answer")
	}
	systemPrompt := ""
	if args.SystemPrompt != nil {
		if systemPrompt, _, err = rewriteRefs(ix, "system_prompt", *args.SystemPrompt); err != nil {
			return err
		}
	}
	outputType := args.OutputType
	if outputType == "" {
		outputType = "text"
	}
	if outputType != "text" && outputType != "json" {
		return invalidArgs("output_type must be text or json")
	}
	// ListAIModels writes {"message","data": []AIModelResponse}.
	var models []responses.AIModelResponse
	if err := c.Do(ctx, http.MethodGet, "/ai-models", nil, workspaceID, nil, &models); err != nil {
		return err
	}
	var model *responses.AIModelResponse
	if args.ModelID != "" {
		modelID, err := parseUUID("model_id", args.ModelID)
		if err != nil {
			return err
		}
		for i := range models {
			if strings.EqualFold(models[i].ID, modelID) && models[i].IsActive {
				model = &models[i]
			}
		}
		if model == nil {
			return invalidArgs("no active AI model with id " + modelID + "; call list_actions with catalog ai_models")
		}
	} else {
		for i := range models {
			if models[i].IsActive {
				model = &models[i]
				break
			}
		}
		if model == nil {
			return invalidArgs("this server has no active AI model")
		}
	}
	if model.MaxInputCharacter > 0 && len(prompt) > model.MaxInputCharacter {
		return invalidArgs(fmt.Sprintf("prompt is %d characters; model %s takes at most %d", len(prompt), validPrefix(model.Name, 100), model.MaxInputCharacter))
	}
	maxInput := model.MaxInputCharacter
	if maxInput <= 0 {
		maxInput = maxPromptBytes
	}
	maxOutput := model.MaxOutputTokens
	if maxOutput <= 0 {
		maxOutput = 1000
	}
	req.ColumnType = "processor"
	req.DataType = "text"
	if outputType == "json" {
		req.DataType = "json"
	}
	// CreateTableColumn reads processorConfig.promptConfig, creates the prompt, then rebuilds
	// processorConfig with auto_trigger false.
	req.ProcessorConfig = map[string]any{
		"promptConfig": map[string]any{
			"name":              validPrefix(req.DisplayName, 255),
			"description":       mcpPromptDescription,
			"source":            "user",
			"modelId":           model.ID,
			"userPrompt":        prompt,
			"systemPrompt":      systemPrompt,
			"outputType":        outputType,
			"temperature":       defaultAITemperature,
			"maxInputCharacter": maxInput,
			"maxOutputTokens":   maxOutput,
		},
		"input_mapping": map[string]any{},
		"run_settings":  runSettings(false),
	}
	return nil
}

func getWaterfallTemplate(ctx context.Context, c *Client, workspaceID, id string) (responses.WaterfallTemplateResponse, error) {
	// GetWaterfallTemplate writes WaterfallTemplateResponse directly.
	var tmpl responses.WaterfallTemplateResponse
	if err := c.DoRaw(ctx, http.MethodGet, "/waterfall-templates/"+id, nil, workspaceID, nil, &tmpl); err != nil {
		var te *ToolError
		if errors.As(err, &te) && te.Code == "not_found" {
			return tmpl, invalidArgs("no waterfall template with id " + id + "; call list_templates with kind waterfall")
		}
		return tmpl, err
	}
	return tmpl, nil
}

// waterfallInputs decodes aggregatedInputMapping: an array of {name, optional, ...}
// (services.validateWaterfallInputMapping). An object keyed by name is read too.
func waterfallInputs(raw json.RawMessage) []actionParam {
	var list []map[string]any
	if json.Unmarshal(raw, &list) == nil {
		var params []actionParam
		for _, f := range list {
			name, _ := f["name"].(string)
			if name == "" {
				continue
			}
			optional, _ := f["optional"].(bool)
			params = append(params, actionParam{name: name, required: !optional, direct: models.IsDirectValueInputParam(f)})
		}
		return params
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		var params []actionParam
		for name := range obj {
			params = append(params, actionParam{name: name, required: false})
		}
		sort.Slice(params, func(i, j int) bool { return params[i].name < params[j].name })
		return params
	}
	return nil
}

func buildWaterfall(ctx context.Context, cfg Config, c *Client, ix columnIndex, workspaceID string, args addColumnArgs, autoRun bool, req *requests.CreateColumnRequest) error {
	templateID, err := parseUUID("waterfall_template_id", args.WaterfallTemplateID)
	if err != nil {
		return invalidArgs("kind waterfall needs waterfall_template_id from list_templates kind waterfall")
	}
	tmpl, err := getWaterfallTemplate(ctx, c, workspaceID, templateID)
	if err != nil {
		return err
	}
	// Each provider column runs one action of the sequence.
	guard := newColumnGuard(cfg, c, workspaceID)
	for _, actionID := range tmpl.ActionSequence {
		v, err := guard.action(ctx, actionID)
		if err != nil {
			return err
		}
		if !guard.permits(v) {
			return refusal(v, "a waterfall whose provider action "+validPrefix(actionID, 64)+" is not permitted", "create")
		}
	}
	inputs := args.Inputs
	if inputs == nil {
		inputs = map[string]inputArg{}
	}
	mapping, err := buildInputMapping(ix, waterfallInputs(tmpl.AggregatedInputMapping), inputs, "waterfall "+validPrefix(tmpl.TemplateName, 100))
	if err != nil {
		return err
	}
	req.ColumnType = "processor"
	req.WaterfallTemplateID = &templateID
	// The backend copies run_settings.auto_trigger to every provider column and to the parent.
	req.ProcessorConfig = map[string]any{
		"input_mapping": mapping,
		"run_settings":  runSettings(autoRun),
	}
	return nil
}

type updateColumnArgs struct {
	TableID       string              `json:"table_id"`
	ColumnID      string              `json:"column_id"`
	Name          *string             `json:"name"`
	AutoRun       *bool               `json:"auto_run"`
	Formula       *string             `json:"formula"`
	Inputs        map[string]inputArg `json:"inputs"`
	IntegrationID string              `json:"integration_id"`
	// AcknowledgeSchedule accepts auto-run on a table with a schedule or incoming webhook.
	AcknowledgeSchedule bool   `json:"acknowledge_scheduled_table"`
	WorkspaceID         string `json:"workspace_id"`
}

// runSettingsKey returns which config holds the column's run_settings, or where it belongs.
func runSettingsKey(col responses.ColumnResponse) string {
	for _, pair := range []struct {
		key string
		cfg map[string]any
	}{{"processor", col.ProcessorConfig}, {"derived", col.DerivedConfig}, {"datasource", col.DatasourceConfig}, {"out", col.OutConfig}} {
		if pair.cfg == nil {
			continue
		}
		if _, present, ok := configValue(pair.cfg, "run_settings"); present && ok {
			return pair.key
		}
	}
	return col.ColumnType
}

func setConfig(req *requests.UpdateColumnRequest, key string, cfg map[string]any) {
	switch key {
	case "processor":
		req.ProcessorConfig = cfg
	case "derived":
		req.DerivedConfig = cfg
	case "datasource":
		req.DatasourceConfig = cfg
	case "out":
		req.OutConfig = cfg
	}
}

func updateColumnHandler(cfg Config, c *Client) func(context.Context, json.RawMessage) (*ToolResult, error) {
	return func(ctx context.Context, raw json.RawMessage) (*ToolResult, error) {
		var args updateColumnArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		tableID, err := parseUUID("table_id", args.TableID)
		if err != nil {
			return nil, err
		}
		columnID, err := parseUUID("column_id", args.ColumnID)
		if err != nil {
			return nil, err
		}
		if args.Name == nil && args.AutoRun == nil && args.Formula == nil && args.Inputs == nil && args.IntegrationID == "" {
			return nil, invalidArgs("nothing to change: pass name, auto_run, formula, inputs or integration_id")
		}
		if args.AutoRun != nil && *args.AutoRun && !cfg.AllowAutoRun {
			return nil, autoRunFlagRefused()
		}
		workspaceID, err := workspaceFor(ctx, c, args.WorkspaceID)
		if err != nil {
			return nil, err
		}
		table, err := getTable(ctx, c, tableID, workspaceID)
		if err != nil {
			return nil, err
		}
		var col *responses.ColumnResponse
		for i := range table.Columns {
			if strings.EqualFold(table.Columns[i].ID, columnID) {
				col = &table.Columns[i]
			}
		}
		if col == nil {
			return nil, &ToolError{Code: "not_found", Message: "no column " + columnID + " in this table; call get_table_schema"}
		}
		// Turning auto-run off, and nothing else, only reduces what can happen: it is allowed on
		// any column. Every other change goes through the column guard.
		offOnly := args.AutoRun != nil && !*args.AutoRun && args.Name == nil && args.Formula == nil &&
			args.Inputs == nil && args.IntegrationID == ""
		if offOnly {
			return autoRunOff(ctx, c, tableID, workspaceID, *col)
		}
		if args.AutoRun != nil && *args.AutoRun {
			if _, err := scheduledTableGate(ctx, cfg, c, workspaceID, table, args.AcknowledgeSchedule, "turn auto-run on"); err != nil {
				return nil, err
			}
		}
		guard := newColumnGuard(cfg, c, workspaceID)
		if err := guard.require(ctx, []responses.ColumnResponse{*col}, "change"); err != nil {
			return nil, err
		}
		ix := columnIndex{cols: table.Columns}
		var req requests.UpdateColumnRequest
		// simulated is the column as it will be after the change, for the HTTP check.
		simulated := *col
		simulated.ProcessorConfig = deepCopyMap(col.ProcessorConfig)
		simulated.DerivedConfig = deepCopyMap(col.DerivedConfig)
		simulated.DatasourceConfig = deepCopyMap(col.DatasourceConfig)
		simulated.OutConfig = deepCopyMap(col.OutConfig)
		var notes []string

		if args.Name != nil {
			name, err := checkName("name", *args.Name)
			if err != nil {
				return nil, err
			}
			req.DisplayName = &name
		}
		if args.Formula != nil {
			if col.ColumnType != "derived" || col.WaterfallGroupID != nil {
				return nil, invalidArgs("formula applies only to formula columns")
			}
			if strings.TrimSpace(*args.Formula) == "" {
				return nil, invalidArgs("formula must not be empty")
			}
			formula, refs, err := rewriteRefs(ix, "formula", *args.Formula)
			if err != nil {
				return nil, err
			}
			for _, id := range refs {
				if strings.EqualFold(id, col.ID) {
					return nil, invalidArgs("a formula cannot reference its own column")
				}
			}
			if req.DerivedConfig == nil {
				req.DerivedConfig = map[string]any{}
			}
			req.DerivedConfig["formula"] = formula
			// depends_on follows the new references; the rest of run_settings is kept.
			rs := baseRunSettings(c, *col)
			deps := make([]any, 0, len(refs))
			for _, id := range refs {
				deps = append(deps, id)
			}
			rs["depends_on"] = deps
			req.DerivedConfig["run_settings"] = rs
		}
		if (args.Inputs != nil || args.IntegrationID != "") && c.apiMode() {
			return nil, refuseInTokenMode("changing an enrichment column's inputs or integration")
		}
		if args.Inputs != nil || args.IntegrationID != "" {
			if col.ActionID == nil || *col.ActionID == "" || col.ColumnType != "processor" || col.WaterfallGroupID != nil {
				return nil, invalidArgs("inputs and integration_id apply only to enrichment columns")
			}
			action, err := getAction(ctx, c, workspaceID, *col.ActionID)
			if err != nil {
				return nil, err
			}
			if args.Inputs != nil {
				mapping, err := buildInputMapping(ix, actionInputs(action), args.Inputs, "action "+validPrefix(action.DisplayName, 100))
				if err != nil {
					return nil, err
				}
				if req.ProcessorConfig == nil {
					req.ProcessorConfig = map[string]any{}
				}
				req.ProcessorConfig["input_mapping"] = mapping
				simulated.ProcessorConfig["input_mapping"] = mapping
			}
			if args.IntegrationID != "" {
				integrationID, err := parseUUID("integration_id", args.IntegrationID)
				if err != nil {
					return nil, err
				}
				if err := checkIntegration(ctx, cfg, c, workspaceID, integrationID, action.PackageID); err != nil {
					return nil, err
				}
				req.AccountID = &integrationID
			}
		}
		// guardDownstream refuses when an auto-run of the column, as it will be after the change,
		// would also run a later column this server may not run.
		guardDownstream := func(sim responses.ColumnResponse) error {
			cols := make([]responses.ColumnResponse, 0, len(table.Columns))
			for _, other := range table.Columns {
				if strings.EqualFold(other.ID, col.ID) {
					cols = append(cols, sim)
					continue
				}
				cols = append(cols, other)
			}
			for _, reached := range downstreamFrom(cols, sim) {
				v, err := guard.column(ctx, reached)
				if err != nil {
					return err
				}
				if !guard.permits(v) {
					te := refusal(v, "column "+reached.ID, "auto-run").(*ToolError)
					te.Message = "an auto-run of this column would also run every later column; " + te.Message + " Leave auto-run off."
					return te
				}
			}
			return nil
		}

		if args.AutoRun != nil {
			switch col.ColumnType {
			case "processor", "derived", "out":
			default:
				return nil, invalidArgs("auto_run applies only to columns a run computes (processor, derived, out)")
			}
			key := runSettingsKey(*col)
			rs := baseRunSettings(c, *col)
			// A formula change above already holds the new depends_on.
			if key == "derived" && req.DerivedConfig != nil {
				if pending, ok := req.DerivedConfig["run_settings"].(map[string]any); ok {
					rs = pending
				}
			}
			rs["auto_trigger"] = *args.AutoRun
			cfg := map[string]any{}
			switch key {
			case "processor":
				if req.ProcessorConfig != nil {
					cfg = req.ProcessorConfig
				}
			case "derived":
				if req.DerivedConfig != nil {
					cfg = req.DerivedConfig
				}
			}
			// The backend replaces run_settings whole, so the whole object is sent.
			cfg["run_settings"] = rs
			setConfig(&req, key, cfg)
			if *args.AutoRun {
				sim := simulated
				switch key {
				case "processor":
					sim.ProcessorConfig = setKey(deepCopyMap(col.ProcessorConfig), "run_settings", rs)
				case "derived":
					sim.DerivedConfig = setKey(deepCopyMap(col.DerivedConfig), "run_settings", rs)
				case "out":
					sim.OutConfig = setKey(deepCopyMap(col.OutConfig), "run_settings", rs)
				}
				if err := guardDownstream(sim); err != nil {
					return nil, err
				}
				notes = append(notes, "Auto-run is ON because you asked: the server runs this column and every column after it by itself when its inputs change, spending credits outside max_credits.")
			} else {
				notes = append(notes, "Auto-run is off.")
			}
		}
		if req.ProcessorConfig != nil {
			for k, v := range req.ProcessorConfig {
				simulated.ProcessorConfig = setKey(simulated.ProcessorConfig, k, v)
			}
		}
		// A change that leaves an already auto-running column auto-running re-aims it: it needs
		// the same flag and downstream check as turning auto-run on.
		if args.AutoRun == nil && (args.Formula != nil || args.Inputs != nil || args.IntegrationID != "") && columnAutoRuns(simulated) {
			if !cfg.AllowAutoRun {
				return nil, autoRunFlagRefused()
			}
			if err := guardDownstream(simulated); err != nil {
				return nil, err
			}
		}
		if err := guard.require(ctx, []responses.ColumnResponse{simulated}, "change"); err != nil {
			return nil, err
		}
		// New inputs, a new integration or a new formula change what paid columns compute: a
		// schedule computes them again on every row. Gated and priced first.
		var scheduled scheduledCharge
		if args.Inputs != nil || args.IntegrationID != "" || args.Formula != nil {
			if scheduled, err = chargeScheduledColumns(ctx, cfg, c, workspaceID, table, args.AcknowledgeSchedule,
				affectedPaidColumns(table.Columns, []string{col.ID})); err != nil {
				return nil, err
			}
		}

		// UpdateTableColumn writes {"message","data": ColumnResponse}.
		var updated responses.ColumnResponse
		err = c.Do(ctx, http.MethodPatch, "/tables/"+tableID+"/columns/"+columnID, nil, workspaceID, req, &updated)
		scheduled.reserved.settle(err)
		if err != nil {
			return nil, err
		}
		notes = append(notes, noRunNote)
		result := map[string]any{
			"column": columnSummary(c, updated),
			"notes":  notes,
			"notice": NamesNotice,
		}
		addScheduleNote(result, scheduled.state)
		scheduled.addTo(result)
		return &ToolResult{Structured: result}, nil
	}
}

// autoRunOff sets auto_trigger false in every config of the column that holds run_settings
// (the backend reads the first, the engine the one of the column's type), keeping the rest of
// each run_settings, and sends the change. It needs no guard: it can only stop runs.
func autoRunOff(ctx context.Context, c *Client, tableID, workspaceID string, col responses.ColumnResponse) (*ToolResult, error) {
	switch col.ColumnType {
	case "processor", "derived", "out":
	default:
		return nil, invalidArgs("auto_run applies only to columns a run computes (processor, derived, out)")
	}
	var req requests.UpdateColumnRequest
	sim := col
	found := false
	for _, pair := range []struct {
		key string
		cfg map[string]any
	}{{"processor", col.ProcessorConfig}, {"derived", col.DerivedConfig}, {"datasource", col.DatasourceConfig}, {"out", col.OutConfig}} {
		rs, present, ok := configValue(pair.cfg, "run_settings")
		if !present {
			continue
		}
		found = true
		next := map[string]any{}
		if ok && !c.apiMode() {
			for k, v := range rs {
				if !strings.EqualFold(k, "auto_trigger") {
					next[k] = v
				}
			}
		}
		next["auto_trigger"] = false
		setConfig(&req, pair.key, map[string]any{"run_settings": next})
		cp := setKey(deepCopyMap(pair.cfg), "run_settings", next)
		switch pair.key {
		case "processor":
			sim.ProcessorConfig = cp
		case "derived":
			sim.DerivedConfig = cp
		case "datasource":
			sim.DatasourceConfig = cp
		case "out":
			sim.OutConfig = cp
		}
	}
	if !found {
		key := col.ColumnType
		if key == "static" {
			key = "processor"
		}
		rs := runSettings(false)
		if c.apiMode() {
			rs = map[string]any{"auto_trigger": false}
		}
		setConfig(&req, key, map[string]any{"run_settings": rs})
	}
	var updated responses.ColumnResponse
	if err := c.Do(ctx, http.MethodPatch, "/tables/"+tableID+"/columns/"+col.ID, nil, workspaceID, req, &updated); err != nil {
		return nil, err
	}
	notes := []string{"Auto-run is off.", noRunNote}
	if columnAutoTriggers(sim) {
		notes = append(notes, "A run settings key in another letter case still turns auto-run on for part of the "+
			"system; a person must fix this column in the web app.")
	}
	return &ToolResult{Structured: map[string]any{
		"column": columnSummary(c, updated),
		"notes":  notes,
		"notice": NamesNotice,
	}}, nil
}

func setKey(m map[string]any, k string, v any) map[string]any {
	if m == nil {
		m = map[string]any{}
	}
	m[k] = v
	return m
}

// deepCopyMap returns a JSON round-trip copy of m (nil stays nil).
func deepCopyMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}
