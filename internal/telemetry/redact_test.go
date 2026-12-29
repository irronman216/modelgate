package telemetry

import "testing"

func TestRedactPII(t *testing.T) {
	in := "Contact john.doe@example.com or +1 555-123-4567 using sk_test_1234567890"
	got := RedactPII(in)
	want := "Contact [REDACTED_EMAIL] or [REDACTED_PHONE] using [REDACTED_KEY]"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
