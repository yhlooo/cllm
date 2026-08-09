package providers

import (
	"bytes"
	"encoding/json"
	"io"
)

// RawFormatter 原样输出
type RawFormatter struct {
	Writer io.Writer
}

var _ Formatter = RawFormatter{}

// Format 格式化响应并输出
func (f RawFormatter) Format(msg Message) error {
	_, err := f.Writer.Write(msg.Raw())
	return err
}

// JSONFormatter 以格式化 JSON 输出
type JSONFormatter struct {
	Writer io.Writer
}

var _ Formatter = JSONFormatter{}

// Format 格式化响应并输出
func (f JSONFormatter) Format(msg Message) error {
	buff := &bytes.Buffer{}
	if err := json.Indent(buff, msg.Raw(), "", "  "); err != nil {
		return err
	}
	buff.WriteString("\n")
	_, err := io.Copy(f.Writer, buff)
	return err
}
