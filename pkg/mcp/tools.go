package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/yhlooo/cllm/pkg/llm"
)

// LoadTools 加载工具
func LoadTools(ctx context.Context, sess *mcp.ClientSession) ([]llm.Tool, error) {
	ret, err := sess.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		return nil, fmt.Errorf("list tools error: %w", err)
	}

	if len(ret.Tools) == 0 {
		return nil, nil
	}

	tools := make([]llm.Tool, len(ret.Tools))
	for i, tool := range ret.Tools {
		tools[i] = &mcpTool{
			sess: sess,
			desc: tool,
		}
	}

	return tools, nil
}

type mcpTool struct {
	sess *mcp.ClientSession
	desc *mcp.Tool
}

var _ llm.Tool = (*mcpTool)(nil)

// Desc 返回工具描述信息
func (t *mcpTool) Desc() llm.ToolDesc {
	inputSchema, _ := t.desc.InputSchema.(map[string]any)
	outputSchema, _ := t.desc.OutputSchema.(map[string]any)
	return llm.ToolDesc{
		Name:         t.desc.Name,
		Description:  t.desc.Description,
		InputSchema:  inputSchema,
		OutputSchema: outputSchema,
	}
}

// Call 调用工具
func (t *mcpTool) Call(ctx context.Context, args string) (string, error) {
	ret, err := t.sess.CallTool(ctx, &mcp.CallToolParams{
		Name:      t.desc.Name,
		Arguments: args,
	})
	if err != nil {
		return "", err
	}

	if len(ret.Content) == 0 {
		return "", nil
	}
	if len(ret.Content) > 1 {
		retRaw, err := json.Marshal(ret.Content)
		if err != nil {
			return "", fmt.Errorf("encode tool call result error: %w", err)
		}
		return string(retRaw), nil
	}

	content := ret.Content[0]
	switch typed := content.(type) {
	case *mcp.TextContent:
		return typed.Text, nil
	default:
		retRaw, err := json.Marshal(ret.Content)
		if err != nil {
			return "", fmt.Errorf("encode tool call result error: %w", err)
		}
		return string(retRaw), nil
	}
}
