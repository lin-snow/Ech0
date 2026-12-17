package mcp

import (
	"strings"
	"testing"
)

func TestUsersMeRequestSelectsCallerByRequestID(t *testing.T) {
	version := int64(7)
	req := usersMeRequest(usersMeIn{
		Username:        "alice",
		Nickname:        "Alice",
		Email:           "alice@example.com",
		AvatarFileID:    "file_123",
		Locale:          "zh-CN",
		Timezone:        "Asia/Shanghai",
		ExpectedVersion: &version,
	})
	if req.GetId() != "me" {
		t.Fatalf("request id = %q, want me", req.GetId())
	}
	if req.GetUser().GetId() != "" {
		t.Fatalf("profile id = %q, want empty; the request id selects the caller", req.GetUser().GetId())
	}
	if req.GetUser().GetVersion() != version {
		t.Fatalf("profile version = %d, want %d", req.GetUser().GetVersion(), version)
	}
	if req.GetUser().GetNickname() != "Alice" {
		t.Fatalf("nickname = %q, want Alice", req.GetUser().GetNickname())
	}
	want := "username,nickname,email,avatar_file_id,locale,time_zone"
	if got := strings.Join(req.GetUpdateMask().GetPaths(), ","); got != want {
		t.Fatalf("mask = %q, want %q", got, want)
	}
}
