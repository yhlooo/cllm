package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yhlooo/cllm/pkg/drivers"
	"github.com/yhlooo/cllm/pkg/i18n"
	"github.com/yhlooo/cllm/pkg/providers"
	"github.com/yhlooo/cllm/pkg/providers/typesafe/systemone"
)

// newTypeSafeCommand 注册 TypeSafe API。
func newTypeSafeCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "typesafe", Short: i18n.T(msgTypeSafe)}

	cmd.AddCommand(newSystemOneCommand())

	return cmd
}

// systemOneOptions 包含命令行输入来源和调用选项。
type systemOneOptions struct {
	drivers.CallSystemOneOptions

	model       string        // 请求体中的模型名
	attachments []string      // 占位符与本地路径
	questions   []questionArg // 按出现顺序记录的题目和标准
}

// newSystemOneCommand 注册面向一份 state 的具名问题。
func newSystemOneCommand() *cobra.Command {
	var opts systemOneOptions
	cmd := &cobra.Command{
		Use:     "systemone [STATE]",
		Short:   i18n.T(msgSystemOne),
		Long:    i18n.T(msgSystemOneLong),
		Example: i18n.T(msgSystemOneExample),
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			global := GlobalOptionsFromContext(ctx)

			// 解析本次调用的输入和输出选项
			call := opts.CallSystemOneOptions
			call.OutputFormat = providers.OutputFormat(global.OutputFormat)
			in, err := opts.input(cmd.InOrStdin(), args, &call)
			if err != nil {
				return err
			}

			// 一组问题共用一次请求
			driver := drivers.TypeSafeDriver{
				Output:      cmd.OutOrStdout(),
				DebugOutput: cmd.ErrOrStderr(),
				Verbose:     global.Verbose,
			}
			return driver.CallSystemOne(ctx, in, call)
		},
	}

	// 地址、认证和通用请求选项
	fs := cmd.Flags()
	fs.StringVarP(&opts.BaseURL, "base-url", "b", systemone.DefaultBaseURL, i18n.T(msgBaseURL))
	fs.StringVarP(&opts.URL, "url", "u", "", i18n.T(msgURL))
	fs.StringVarP(&opts.APIKey, "api-key", "k", "", i18n.T(msgAPIKey))
	fs.StringArrayVarP(&opts.Headers, "header", "H", nil, i18n.T(msgHeader))
	fs.StringVarP(&opts.model, "model", "m", "", i18n.T(msgModel))
	fs.BoolVar(&opts.DryRun, "dry-run", false, i18n.T(msgDryRun))

	// TypeSafe 实验功能与图片附件
	fs.BoolVar(&opts.AllowImages, "allow-images", false, i18n.T(msgAllowImages))
	fs.BoolVar(&opts.AllowLongContext, "allow-long-context", false, i18n.T(msgAllowLong))
	fs.StringArrayVarP(&opts.attachments, "attachment", "a", nil, i18n.T(msgAttachment))

	// 记录跨选项的顺序，让标准始终跟随上一道题
	addQuestionFlag := func(name, desc string) {
		fs.Var(questionFlag{name, &opts.questions}, name, desc)
	}
	addQuestionFlag("noul", i18n.T(msgNoul))
	addQuestionFlag("choice", i18n.T(msgChoice))
	addQuestionFlag("score", i18n.T(msgScore))
	addQuestionFlag("box", i18n.T(msgBox))
	addQuestionFlag("true", i18n.T(msgTrue))
	addQuestionFlag("false", i18n.T(msgFalse))
	fs.VarP(questionFlag{"criteria", &opts.questions}, "criteria", "c", i18n.T(msgCriteria))

	return cmd
}

// input 组装问题、待评估内容和可选的本地图片。
func (o systemOneOptions) input(
	stdin io.Reader,
	args []string,
	call *drivers.CallSystemOneOptions,
) (systemone.Request, error) {
	// 先确定题目和输出顺序，再读取标准输入
	in := systemone.Request{Model: o.model}
	if len(o.questions) == 0 {
		return in, errors.New(i18n.T(msgNoQuestions))
	}

	var err error
	in.Questions, call.QuestionOrder, err = parseQuestions(o.questions)
	if err != nil {
		return in, err
	}

	// 优先使用位置参数，省略时从管道或重定向读取内容
	if len(args) > 0 {
		in.State = systemOneContent(args[0])
	} else {
		if f, ok := stdin.(*os.File); ok {
			if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
				return in, errors.New(i18n.T(msgNoState))
			}
		}

		raw, err := io.ReadAll(stdin)
		if err != nil {
			return in, err
		}
		if len(raw) == 0 {
			return in, errors.New(i18n.T(msgNoState))
		}
		in.State = systemOneContent(string(raw))
	}

	// 只有显式指定的图片需要打包为 multipart 请求
	if len(o.attachments) > 0 {
		err = o.readImages(&in, call)
	}
	return in, err
}

// systemOneContent 保留接口接受的 JSON 类型，其他输入按原文编码，保留空白和换行。
func systemOneContent(value string) json.RawMessage {
	// 直接保留 JSON 字节，避免大整数经过浮点数转换
	raw := json.RawMessage(strings.Trim(value, " \r\n\t"))
	if json.Valid(raw) {
		switch raw[0] {
		case '{', '[', '"':
			return raw
		}
	}

	text, _ := json.Marshal(value)
	return text
}

// readImages 仅把分段名写入请求 JSON，文件路径留在本地。
func (o systemOneOptions) readImages(in *systemone.Request, call *drivers.CallSystemOneOptions) error {
	in.Assets = make(systemone.Named[systemone.Asset])
	call.ImageParts = make(map[string][]byte)

	for i, item := range o.attachments {
		// 路径本身可能包含等号
		name, path, ok := strings.Cut(item, "=")
		if !ok || strings.TrimSpace(name) == "" || path == "" {
			return errors.New(i18n.T(msgImageSyntax))
		}
		if _, exists := in.Assets[name]; exists {
			return fmt.Errorf(i18n.T(msgDuplicateImage), name)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		// 用唯一分段名关联 JSON 占位符和图片字节
		part := fmt.Sprintf("image_%d", i+1)
		in.Assets[name] = systemone.Asset{Type: "image", Part: part}
		call.ImageParts[part] = data
	}
	return nil
}
