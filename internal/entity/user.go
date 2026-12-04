package entity

// User is the profile of one account. Authentication state never lives here:
// passwords are in user_passwords, external identities in auth_identities, and
// sessions/tokens in credentials.
type User struct {
	Mutable[UserID]

	Username     string
	Email        string // "" = absent; lower-cased for uniqueness
	Role         UserRole
	Status       UserStatus
	AvatarFileID *FileID // public, finalized file uploaded by this user
	Locale       string
	Timezone     string // IANA name
}

type UserRole string

const (
	UserRoleMember UserRole = "member"
	UserRoleAdmin  UserRole = "admin"
	UserRoleOwner  UserRole = "owner"
)

func (r UserRole) Valid() bool {
	switch r {
	case UserRoleMember, UserRoleAdmin, UserRoleOwner:
		return true
	default:
		return false
	}
}

type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusDisabled UserStatus = "disabled"
)

func (s UserStatus) Valid() bool {
	return s == UserStatusActive || s == UserStatusDisabled
}
