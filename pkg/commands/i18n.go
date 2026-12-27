package commands

import "github.com/nicksnyder/go-i18n/v2/i18n"

var (
	MsgOpenAIDesc = &i18n.Message{
		ID:    "commands.OpenAIDesc",
		Other: "Call OpenAI APIs",
	}
	MsgOpenAIChatsDesc = &i18n.Message{
		ID:    "commands.OpenAIChatsDesc",
		Other: "Send an OpenAI Chat Completions request (POST /chat/completions)",
	}
	MsgOpenAIResponsesDesc = &i18n.Message{
		ID:    "commands.OpenAIResponsesDesc",
		Other: "Send an OpenAI Responses request (POST /responses)",
	}

	MsgGlobalOptsVerboseDesc = &i18n.Message{
		ID:    "commands.GlobalOptsVerboseDesc",
		Other: "Show more logs",
	}
	MsgGlobalOptsOutputFormatDesc = &i18n.Message{
		ID:    "commands.GlobalOptsOutputFormatDesc",
		Other: "Output format. One of (human-readable, json, raw)",
	}

	MsgRootDesc = &i18n.Message{
		ID:    "commands.CmdShortDesc",
		Other: "cllm - CLI Client for LLM",
	}
	MsgRootLongDesc = &i18n.Message{
		ID:    "commands.CmdLongDesc",
		Other: `cllm - CLI Client for LLM`,
	}

	MsgGeminiAPIDesc = &i18n.Message{
		ID:    "commands.GeminiAPIDesc",
		Other: "Call Gemini APIs",
	}
	MsgGeminiDesc = &i18n.Message{
		ID:    "commands.GeminiDesc",
		Other: "Send Gemini generate content request (POST /models/{model}:generateContent)",
	}

	MsgVersionDesc = &i18n.Message{
		ID:    "commands.VersionDesc",
		Other: "Print the version information",
	}

	MsgOllamaAPIDesc = &i18n.Message{
		ID:    "commands.OllamaAPIDesc",
		Other: "Call Ollama APIs",
	}
	MsgOllamaCmdShortDesc = &i18n.Message{
		ID:    "commands.OllamaCmdShortDesc",
		Other: "Send Ollama chat request (POST /api/chat)",
	}

	MsgAnthropicAPIDesc = &i18n.Message{
		ID:    "commands.AnthropicAPIDesc",
		Other: "Call Anthropic APIs",
	}
	MsgAnthropicCmdShortDesc = &i18n.Message{
		ID:    "commands.AnthropicCmdShortDesc",
		Other: "Send Anthropic create message request (POST /v1/messages)",
	}
)
