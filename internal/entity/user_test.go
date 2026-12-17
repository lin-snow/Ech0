package entity_test

import (
	"strings"
	"testing"

	"github.com/lin-snow/ech0/internal/entity"
)

func TestValidNickname(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  bool
	}{
		{"empty falls back to username", "", true},
		{"latin", "Alice", true},
		{"cjk", "爱丽丝", true},
		{"at limit", strings.Repeat("好", entity.MaxNicknameRunes), true},
		{"over limit", strings.Repeat("好", entity.MaxNicknameRunes+1), false},
		{"newline", "Alice\nBob", false},
		{"tab", "Alice\tBob", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := entity.ValidNickname(tc.value); got != tc.want {
				t.Fatalf("ValidNickname(%q) = %v, want %v", tc.value, got, tc.want)
			}
		})
	}
}
