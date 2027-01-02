package drivers

import "github.com/nicksnyder/go-i18n/v2/i18n"

var (
	msgTypeSafeFormat = &i18n.Message{
		ID:    "drivers.TypeSafeFormat",
		Other: "unsupported output format %q",
	}
	msgTypeSafeHeader = &i18n.Message{
		ID:    "drivers.TypeSafeHeader",
		Other: "invalid header (Key: value): %w",
	}
	msgTypeSafeResponse = &i18n.Message{
		ID:    "drivers.TypeSafeResponse",
		Other: "cannot decode System One response: %w",
	}
)
