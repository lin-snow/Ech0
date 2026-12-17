package webhook

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func TestMaskPathsDropsIdentityAndOutputFields(t *testing.T) {
	mask := &fieldmaskpb.FieldMask{Paths: []string{
		"id", "version", "create_time", "update_time", "label", "url",
	}}
	paths, hadMask := maskPaths(mask, "id", "version", "create_time", "update_time")
	if !hadMask {
		t.Fatal("hadMask = false, want true")
	}
	want := []string{"label", "url"}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
}
