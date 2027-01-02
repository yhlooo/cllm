package systemone

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/yhlooo/cllm/pkg/i18n"
)

// validContent 检查 JSON 的顶层类型，保留嵌套对象中的数字精度。
func validContent(raw json.RawMessage, nullable bool) bool {
	raw = bytes.TrimSpace(raw)
	if nullable && (len(raw) == 0 || string(raw) == "null") {
		return true
	}
	return json.Valid(raw) && (raw[0] == '"' || raw[0] == '{' || raw[0] == '[')
}

// validateQuestions 校验共享内容及每道题的指令和标准。
func (r Request) validateQuestions() error {
	if !validContent(r.State, false) {
		return errors.New(i18n.T(msgState))
	}
	if len(r.Questions) == 0 {
		return errors.New(i18n.T(msgQuestions))
	}

	// 题名用于关联响应，校验失败时也用它定位问题
	for name, q := range r.Questions {
		if strings.TrimSpace(name) == "" {
			return errors.New(i18n.T(msgQuestions))
		}

		if !validContent(q.Instructions, true) {
			return fmt.Errorf("questions.%s.instructions: %s", name, i18n.T(msgContent))
		}
		if err := q.validateCriteria(); err != nil {
			return fmt.Errorf("questions.%s (%s): %w", name, q.Type, err)
		}
	}
	return nil
}

// validateCriteria 按题型检查标准的结构和数量。
func (q Question) validateCriteria() error {
	switch q.Type {
	case "box":
		if len(q.Criteria) > 0 {
			return errors.New(i18n.T(msgBoxCriteria))
		}

	case "noul", "choice":
		// 判断题可省略标准，选择题至少需要一个选项
		if q.Type == "noul" && (len(q.Criteria) == 0 || string(q.Criteria) == "null") {
			return nil
		}
		if len(q.Criteria) == 0 {
			return errors.New(i18n.T(msgChoiceCriteria))
		}

		var criteria Named[json.RawMessage]
		if err := json.Unmarshal(q.Criteria, &criteria); err != nil {
			return fmt.Errorf("criteria: %w", err)
		}
		if q.Type == "choice" && (len(criteria) < 1 || len(criteria) > 255) {
			return errors.New(i18n.T(msgChoiceCriteria))
		}

		// 判断题只接受 true 和 false 两个键
		for name, value := range criteria {
			if q.Type == "noul" && name != "true" && name != "false" {
				return errors.New(i18n.T(msgNoulCriteria))
			}
			if strings.TrimSpace(name) == "" || !validContent(value, true) {
				return fmt.Errorf("criteria[%q]: %s", name, i18n.T(msgContent))
			}
		}

	case "score":
		// 每个数组元素表示一个档位，档位说明不能为空值
		var levels []json.RawMessage
		if json.Unmarshal(q.Criteria, &levels) != nil || len(levels) < 1 || len(levels) > 10 {
			return errors.New(i18n.T(msgScoreCriteria))
		}
		for i, level := range levels {
			if !validContent(level, false) {
				return fmt.Errorf("criteria[%d]: %s", i, i18n.T(msgContent))
			}
		}

	default:
		return errors.New(i18n.T(msgQuestionType))
	}
	return nil
}
