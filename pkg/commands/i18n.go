package commands

import "github.com/nicksnyder/go-i18n/v2/i18n"

var (
	msgTypeSafe = &i18n.Message{
		ID:    "commands.TypeSafe",
		Other: "Call TypeSafe APIs",
	}
	msgSystemOne = &i18n.Message{
		ID:    "commands.SystemOne",
		Other: "Evaluate named questions with TypeSafe System One (POST /v1/systemone)",
	}
	msgSystemOneLong = &i18n.Message{
		ID:    "commands.SystemOneLong",
		Other: "Ask named questions about STATE or stdin. State, instructions and criteria accept JSON objects, arrays, quoted strings or plain text. Each --true, --false or -c/--criteria applies to the preceding question.",
	}
	msgSystemOneExample = &i18n.Message{
		ID:    "commands.SystemOneExample",
		Other: "  cllm typesafe systemone -m jev-latest --dry-run 'Duplicate charge' --noul 'billing=Is this about billing?'",
	}
	msgBaseURL = &i18n.Message{
		ID:    "commands.BaseURL",
		Other: "API base URL",
	}
	msgURL = &i18n.Message{
		ID:    "commands.URL",
		Other: "Full request URL, overriding --base-url",
	}
	msgAPIKey = &i18n.Message{
		ID:    "commands.APIKey",
		Other: "TypeSafe API key",
	}
	msgHeader = &i18n.Message{
		ID:    "commands.Header",
		Other: "Additional header (Key: value), repeatable",
	}
	msgModel = &i18n.Message{
		ID:    "commands.Model",
		Other: "Model name or alias",
	}
	msgDryRun = &i18n.Message{
		ID:    "commands.DryRun",
		Other: "Print the request JSON without sending it",
	}
	msgAllowImages = &i18n.Message{
		ID:    "commands.AllowImages",
		Other: "Enable images and box questions",
	}
	msgAllowLong = &i18n.Message{
		ID:    "commands.AllowLong",
		Other: "Enable long context",
	}
	msgAttachment = &i18n.Message{
		ID:    "commands.Attachment",
		Other: "Attach a PNG or JPEG as placeholder=path, repeatable",
	}
	msgNoul = &i18n.Message{
		ID:    "commands.Noul",
		Other: "Start a yes/no question (name=instructions)",
	}
	msgChoice = &i18n.Message{
		ID:    "commands.Choice",
		Other: "Start a choice question (name=instructions)",
	}
	msgScore = &i18n.Message{
		ID:    "commands.Score",
		Other: "Start a rating question (name=instructions)",
	}
	msgBox = &i18n.Message{
		ID:    "commands.Box",
		Other: "Locate a region in an image (name=instructions)",
	}
	msgTrue = &i18n.Message{
		ID:    "commands.True",
		Other: "Describe a positive answer to the current --noul",
	}
	msgFalse = &i18n.Message{
		ID:    "commands.False",
		Other: "Describe a negative answer to the current --noul",
	}
	msgCriteria = &i18n.Message{
		ID:    "commands.Criteria",
		Other: "Add a choice (name[=description]) or score level in ascending order",
	}
	msgOrphan = &i18n.Message{
		ID:    "commands.Orphan",
		Other: "--%s must follow a question",
	}
	msgNamedQuestion = &i18n.Message{
		ID:    "commands.NamedQuestion",
		Other: "--%s requires name=instructions",
	}
	msgDuplicateQuestion = &i18n.Message{
		ID:    "commands.DuplicateQuestion",
		Other: "duplicate question %q",
	}
	msgWrongCriteria = &i18n.Message{
		ID:    "commands.WrongCriteria",
		Other: "invalid --%s for this question",
	}
	msgDuplicateCriterion = &i18n.Message{
		ID:    "commands.DuplicateCriterion",
		Other: "duplicate criterion %q",
	}
	msgNoQuestions = &i18n.Message{
		ID:    "commands.NoQuestions",
		Other: "provide at least one question",
	}
	msgNoState = &i18n.Message{
		ID:    "commands.NoState",
		Other: "provide STATE or read from stdin",
	}
	msgImageSyntax = &i18n.Message{
		ID:    "commands.ImageSyntax",
		Other: "--attachment requires placeholder=path",
	}
	msgDuplicateImage = &i18n.Message{
		ID:    "commands.DuplicateImage",
		Other: "duplicate image placeholder %q",
	}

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
