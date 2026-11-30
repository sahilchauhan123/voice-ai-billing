package domain

import "testing"

func TestNormalizeHinglish(t *testing.T) {
	if got := NormalizeHinglish("  Do Bori Cement  "); got != "do bori cement" {
		t.Errorf("NormalizeHinglish = %q, want %q", got, "do bori cement")
	}
}

func TestMatchScore(t *testing.T) {
	if sc := MatchScore("Sharma ji", "Sharma ji"); sc != 1.0 {
		t.Fatalf("expected 1.0, got %v", sc)
	}
	if sc := MatchScore("sharma", "Sharma ji"); sc < 0.85 {
		t.Fatalf("expected >= 0.85, got %v", sc)
	}
}
