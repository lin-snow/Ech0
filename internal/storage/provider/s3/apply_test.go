package s3_test

import (
	"context"
	"testing"

	"github.com/lin-snow/ech0/internal/storage"
	"github.com/lin-snow/ech0/internal/storage/provider/mem"
	"github.com/lin-snow/ech0/internal/storage/provider/s3"
)

func TestApplyDisablesExistingMount(t *testing.T) {
	stg, err := storage.New(mem.New("s3"))
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	if err := s3.Apply(context.Background(), stg, s3.Config{ID: "s3"}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	mounts := stg.Mounts()
	if len(mounts) != 1 || mounts[0].Enabled {
		t.Fatalf("mounts = %+v", mounts)
	}
}

func TestApplyReplacesMount(t *testing.T) {
	stg, err := storage.New(mem.New("s3"))
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	cfg := s3.Config{
		ID:        "s3",
		Enabled:   true,
		Endpoint:  "http://127.0.0.1:9000",
		Region:    "us-east-1",
		Bucket:    "ech0",
		AccessKey: "access",
		SecretKey: "secret",
	}
	if err := s3.Apply(context.Background(), stg, cfg); err != nil {
		t.Fatalf("apply: %v", err)
	}
	mounts := stg.Mounts()
	if len(mounts) != 1 || mounts[0].ID != "s3" || mounts[0].Kind != storage.KindS3 || !mounts[0].Enabled {
		t.Fatalf("mounts = %+v", mounts)
	}
}

func TestMountDisabledWithoutConfigLeavesNoMount(t *testing.T) {
	stg, err := storage.New(mem.New("local"))
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	if err := s3.Mount(context.Background(), stg, s3.Config{ID: "s3"}); err != nil {
		t.Fatalf("mount: %v", err)
	}
	for _, mount := range stg.Mounts() {
		if mount.ID == "s3" {
			t.Fatalf("unexpected s3 mount: %+v", mount)
		}
	}
}
