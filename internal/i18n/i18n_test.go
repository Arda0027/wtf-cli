package i18n

import "testing"

func TestGetBundles(t *testing.T) {
	for _, code := range []string{"en", "tr", "de", "es", "fr"} {
		b := Get(code)
		if b.Problem == "" || b.Cause == "" || b.Solution == "" {
			t.Fatalf("incomplete bundle for %s", code)
		}
	}
	fallback := Get("unknown")
	if fallback.Problem != "PROBLEM" {
		t.Fatalf("expected English fallback, got %q", fallback.Problem)
	}
}
