package pendulum

import "testing"

func TestVersionAndUserAgent(t *testing.T) {
	ver := Version()
	if ver == "" {
		t.Fatal("expected non-empty Version()")
	}
	wantUA := "Pendulum/" + ver
	if got := UserAgent(); got != wantUA {
		t.Fatalf("UserAgent() = %q, want %q", got, wantUA)
	}
}
