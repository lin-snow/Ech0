package proto

import _ "embed"

// OpenAPISpec is the OpenAPI 3.0 description generated from the protos in
// proto/api. Regenerate it with `buf generate`; do not edit it by hand.
//
//go:embed openapi/openapi.yaml
var OpenAPISpec []byte
