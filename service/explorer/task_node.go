package explorer

import (
	"context"
	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent/node"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"slices"
)

func checkSelectedNode(ctx context.Context, d dependency.Dep, id int, cap types.NodeCapability) error {
	if id == 0 {
		return nil
	}
	u := inventory.UserFromContext(ctx)
	if u == nil || u.Edges.Group == nil || u.Edges.Group.Settings == nil || !slices.Contains(u.Edges.Group.Settings.AllowedNodes, id) {
		return serializer.NewError(serializer.CodeGroupNotAllowed, "Node selection is not permitted", nil)
	}
	n, err := d.NodeClient().GetNodeById(ctx, id)
	if err != nil || n.Status != node.StatusActive || n.Capabilities == nil || !n.Capabilities.Enabled(int(cap)) {
		return serializer.NewError(serializer.CodeParamErr, "Node is not available for this task", nil)
	}
	return nil
}
