package tools

import "testing"

func TestFeatures(t *testing.T) {
	got := facts(t, office(), "features", nil)
	has(t, got, "[ok] Wiki is running, version 1.0.0.", "[problem] Chat is stopped",
		"Phone System runs on the second server second, which does not answer.", "Not installed: Email.")
	one := facts(t, office(), "features", map[string]string{"feature": "Chat"})
	has(t, one, "Chat is stopped")
	hasNot(t, one, "Wiki", "Email")
	has(t, facts(t, office(), "features", map[string]string{"feature": "email"}), "Email is not installed.")
}
