package app

import "testing"

func TestSameMajor(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"2.7.2", "2.7.1", true},
		{"v2.8.0", "2.7.2", true},
		{"3.0.0", "2.7.2", false},
		{"v3.0.0-beta.1", "2.7.2", false},
		{"3.1.0", "3.0.0", true},
		{"10.0.0", "1.0.0", false},
	} {
		if got := sameMajor(c.a, c.b); got != c.want {
			t.Errorf("sameMajor(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
