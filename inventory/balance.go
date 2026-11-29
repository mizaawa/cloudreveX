package inventory

import (
	"context"
	"errors"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"math/rand/v2"
	"slices"
)

// GroupAllowsStoragePolicy excludes pool members unless separately assigned to the group.
func GroupAllowsStoragePolicy(g *ent.Group, id int) bool {
	return id > 0 && g != nil && (g.StoragePolicyID == id || g.Settings != nil && slices.Contains(g.Settings.ExtraPolicies, id))
}

// ResolveWritePolicy always returns a physical backend. The session pins the result;
// resumed chunks and reads never draw again. A caller cannot nominate an unrelated backend.
func ResolveWritePolicy(ctx context.Context, client StoragePolicyClient, policy *ent.StoragePolicy, preferred int) (*ent.StoragePolicy, error) {
	if policy.Type != types.PolicyTypeBalance {
		if preferred != 0 && preferred != policy.ID {
			return nil, errors.New("destination storage policy has changed")
		}
		return policy, nil
	}
	if policy.Settings == nil {
		return nil, errors.New("missing storage pool settings")
	}
	if preferred == policy.ID {
		preferred = 0
	}
	id, err := policy.Settings.SelectMember(preferred, rand.IntN)
	if err != nil {
		return nil, err
	}
	leaf, err := client.GetPolicyByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if leaf.Type == types.PolicyTypeBalance {
		return nil, errors.New("nested storage pools are not supported")
	}
	return leaf, nil
}
