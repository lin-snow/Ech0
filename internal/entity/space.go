package entity

// SpacePolicy is the one-instance/one-space rule. Space is not materialized:
// there is no spaces table and no memberships table. The owner is the user
// whose id equals OwnerID; every other user is admitted by users.role.
type SpacePolicy struct {
	OwnerID UserID
}

func (p SpacePolicy) IsOwner(u User) bool {
	return u.ID == p.OwnerID
}
