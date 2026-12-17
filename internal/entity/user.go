package entity

import (
	"net/mail"
	"regexp"
	"time"
	"unicode"
	"unicode/utf8"
)

// User is the profile of one account. Authentication state never lives here:
// passwords are in user_passwords, external identities in auth_identities, and
// sessions/tokens in credentials.
type User struct {
	Mutable[UserID]

	Username     string
	Nickname     string // display name; "" falls back to Username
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

// A username is the account's public handle and its key in URLs, so it is
// restricted to a conservative ASCII alphabet.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,32}$`)

// ValidUsername reports whether s is a storage-safe account name.
func ValidUsername(s string) bool {
	return usernamePattern.MatchString(s)
}

// MaxNicknameRunes bounds a display name independently of its UTF-8 byte
// length, so a CJK nickname is not cut off sooner than a Latin one.
const MaxNicknameRunes = 64

// ValidNickname reports whether s is a display name. The empty string is
// allowed and means "use the username". Control characters are rejected
// because they would break single-line rendering and log output.
func ValidNickname(s string) bool {
	if s == "" {
		return true
	}
	if utf8.RuneCountInString(s) > MaxNicknameRunes {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ValidEmail reports whether s is a bare address. The empty string is allowed:
// email is optional, and clearing it is a valid profile edit.
func ValidEmail(s string) bool {
	if s == "" {
		return true
	}
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s && addr.Name == ""
}

// ValidTimezone reports whether s names an IANA zone. Empty means "absent",
// which is legal: the account then follows the server default.
func ValidTimezone(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.LoadLocation(s)
	return err == nil
}
