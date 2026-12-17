package authz

import (
	"github.com/lin-snow/ech0/internal/entity"
)

// ResourceType names the aggregate a policy applies to. It is a closed set;
// see the constructors below.
type ResourceType string

const (
	ResourceEcho    ResourceType = "echo"
	ResourceFile    ResourceType = "file"
	ResourceUser    ResourceType = "user"
	ResourceComment ResourceType = "comment"
)

// Resource is the minimal record shape a policy needs. Callers load the row
// first; policies never touch the database. Constructors set only the fields
// meaningful for each action, so a policy never has to guess which optional
// fields are populated.
type Resource struct {
	Type         ResourceType
	ID           string
	OwnerID      entity.UserID
	TargetID     entity.UserID
	Visibility   entity.Visibility
	Status       entity.EchoStatus
	TargetRole   entity.UserRole
	AssignRole   entity.UserRole
	TargetStatus entity.UserStatus
}

func EchoResource(e entity.Echo) Resource {
	return Resource{
		Type:       ResourceEcho,
		ID:         e.ID.Format(),
		OwnerID:    e.AuthorID,
		Visibility: e.Visibility,
		Status:     e.Status,
	}
}

func FileResource(f entity.File) Resource {
	return Resource{
		Type:    ResourceFile,
		ID:      f.ID.Format(),
		OwnerID: f.UploaderID,
	}
}

func CommentResource(c entity.Comment) Resource {
	r := Resource{Type: ResourceComment, ID: c.ID.Format()}
	if c.AuthorID != nil {
		r.OwnerID = *c.AuthorID
	}
	return r
}

// UserStatusResource describes the target of an account status change.
func UserStatusResource(u entity.User) Resource {
	return userResource(u)
}

// UserRoleResource adds the role being granted.
func UserRoleResource(u entity.User, assign entity.UserRole) Resource {
	r := userResource(u)
	r.AssignRole = assign
	return r
}

// UserTransferResource describes the account that would become owner.
func UserTransferResource(u entity.User) Resource {
	return userResource(u)
}

// UserPurgeResource describes the account to hard-delete.
func UserPurgeResource(u entity.User) Resource {
	return userResource(u)
}

func userResource(u entity.User) Resource {
	return Resource{
		Type:         ResourceUser,
		ID:           u.ID.Format(),
		TargetID:     u.ID,
		TargetRole:   u.Role,
		TargetStatus: u.Status,
	}
}
