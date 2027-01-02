package systemone

import "github.com/nicksnyder/go-i18n/v2/i18n"

var (
	msgObject = &i18n.Message{
		ID:    "systemone.Object",
		Other: "expected a JSON object",
	}
	msgDuplicate = &i18n.Message{
		ID:    "systemone.Duplicate",
		Other: "duplicate name %q",
	}
	msgState = &i18n.Message{
		ID:    "systemone.State",
		Other: "state must be a JSON string, object or array",
	}
	msgQuestions = &i18n.Message{
		ID:    "systemone.Questions",
		Other: "provide at least one question with a nonempty name",
	}
	msgContent = &i18n.Message{
		ID:    "systemone.Content",
		Other: "expected a string, object or array",
	}
	msgBoxCriteria = &i18n.Message{
		ID:    "systemone.BoxCriteria",
		Other: "box does not accept criteria",
	}
	msgChoiceCriteria = &i18n.Message{
		ID:    "systemone.ChoiceCriteria",
		Other: "choice requires 1 to 255 named options",
	}
	msgNoulCriteria = &i18n.Message{
		ID:    "systemone.NoulCriteria",
		Other: "noul criteria only accept true and false keys",
	}
	msgScoreCriteria = &i18n.Message{
		ID:    "systemone.ScoreCriteria",
		Other: "score requires an array of 1 to 10 levels",
	}
	msgQuestionType = &i18n.Message{
		ID:    "systemone.QuestionType",
		Other: "expected noul, choice, score or box",
	}
	msgContentType = &i18n.Message{
		ID:    "systemone.ContentType",
		Other: "Content-Type conflicts with request encoding",
	}
	msgURL = &i18n.Message{
		ID:    "systemone.URL",
		Other: "expected an HTTP or HTTPS URL",
	}
	msgModelMismatch = &i18n.Message{
		ID:    "systemone.ModelMismatch",
		Other: "model names in the URL and body must match",
	}
	msgModel = &i18n.Message{
		ID:    "systemone.Model",
		Other: "specify a model with -m, the request body or the URL",
	}
	msgSwitch = &i18n.Message{
		ID:    "systemone.Switch",
		Other: "%s requires a single true value",
	}
	msgImages = &i18n.Message{
		ID:    "systemone.Images",
		Other: "use --allow-images for assets or box questions",
	}
	msgAsset = &i18n.Message{
		ID:    "systemone.Asset",
		Other: "expected a named PNG or JPEG image",
	}
	msgPart = &i18n.Message{
		ID:    "systemone.Part",
		Other: "each image part must contain a PNG or JPEG and match exactly one asset",
	}
	msgResponse = &i18n.Message{
		ID:    "systemone.Response",
		Other: "missing model or answers",
	}
	msgUnexpectedAnswer = &i18n.Message{
		ID:    "systemone.UnexpectedAnswer",
		Other: "unexpected answer %q",
	}
	msgMissingAnswer = &i18n.Message{
		ID:    "systemone.MissingAnswer",
		Other: "missing answer %q",
	}
	msgRequired = &i18n.Message{
		ID:    "systemone.Required",
		Other: "missing required field %q",
	}
	msgAnswerType = &i18n.Message{
		ID:    "systemone.AnswerType",
		Other: "expected answer type %q, got %q",
	}
	msgFormat = &i18n.Message{
		ID:    "systemone.Format",
		Other: "unsupported output format %q",
	}
	msgImageLength = &i18n.Message{
		ID:    "systemone.ImageLength",
		Other: "<%d base64 characters>",
	}
)
