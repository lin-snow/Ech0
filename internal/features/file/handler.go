package file

import apipb "github.com/lin-snow/ech0/proto/gen/ech0/api/v1"

// Handler adapts FileService to the protobuf FileService contract.
type Handler struct {
	apipb.UnimplementedFileServiceServer
	svc *FileService
}

func NewHandler(svc *FileService) *Handler {
	return &Handler{svc: svc}
}
