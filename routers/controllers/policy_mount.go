package controllers

import (
	"github.com/cloudreve/Cloudreve/v4/application/constants"
	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent/file"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/manager"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/service/explorer"
	"github.com/gin-gonic/gin"
	"slices"
)

func GroupStoragePolicies(c *gin.Context) {
	d := dependency.FromContext(c)
	u := inventory.UserFromContext(c)
	g := u.Edges.Group
	if g == nil {
		invalid(c, "Missing group")
		return
	}
	ids := []int{g.StoragePolicyID}
	if g.Settings != nil {
		ids = append(ids, g.Settings.ExtraPolicies...)
	}
	seen := map[int]bool{}
	out := []gin.H{}
	for _, id := range ids {
		if seen[id] || id <= 0 {
			continue
		}
		seen[id] = true
		p, e := d.StoragePolicyClient().GetPolicyByID(c, id)
		if e != nil {
			continue
		}
		out = append(out, gin.H{"id": p.ID, "key": hashid.EncodePolicyID(d.HashIDEncoder(), id), "name": p.Name, "default": p.ID == g.StoragePolicyID})
	}
	reply(c, out, nil)
}
func MountStoragePolicy(c *gin.Context) {
	var i struct {
		URI    string `json:"uri" binding:"required,max=65535"`
		Policy *int   `json:"policy" binding:"required,min=0"`
	}
	if c.ShouldBindJSON(&i) != nil {
		invalid(c, "Invalid folder or policy")
		return
	}
	d := dependency.FromContext(c)
	u := inventory.UserFromContext(c)
	g := u.Edges.Group
	id := *i.Policy
	if g == nil || id != 0 && id != g.StoragePolicyID && (g.Settings == nil || !slices.Contains(g.Settings.ExtraPolicies, id)) {
		invalid(c, "Storage policy is not available to this group")
		return
	}
	if id > 0 {
		if _, e := d.StoragePolicyClient().GetPolicyByID(c, id); e != nil {
			invalid(c, "Storage policy does not exist")
			return
		}
	}
	uri, e := fs.NewUriFromString(i.URI)
	if e != nil || uri.FileSystem() != constants.FileSystemMy {
		invalid(c, "Expected a folder in My files")
		return
	}
	m := manager.NewFileManager(d, u)
	defer m.Recycle()
	folder, e := m.Get(c, uri)
	if e != nil {
		reply(c, nil, e)
		return
	}
	if folder.Type() != types.FileTypeFolder || folder.Owner().ID != u.ID || folder.IsSymbolic() {
		invalid(c, "Expected a folder owned by this user")
		return
	}
	upd := d.DBClient().File.Update().Where(file.IDEQ(folder.ID()), file.OwnerIDEQ(u.ID), file.TypeEQ(int(types.FileTypeFolder)))
	if id == 0 {
		upd.ClearStoragePolicyFiles()
	} else {
		upd.SetStoragePolicyFiles(id)
	}
	n, e := upd.Save(c)
	if n != 1 && e == nil {
		invalid(c, "Folder changed")
		return
	}
	reply(c, id, e)
}

// Return only client-facing capabilities; never expose credentials or bucket secrets.
func PoolOptions(c *gin.Context) {
	d := dependency.FromContext(c)
	g := inventory.UserFromContext(c).Edges.Group
	id, e := d.HashIDEncoder().Decode(c.Param("id"), hashid.PolicyID)
	if e != nil || g == nil || id != g.StoragePolicyID && (g.Settings == nil || !slices.Contains(g.Settings.ExtraPolicies, id)) {
		invalid(c, "Unknown storage pool")
		return
	}
	p, e := d.StoragePolicyClient().GetPolicyByID(c, id)
	if e != nil || p.Type != types.PolicyTypeBalance || p.Settings == nil {
		invalid(c, "Not a storage pool")
		return
	}
	if _, e = p.Settings.MemberWeight(); e != nil {
		invalid(c, "Invalid storage pool")
		return
	}
	out := []gin.H{}
	for _, m := range p.Settings.Members {
		if m.Weight == 0 {
			continue
		}
		leaf, e := d.StoragePolicyClient().GetPolicyByID(c, m.ID)
		if e != nil || leaf.Type == types.PolicyTypeBalance {
			invalid(c, "Unavailable storage backend")
			return
		}
		out = append(out, gin.H{"weight": m.Weight, "policy": explorer.BuildStoragePolicy(leaf, d.HashIDEncoder())})
	}
	reply(c, out, nil)
}
