package telemetry

import "regexp"

var (
	emailPattern  = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	phonePattern  = regexp.MustCompile(`(?:\+?\d{1,3}[\s\-]?)?(?:\(?\d{3}\)?[\s\-]?)?\d{3}[\s\-]?\d{4}`)
	secretPattern = regexp.MustCompile(`\b(?:sk|mg_live)_[a-zA-Z0-9_\-]{8,}\b`)
)

// RedactPII masks emails, phone numbers, and API-key-shaped tokens in log text.
func RedactPII(input string) string {
	if input == "" {
		return ""
	}
	out := secretPattern.ReplaceAllString(input, "[REDACTED_KEY]")
	out = emailPattern.ReplaceAllString(out, "[REDACTED_EMAIL]")
	out = phonePattern.ReplaceAllString(out, "[REDACTED_PHONE]")
	return out
}
