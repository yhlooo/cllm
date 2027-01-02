package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yhlooo/cllm/pkg/i18n"
	"github.com/yhlooo/cllm/pkg/providers/typesafe/systemone"
)

// questionArg 记录一次题目相关的选项及其原值。
type questionArg struct {
	name, value string
}

// questionFlag 让不同选项共享当前命令的出现顺序。
type questionFlag struct {
	name string
	args *[]questionArg
}

// Set 在 pflag 解析时保存每一次出现的选项。
func (f questionFlag) Set(value string) error {
	*f.args = append(*f.args, questionArg{f.name, value})
	return nil
}

// String 返回该选项的默认值。
func (f questionFlag) String() string {
	return ""
}

// Type 供 pflag 生成帮助文本。
func (f questionFlag) Type() string {
	return "string"
}

// isCriterion 判断选项是否从属于前一道题。
func (arg questionArg) isCriterion() bool {
	return arg.name == "true" || arg.name == "false" || arg.name == "criteria"
}

// parseQuestions 按题型选项分组，普通选项不参与分组。
func parseQuestions(args []questionArg) (systemone.Named[systemone.Question], []string, error) {
	questions := make(systemone.Named[systemone.Question])
	var order []string

	for len(args) > 0 {
		// 每组的第一个选项定义题型、题名和指令
		start := args[0]
		if start.isCriterion() {
			return nil, nil, fmt.Errorf(i18n.T(msgOrphan), start.name)
		}

		name, instructions, ok := strings.Cut(start.value, "=")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, nil, fmt.Errorf(i18n.T(msgNamedQuestion), start.name)
		}
		if _, exists := questions[name]; exists {
			return nil, nil, fmt.Errorf(i18n.T(msgDuplicateQuestion), name)
		}

		// 取当前题目后连续出现的所有标准。
		end := 1
		for end < len(args) && args[end].isCriterion() {
			end++
		}

		// 先分组再解析内容，避免 JSON 中的等号被当成分隔符
		criteria, err := questionCriteria(start.name, args[1:end])
		if err != nil {
			return nil, nil, fmt.Errorf("--%s %q: %w", start.name, name, err)
		}

		questions[name] = systemone.Question{
			Type:         start.name,
			Instructions: systemOneContent(instructions),
			Criteria:     criteria,
		}
		order = append(order, name)
		args = args[end:]
	}

	return questions, order, nil
}

// questionCriteria 保留评分档位顺序，选择题的空说明编码成 null。
func questionCriteria(kind string, args []questionArg) (json.RawMessage, error) {
	if len(args) == 0 {
		return nil, nil
	}

	// 判断题和选择题按名称索引，评分题按档位顺序排列
	named := make(map[string]json.RawMessage)
	var levels []json.RawMessage
	for _, arg := range args {
		name, value := arg.name, arg.value
		var description json.RawMessage

		switch {
		case kind == "noul" && (name == "true" || name == "false"):
			description = systemOneContent(value)

		case kind == "score" && name == "criteria":
			levels = append(levels, systemOneContent(value))
			continue

		case kind == "choice" && name == "criteria":
			// 省略说明时保留 nil，显式传入空说明时编码为空字符串
			var hasDescription bool
			name, value, hasDescription = strings.Cut(value, "=")
			if strings.TrimSpace(name) == "" {
				return nil, fmt.Errorf(i18n.T(msgWrongCriteria), arg.name)
			}
			if hasDescription {
				description = systemOneContent(value)
			}

		default:
			return nil, fmt.Errorf(i18n.T(msgWrongCriteria), arg.name)
		}

		if _, exists := named[name]; exists {
			return nil, fmt.Errorf(i18n.T(msgDuplicateCriterion), name)
		}
		named[name] = description
	}

	if kind == "score" {
		return json.Marshal(levels)
	}
	return json.Marshal(named)
}
