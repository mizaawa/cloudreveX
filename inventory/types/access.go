package types

// An explicit rule set replaces inherited rules. Specific users override groups;
// signed-in and guest defaults are separate. A zero mask deliberately denies access.
type AccessRules struct {
	Members uint8         `json:"members"`
	Guests  uint8         `json:"guests"`
	Users   map[int]uint8 `json:"users,omitempty"`
	Groups  map[int]uint8 `json:"groups,omitempty"`
}

const (
	AccessRead uint8 = 1 << iota
	AccessModify
	AccessCreate
	AccessDelete
	AccessList
	AccessAll = AccessRead | AccessModify | AccessCreate | AccessDelete | AccessList
)

func (a *AccessRules) Mask(uid, gid int, anonymousWrites bool) uint8 {
	if a == nil {
		return AccessRead | AccessList
	}
	if uid == 0 {
		m := a.Guests
		if !anonymousWrites {
			m &= AccessRead | AccessList
		}
		return m
	}
	if m, ok := a.Users[uid]; ok {
		return m
	}
	if m, ok := a.Groups[gid]; ok {
		return m
	}
	return a.Members
}
func (a *AccessRules) Valid() bool {
	if a == nil {
		return true
	}
	if a.Members > AccessAll || a.Guests > AccessAll || len(a.Users)+len(a.Groups) > 128 {
		return false
	}
	for _, rules := range []map[int]uint8{a.Users, a.Groups} {
		for id, m := range rules {
			if id <= 0 || m > AccessAll {
				return false
			}
		}
	}
	return true
}
