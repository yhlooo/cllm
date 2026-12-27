package responses

import (
	"fmt"
	"io"
	"strings"

	"github.com/yhlooo/cllm/pkg/providers"
)

// humanReadableFormatter 以人类可读的格式输出正文、推理摘要和拒绝信息
type humanReadableFormatter struct {
	writer        io.Writer
	showReasoning bool

	// 流式摘要可能横跨多个事件，记录是否已开启暗色显示。
	reasoning bool
}

// Format 输出当前响应或事件中的可见内容
func (f *humanReadableFormatter) Format(msg providers.Message) error {
	data, ok := msg.(*message)
	if !ok {
		return fmt.Errorf("unsupported data type %T", msg)
	}

	var output strings.Builder
	for _, part := range data.display {
		switch {
		case part.IsReasoning():
			if !f.showReasoning || part.Reasoning.Content == "" {
				continue
			}
			if !f.reasoning {
				output.WriteString("\x1b[2m")
				f.reasoning = true
			}
			output.WriteString(part.Reasoning.Content)

		case part.IsText():
			f.finishReasoning(&output)
			output.WriteString(part.Text.Content)

		case part.IsRefusal():
			f.finishReasoning(&output)
			output.WriteString("\x1b[33m" + part.Refusal.Content + "\x1b[39m")
		}
	}

	if data.final {
		f.finishReasoning(&output)
		output.WriteByte('\n')
	}

	_, err := io.WriteString(f.writer, output.String())
	return err
}

// finishReasoning 在输出正文或结束本轮回复前恢复终端样式
func (f *humanReadableFormatter) finishReasoning(output *strings.Builder) {
	if f.reasoning {
		output.WriteString("\x1b[22m\n")
		f.reasoning = false
	}
}
