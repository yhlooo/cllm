package drivers

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/yhlooo/cllm/pkg/i18n"
	"github.com/yhlooo/cllm/pkg/providers"
	"github.com/yhlooo/cllm/pkg/providers/typesafe/systemone"
)

// TypeSafeDriver 执行一次评估并输出整组结果。
type TypeSafeDriver struct {
	Output      io.Writer // 标准输出
	DebugOutput io.Writer // HTTP 调试信息的输出目标
	Verbose     bool      // 打印请求和响应详情
}

// CallSystemOneOptions 指定请求的传输方式和结果展示方式。
type CallSystemOneOptions struct {
	// 请求地址和认证
	BaseURL string
	URL     string
	APIKey  string
	Headers []string

	// 图片分段及实验功能开关
	ImageParts       map[string][]byte
	AllowImages      bool
	AllowLongContext bool

	// 结果展示和预演
	QuestionOrder []string
	OutputFormat  providers.OutputFormat
	DryRun        bool
}

// CallSystemOne 预演或发送一组问题，按题名核对响应后统一输出。
func (d *TypeSafeDriver) CallSystemOne(
	ctx context.Context,
	in systemone.Request,
	opts CallSystemOneOptions,
) error {
	// 在发送请求前校验输出格式
	switch opts.OutputFormat {
	case "":
		opts.OutputFormat = providers.FormatHumanReadable
	case providers.FormatHumanReadable, providers.FormatJSON, providers.FormatRaw:
	default:
		return fmt.Errorf(i18n.T(msgTypeSafeFormat), opts.OutputFormat)
	}

	// 保留同名自定义请求头的全部值
	headers := make(http.Header)
	for _, h := range opts.Headers {
		key, value, err := parseHeader(h)
		if err != nil {
			return fmt.Errorf(i18n.T(msgTypeSafeHeader), err)
		}
		headers.Add(key, value)
	}

	// 构造请求
	req, err := systemone.BuildRequest(ctx, in, systemone.RequestOptions{
		BaseURL:          opts.BaseURL,
		URL:              opts.URL,
		APIKey:           opts.APIKey,
		Headers:          headers,
		AllowImages:      opts.AllowImages,
		AllowLongContext: opts.AllowLongContext,
		ImageParts:       opts.ImageParts,
	})
	if err != nil {
		return err
	}

	// 与 LLM 调用一致，预演时只在标准输出展示请求体。
	if d.Verbose && d.DebugOutput != nil {
		if opts.DryRun {
			printRequest(d.DebugOutput, req.HTTP, nil)
		} else if len(opts.ImageParts) > 0 {
			printMultipartRequest(d.DebugOutput, req.HTTP)
		} else {
			printRequest(d.DebugOutput, req.HTTP, req.JSON)
		}
	}

	if opts.DryRun {
		defer func() { _ = req.HTTP.Body.Close() }()
		return req.Preview(d.Output)
	}

	// 一次评估只有一个完整响应。
	resp, err := http.DefaultClient.Do(req.HTTP)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	// 非成功响应交给协议层解析错误详情
	if d.Verbose && d.DebugOutput != nil {
		printResponse(d.DebugOutput, resp)
	}
	if resp.StatusCode != http.StatusOK {
		return systemone.DecodeError(resp.StatusCode, resp.Body)
	}

	// 校验整组答案后再写入标准输出
	result, err := systemone.DecodeResponse(resp.Body, in.Questions)
	if err != nil {
		return fmt.Errorf(i18n.T(msgTypeSafeResponse), err)
	}
	return systemone.Format(d.Output, opts.OutputFormat, result, opts.QuestionOrder)
}

// printMultipartRequest 从独立的读取器输出原始分段和图片，保留待发送的请求体。
func printMultipartRequest(w io.Writer, req *http.Request) {
	printRequest(w, req, nil)

	body, err := req.GetBody()
	if err != nil {
		return
	}
	defer func() { _ = body.Close() }()

	_, _ = io.WriteString(w, "> ")
	_, _ = io.Copy(w, body)
}
