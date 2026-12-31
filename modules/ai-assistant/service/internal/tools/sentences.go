package tools

import (
	"strings"

	"it-platform/ai/internal/platform"
)

// codes are the facts the tools can state; the pages word each in every
// language, and sentences words them in English for the model.
var codes = []string{
	"log_line", "left_out", "unreadable", "not_allowed", "no_feature",
}

var sentences = map[string]string{
	"log_line":    "Log, {at}, {source}: {message}",
	"left_out":    "{count} more facts were left out.",
	"unreadable":  "Could not be read: {part}.",
	"not_allowed": "You are not allowed to read: {part}.",
	"no_feature":  "There is no feature {feature}. Installed: {names}.",
}

// English is a fact as the model reads it.
func English(f platform.Finding) string {
	s := sentences[f.Code]
	if s == "" {
		return f.Code
	}
	var pairs []string
	for k, v := range f.Params {
		pairs = append(pairs, "{"+k+"}", v)
	}
	// One pass, so a value holding {…} stays as it is.
	return strings.NewReplacer(pairs...).Replace(s)
}
