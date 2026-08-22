package llm

import "context"

// Tool 工具
type Tool interface {
	// Desc 返回工具描述信息
	Desc() ToolDesc
	// Call 调用工具
	Call(ctx context.Context, args string) (string, error)
}

// ToolDesc 工具描述信息
type ToolDesc struct {
	// 工具名（用于标识）
	Name string `json:"name"`
	// 工具展示名（用于向用户展示）
	Title string `json:"title,omitempty"`
	// 描述
	Description string `json:"description,omitempty"`
	// 入参 JSON Schema
	InputSchema map[string]any `json:"inputSchema,omitempty"`
	// 出参 JSON Schema
	OutputSchema map[string]any `json:"outputSchema,omitempty"`
}
