package web

import "testing"

func TestNoIndex(t *testing.T) {
	tests := []struct {
		path  string
		ready bool
		want  bool
	}{
		{"/", true, false},
		{"/echo/1", true, false},
		{"/panel", true, true},
		{"/panel/setting", true, true},
		{"/zen", true, true},
		{"/auth", true, true},
		{"/setup", true, true},
		{"/device", true, true},
		{"/", false, true},
	}
	for _, tt := range tests {
		if got := noIndex(tt.path, tt.ready); got != tt.want {
			t.Errorf("noIndex(%q, %v) = %v, want %v", tt.path, tt.ready, got, tt.want)
		}
	}
}
