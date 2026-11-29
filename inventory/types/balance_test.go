package types

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPoolWeightBoundaries(t *testing.T) {
	s := PolicySetting{Members: []WeightedPolicy{{1, 1}, {2, 0}, {3, 2}}}
	for i, want := range []int{1, 3, 3} {
		id, e := s.SelectMember(0, func(n int) int { require.Equal(t, 3, n); return i })
		require.NoError(t, e)
		require.Equal(t, want, id)
	}
	for _, inactive := range []int{2, 999} {
		_, e := s.SelectMember(inactive, nil)
		require.Error(t, e)
	}
	for _, bad := range [][]WeightedPolicy{nil, {{1, 0}}, {{1, 1}, {1, 2}}, {{0, 1}}, {{1, 10001}}, {{1, -1}}} {
		s.Members = bad
		_, e := s.MemberWeight()
		require.Error(t, e)
	}
}
