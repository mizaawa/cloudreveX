package types

import "fmt"

type WeightedPolicy struct {
	ID     int `json:"id"`
	Weight int `json:"weight"`
}

// The bounded sum is safe on 32-bit targets. Zero weights keep members configured but inactive.
func (s *PolicySetting) MemberWeight() (int, error) {
	if s == nil || len(s.Members) == 0 || len(s.Members) > 64 {
		return 0, fmt.Errorf("a pool requires 1–64 members")
	}
	sum := 0
	seen := map[int]bool{}
	for _, m := range s.Members {
		if m.ID < 1 || seen[m.ID] || m.Weight < 0 || m.Weight > 10000 {
			return 0, fmt.Errorf("invalid or duplicate pool member")
		}
		seen[m.ID] = true
		sum += m.Weight
	}
	if sum == 0 {
		return 0, fmt.Errorf("at least one member must have a positive weight")
	}
	return sum, nil
}
func (s *PolicySetting) SelectMember(preferred int, draw func(int) int) (int, error) {
	sum, err := s.MemberWeight()
	if err != nil {
		return 0, err
	}
	if preferred != 0 {
		for _, m := range s.Members {
			if m.ID == preferred && m.Weight > 0 {
				return m.ID, nil
			}
		}
		return 0, fmt.Errorf("backend is not an active member")
	}
	n := draw(sum)
	for _, m := range s.Members {
		if n < m.Weight {
			return m.ID, nil
		}
		n -= m.Weight
	}
	return 0, fmt.Errorf("invalid weighted draw")
}
