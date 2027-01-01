package tools

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"strconv"
	"strings"

	"go.laravel.com/ai"
)

// ActionField describes a single declared field in a WorkspaceActionTool schema.
type ActionField struct {
	Type     string // string, integer, number, money, boolean, ids, object, rows, date, datetime
	Required bool
	Enum     []string
	Fields   map[string]ActionField
}

// ActionDef describes one allowlisted WorkspaceActionTool operation.
type ActionDef struct {
	Name            string
	Label           string
	Route           string
	Abilities       []string
	Domains         []string
	Fields          map[string]ActionField
	FixedParameters map[string]string
	Execute         func(ctx context.Context, tc Context, args map[string]any) (map[string]any, error)
}

// NewWorkspaceActionTool builds an approval-gated DynamicTool matching App\Ai\Tools\WorkspaceActionTool.
func NewWorkspaceActionTool(tc Context, def ActionDef) ai.DynamicTool {
	desc := def.Label + ". Use live workspace lookups for record IDs and retain current required values on edits."
	props, required := buildActionSchemaProps(def.Fields)
	schema := buildToolSchemaFromMap(def.Name, desc, props, required)

	return ai.Dynamic(def.Name, desc, schema, func(ctx context.Context, rawArgs jsontext.Value) (any, error) {
		allowed, err := tc.allowsAny(ctx, def.Abilities)
		if err != nil {
			tc.logToolError(ctx, def.Name, "authorize", err)
			return safeMapError("Unable to complete that action right now. Please try again."), nil
		}
		if !allowed {
			return safeMapError("You do not have permission for this operation."), nil
		}

		belongs, err := userOwnsTeamScope(ctx, tc.User, tc.Team)
		if err != nil {
			tc.logToolError(ctx, def.Name, "team_scope", err)
			return safeMapError("You do not have access to this workspace."), nil
		}
		if !belongs {
			return safeMapError("You do not have access to this workspace."), nil
		}

		var args map[string]any
		if len(rawArgs) > 0 {
			if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
				return safeMapError("The operation contains unsupported form fields."), nil
			}
		}
		if args == nil {
			args = map[string]any{}
		}

		if !containsOnlyDeclaredFields(args, def.Fields) {
			return safeMapError("The operation contains unsupported form fields."), nil
		}

		if def.Execute == nil {
			return safeMapError("The operation could not be completed."), nil
		}

		result, err := def.Execute(ctx, tc, args)
		if err != nil {
			tc.logToolError(ctx, def.Name, "execute", err)
			return safeMapError("Unable to complete that action right now. Please try again."), nil
		}
		if result == nil {
			return safeMapError("The operation could not be completed."), nil
		}

		if saved, _ := result["saved"].(bool); saved {
			tc.recordAssistantAudit(ctx, "workspace_operation", "", nil, map[string]any{"operation": def.Name})
		}

		return result, nil
	}).NeedsApproval()
}

func buildActionSchemaProps(fields map[string]ActionField) (map[string]any, []string) {
	props := make(map[string]any, len(fields))
	var required []string

	for name, f := range fields {
		var p map[string]any
		switch f.Type {
		case "integer":
			p = map[string]any{"type": "integer"}
		case "number":
			p = map[string]any{"type": "number"}
		case "money":
			p = map[string]any{"type": "string", "description": "Decimal amount in major currency units, such as 1250.50"}
		case "boolean":
			p = map[string]any{"type": "boolean"}
		case "ids":
			p = map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}
		case "object":
			nested, nestedReq := buildActionSchemaProps(f.Fields)
			p = map[string]any{"type": "object", "properties": nested, "additionalProperties": false}
			if len(nestedReq) > 0 {
				p["required"] = nestedReq
			}
		case "rows":
			nested, nestedReq := buildActionSchemaProps(f.Fields)
			item := map[string]any{"type": "object", "properties": nested, "additionalProperties": false}
			if len(nestedReq) > 0 {
				item["required"] = nestedReq
			}
			p = map[string]any{"type": "array", "items": item}
		case "date":
			p = map[string]any{"type": "string", "description": "Date in YYYY-MM-DD format"}
		case "datetime":
			p = map[string]any{"type": "string", "description": "ISO 8601 date and time with the local UTC offset"}
		default:
			p = map[string]any{"type": "string"}
			if len(f.Enum) > 0 {
				p["enum"] = f.Enum
			}
		}

		props[name] = p
		if f.Required {
			required = append(required, name)
		}
	}

	return props, required
}

func containsOnlyDeclaredFields(args map[string]any, fields map[string]ActionField) bool {
	for name, val := range args {
		f, ok := fields[name]
		if !ok {
			return false
		}
		if val == nil || len(f.Fields) == 0 {
			continue
		}
		if f.Type == "rows" {
			rows, ok := val.([]any)
			if !ok {
				return false
			}
			for _, row := range rows {
				rm, ok := row.(map[string]any)
				if !ok || !containsOnlyDeclaredFields(rm, f.Fields) {
					return false
				}
			}
		} else if f.Type == "object" {
			om, ok := val.(map[string]any)
			if !ok || !containsOnlyDeclaredFields(om, f.Fields) {
				return false
			}
		}
	}
	return true
}

func argString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case float64:
		if s == float64(int64(s)) {
			return strconv.FormatInt(int64(s), 10)
		}
		return strconv.FormatFloat(s, 'f', -1, 64)
	case int64:
		return strconv.FormatInt(s, 10)
	case int:
		return strconv.Itoa(s)
	default:
		return ""
	}
}

func argStringPtr(args map[string]any, key string) *string {
	return strPtrIfNonEmpty(argString(args, key))
}

func argHasKey(args map[string]any, key string) bool {
	_, ok := args[key]
	return ok
}

func argInt64(args map[string]any, key string) int64 {
	v, ok := args[key]
	if !ok || v == nil {
		return 0
	}
	if id, ok := parsePositiveRecordID(v); ok {
		return id
	}
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	default:
		return 0
	}
}

func argInt64Ptr(args map[string]any, key string) *int64 {
	return int64PtrIfPositive(argInt64(args, key))
}

func argFloatPtr(args map[string]any, key string) *float64 {
	v, ok := args[key]
	if !ok || v == nil {
		return nil
	}
	switch n := v.(type) {
	case float64:
		return &n
	case int64:
		f := float64(n)
		return &f
	case int:
		f := float64(n)
		return &f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return nil
		}
		return &f
	default:
		return nil
	}
}

func argBool(args map[string]any, key string) bool {
	b, _ := args[key].(bool)
	return b
}

func argIDs(args map[string]any, key string) []int64 {
	raw, ok := args[key].([]any)
	if !ok {
		return nil
	}
	out := make([]int64, 0, len(raw))
	for _, elem := range raw {
		if id, ok := parsePositiveRecordID(elem); ok {
			out = append(out, id)
		}
	}
	return out
}
