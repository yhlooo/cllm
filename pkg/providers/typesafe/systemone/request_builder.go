package systemone

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"

	"github.com/yhlooo/cllm/pkg/i18n"
)

// DefaultBaseURL 是 TypeSafe API 默认地址前缀。
const DefaultBaseURL = "https://api.typesafe.ai"

const (
	imagesHeader      = "TypeSafe-Danger-Zone-Images"
	longContextHeader = "TypeSafe-Danger-Zone-Long-Context"
)

// RequestOptions 保存 HTTP 传输选项。
type RequestOptions struct {
	BaseURL string      // 默认地址前缀
	URL     string      // 优先使用的完整请求地址
	APIKey  string      // Bearer 认证密钥
	Headers http.Header // 自定义请求头

	AllowImages      bool              // 启用图片和定位题
	AllowLongContext bool              // 启用长上下文
	ImageParts       map[string][]byte // 分段名对应的图片内容
}

// PreparedRequest 保留发送时使用的 JSON，供预演展示。
type PreparedRequest struct {
	HTTP *http.Request   // 待发送的完整请求
	JSON json.RawMessage // JSON 请求体或 multipart 首段
}

// BuildRequest 构造单次评估请求。
func BuildRequest(ctx context.Context, in Request, opts RequestOptions) (*PreparedRequest, error) {
	// 先校验题目和 HTTP 参数
	if err := in.validateQuestions(); err != nil {
		return nil, err
	}

	endpoint, err := opts.endpoint(in.Model)
	if err != nil {
		return nil, err
	}
	headers, err := opts.headers(in)
	if err != nil {
		return nil, err
	}

	// 序列化之前检查图片内容及分段引用
	if err := validateAssets(in.Assets, opts.ImageParts); err != nil {
		return nil, err
	}

	// 预演和实际发送共用同一份序列化结果。
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}

	// 仅在有独立图片分段时使用 multipart
	body, contentType := raw, "application/json"
	if len(opts.ImageParts) > 0 {
		body, contentType, err = multipartBody(raw, opts.ImageParts)
		if err != nil {
			return nil, err
		}
	}

	// Content-Type 需要与实际编码及分段边界一致
	values := headers.Values("Content-Type")
	if len(values) > 0 && (len(values) != 1 || values[0] != contentType) {
		return nil, errors.New(i18n.T(msgContentType))
	}
	headers.Set("Content-Type", contentType)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header = headers
	return &PreparedRequest{HTTP: req, JSON: raw}, nil
}

// endpoint 优先使用完整地址，并检查两处模型名是否一致。
func (o RequestOptions) endpoint(model string) (string, error) {
	endpoint := o.URL
	if endpoint == "" {
		prefix := o.BaseURL
		if prefix == "" {
			prefix = DefaultBaseURL
		}
		endpoint = strings.TrimRight(prefix, "/") + "/v1/systemone"
	}

	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New(i18n.T(msgURL))
	}

	// 查询串也可单独指定模型
	for _, v := range u.Query()["model"] {
		if model != "" && model != v {
			return "", errors.New(i18n.T(msgModelMismatch))
		}
		model = v
	}
	if strings.TrimSpace(model) == "" {
		return "", errors.New(i18n.T(msgModel))
	}
	return endpoint, nil
}

// headers 合并同名自定义头，并校验实验功能的开关。
func (o RequestOptions) headers(in Request) (http.Header, error) {
	// 用户传入的同名请求头覆盖默认认证头
	h := make(http.Header)
	if o.APIKey != "" {
		h.Set("Authorization", "Bearer "+o.APIKey)
	}
	for key, values := range o.Headers {
		h[http.CanonicalHeaderKey(key)] = values
	}

	// 实验功能请求头只允许单个 true 值
	for key, enabled := range map[string]bool{
		imagesHeader:      o.AllowImages,
		longContextHeader: o.AllowLongContext,
	} {
		if values := h.Values(key); len(values) > 0 && (len(values) != 1 || values[0] != "true") {
			return nil, fmt.Errorf(i18n.T(msgSwitch), key)
		}
		if enabled {
			h.Set(key, "true")
		}
	}

	// 图片资产和定位题都要求启用图片功能
	if h.Get(imagesHeader) != "true" {
		if len(in.Assets) > 0 {
			return nil, errors.New(i18n.T(msgImages))
		}
		for _, q := range in.Questions {
			if q.Type == "box" {
				return nil, errors.New(i18n.T(msgImages))
			}
		}
	}
	return h, nil
}

// validateAssets 校验图片类型，以及资产与分段的一一对应关系。
func validateAssets(assets Named[Asset], parts map[string][]byte) error {
	if assets != nil && len(assets) == 0 {
		return errors.New(i18n.T(msgAsset))
	}

	used := make(map[string]bool)
	for name, a := range assets {
		if strings.TrimSpace(name) == "" || a.Type != "image" {
			return fmt.Errorf("assets[%q]: %s", name, i18n.T(msgAsset))
		}

		// request 是首段保留名，图片分段只能被引用一次
		if a.Part != "" {
			invalidName := a.Part == "request" || strings.ContainsAny(a.Part, "\r\n")
			if invalidName || used[a.Part] || !isImage(parts[a.Part]) {
				return fmt.Errorf("assets[%q].part: %s", name, i18n.T(msgPart))
			}
			used[a.Part] = true
			continue
		}

		// 内嵌图片同时校验声明的格式和实际文件类型
		data, err := base64.StdEncoding.DecodeString(a.DataBase64)
		supported := a.Format == "png" || a.Format == "jpg" || a.Format == "jpeg"
		if err != nil || !isImage(data) || !supported {
			return fmt.Errorf("assets[%q]: %s", name, i18n.T(msgAsset))
		}
	}

	// 检查是否有未被引用的分段
	if len(used) != len(parts) {
		return errors.New(i18n.T(msgPart))
	}
	return nil
}

// isImage 按文件内容识别支持的图片格式。
func isImage(data []byte) bool {
	contentType := http.DetectContentType(data)
	return contentType == "image/png" || contentType == "image/jpeg"
}

// multipartBody 首段必须是 request JSON，后续每段对应一张图片。
func multipartBody(raw []byte, parts map[string][]byte) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	// 每个分段声明自己的内容类型
	writePart := func(disposition, contentType string, data []byte) error {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", disposition)
		h.Set("Content-Type", contentType)

		part, err := w.CreatePart(h)
		if err != nil {
			return err
		}
		_, err = part.Write(data)
		return err
	}

	// 先写请求 JSON，再逐一写入图片
	if err := writePart(`form-data; name="request"`, "application/json", raw); err != nil {
		return nil, "", err
	}
	for name, data := range parts {
		disposition := multipart.FileContentDisposition(name, name)
		if err := writePart(disposition, http.DetectContentType(data), data); err != nil {
			return nil, "", err
		}
	}

	// 写入结束边界
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), w.FormDataContentType(), nil
}
