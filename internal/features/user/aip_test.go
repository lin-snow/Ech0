package user

import (
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func fieldViolation(t *testing.T, err error) *errdetails.BadRequest_FieldViolation {
	t.Helper()
	if err == nil {
		t.Fatal("error = nil, want a field violation")
	}
	for _, detail := range status.Convert(err).Details() {
		bad, ok := detail.(*errdetails.BadRequest)
		if !ok || len(bad.GetFieldViolations()) == 0 {
			continue
		}
		return bad.GetFieldViolations()[0]
	}
	t.Fatalf("error %v has no BadRequest detail", err)
	return nil
}

func TestMaskPathsDropsIdentityAndOutputFields(t *testing.T) {
	mask := &fieldmaskpb.FieldMask{Paths: []string{
		"id", "version", "create_time", "update_time", "name",
		"username", "timeZone", "avatarFileId",
	}}
	paths, hadMask := maskPaths(mask, "id", "version", "create_time", "update_time", "name")
	if !hadMask {
		t.Fatal("hadMask = false, want true")
	}
	want := []string{"username", "time_zone", "avatar_file_id"}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
}

func TestUpdateTargetsAcceptsAvatarFileID(t *testing.T) {
	in := &apipb.User{Username: "alice", Nickname: "Alice", Email: "alice@example.com", Locale: "zh-CN", TimeZone: "Asia/Shanghai"}
	role, status, profile, err := updateTargets(profilePaths, in)
	if err != nil {
		t.Fatalf("updateTargets: %v", err)
	}
	if role != "" || status != "" {
		t.Fatalf("role/status = %q/%q, want empty", role, status)
	}
	for _, path := range profilePaths {
		if !profile[path] {
			t.Fatalf("profile[%q] = false, want true", path)
		}
	}
}

func TestUpdateTargetsRejectsMixedAdminAndProfile(t *testing.T) {
	_, _, _, err := updateTargets([]string{"username", "status"}, &apipb.User{Status: "disabled"})
	if violation := fieldViolation(t, err); violation.GetField() != "update_mask" {
		t.Fatalf("field = %q, want update_mask", violation.GetField())
	}
}

func TestUpdateTargetsRejectsBothRoleAndStatus(t *testing.T) {
	_, _, _, err := updateTargets([]string{"role", "status"}, &apipb.User{Role: "admin", Status: "disabled"})
	if violation := fieldViolation(t, err); violation.GetField() != "update_mask" {
		t.Fatalf("field = %q, want update_mask", violation.GetField())
	}
}

func TestUpdateTargetsRejectsEmptyRoleAndStatus(t *testing.T) {
	for _, path := range []string{"role", "status"} {
		_, _, _, err := updateTargets([]string{path}, &apipb.User{})
		if violation := fieldViolation(t, err); violation.GetField() != path {
			t.Fatalf("%s: field = %q, want %q", path, violation.GetField(), path)
		}
	}
}

func TestUpdateTargetsRejectsUnsupportedPath(t *testing.T) {
	for _, path := range []string{"password", "avatar_file"} {
		_, _, _, err := updateTargets([]string{path}, &apipb.User{})
		if violation := fieldViolation(t, err); violation.GetField() != "update_mask" {
			t.Fatalf("%s: field = %q, want update_mask", path, violation.GetField())
		}
	}
}
