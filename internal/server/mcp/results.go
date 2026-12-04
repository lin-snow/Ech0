package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/lin-snow/ech0/internal/apierror"
)

// result renders a proto response as snake_case JSON. Proto names are the
// contract already, so the tool output needs no second mapping table.
func (s *Server) result(msg proto.Message) (*sdkmcp.CallToolResult, map[string]any, error) {
	out, err := object(msg)
	if err != nil {
		return s.fail(err)
	}
	return nil, out, nil
}

func (s *Server) resultWithoutStorage(msg proto.Message) (*sdkmcp.CallToolResult, map[string]any, error) {
	out, err := object(msg)
	if err != nil {
		return s.fail(err)
	}
	stripStorage(out)
	return nil, out, nil
}

func (s *Server) ok() (*sdkmcp.CallToolResult, map[string]any, error) {
	return nil, map[string]any{"ok": true}, nil
}

func object(msg proto.Message) (map[string]any, error) {
	raw, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(msg)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	ensureItems(out, msg)
	return out, nil
}

// ensureItems keeps an empty page explicit. Without it a list response
// marshals to {}, which reads as a malformed result to a model.
func ensureItems(out map[string]any, msg proto.Message) {
	field := msg.ProtoReflect().Descriptor().Fields().ByName("items")
	if field == nil || !field.IsList() {
		return
	}
	if _, ok := out["items"]; !ok {
		out["items"] = []any{}
	}
}

// stripStorage removes storage handles from a file projection, including the
// items of a list response. Bytes are reached through the HTTP content route,
// never through MCP.
func stripStorage(out map[string]any) {
	remove := func(value any) {
		item, ok := value.(map[string]any)
		if !ok {
			return
		}
		delete(item, "storage_id")
		delete(item, "storage_key")
	}
	remove(out)
	if items, ok := out["items"].([]any); ok {
		for _, item := range items {
			remove(item)
		}
	}
}

// fail maps an API error to a tool error with its stable reason. Unexpected
// errors are logged and scrubbed; a tool must not leak storage or SQL detail.
func (s *Server) fail(err error) (*sdkmcp.CallToolResult, map[string]any, error) {
	if apiErr, ok := errors.AsType[*apierror.Error](err); ok {
		return nil, nil, fmt.Errorf("%s: %s", apiErr.Reason(), apiErr.Error())
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, nil, err
	}
	slog.Error("mcp: tool failed", "error", err)
	return nil, nil, errors.New("internal error")
}

func toolContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, toolTimeout)
}

func timestamp(field, value string) (*timestamppb.Timestamp, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil, apierror.InvalidField(field, "must be an RFC 3339 timestamp")
	}
	return timestamppb.New(parsed), nil
}
