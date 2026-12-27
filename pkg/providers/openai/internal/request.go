package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
)

// BuildRequest 构造 OpenAI 接口共用的 HTTP 请求。
func BuildRequest(
	ctx context.Context,
	url, apiKey string,
	extraHeader http.Header,
	params any,
) (*http.Request, error) {
	paramsRaw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode params to json error: %w", err)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	body := bytes.NewReader(paramsRaw)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return req, err
	}

	req.Header.Set("Content-Type", "application/json")

	if apiKey != "" {
		req.Header.Add("Authorization", fmt.Sprintf("Bearer %s", apiKey))
	}

	// 调用方显式设置的请求头优先于默认值。
	maps.Copy(req.Header, extraHeader)

	return req, nil
}
