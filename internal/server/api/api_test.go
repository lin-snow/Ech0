package api

import (
	"context"
	"net/http/httptest"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"
)

func TestForwardResponseCachesTheConnectProfileOnly(t *testing.T) {
	cases := []struct {
		name   string
		resp   proto.Message
		header string
		want   string
	}{
		{"profile", &apipb.ConnectProfile{}, "Cache-Control", "public, max-age=300"},
		{"other", &emptypb.Empty{}, "Cache-Control", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			if err := forwardResponse(context.Background(), rec, tc.resp); err != nil {
				t.Fatalf("forward response: %v", err)
			}
			if got := rec.Header().Get(tc.header); got != tc.want {
				t.Fatalf("header = %q, want %q", got, tc.want)
			}
		})
	}
}
