package dbfs

import (
	"context"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"golang.org/x/tools/container/intsets"
)

type shareSessionAccessKey struct{}

// UploadAccess checks the permission that authorized this stored session, including write-only drops.
func UploadAccess(ctx context.Context, session *fs.UploadSession) context.Context {
	m := types.AccessModify
	if session.NewFileCreated {
		m = types.AccessCreate
	}
	return context.WithValue(ctx, shareSessionAccessKey{}, m)
}

func (n *shareNavigator) mask(f *File) uint8 {
	if n.share == nil || f == nil {
		return 0
	}
	if n.user.ID == n.owner.ID {
		return types.AccessAll
	}
	var rules *types.AccessRules
	if n.share.Props != nil {
		rules = n.share.Props.Access
	}
	link := rules.Mask(n.user.ID, n.user.GroupUsers, n.anonymousWrites)
	// A link cannot broaden a file ACL, including at the shared root. For a
	// single-file share its synthetic parent represents the file for listing.
	if n.singleFileShare && f == n.shareRoot && n.share.Edges.File.Props != nil && n.share.Edges.File.Props.Access != nil {
		return link & n.share.Edges.File.Props.Access.Mask(n.user.ID, n.user.GroupUsers, n.anonymousWrites)
	}
	for p := f; p != nil; p = p.Parent {
		if p.Model.Props != nil && p.Model.Props.Access != nil {
			return link & p.Model.Props.Access.Mask(n.user.ID, n.user.GroupUsers, n.anonymousWrites)
		}
	}
	return link
}
func shareCaps(m uint8, single bool) *boolset.BooleanSet {
	c := &boolset.BooleanSet{}
	r := m&types.AccessRead != 0
	l := m&types.AccessList != 0
	create := !single && m&types.AccessCreate != 0
	mod := m&types.AccessModify != 0
	del := m&types.AccessDelete != 0
	boolset.Sets(map[NavigatorCapability]bool{NavigatorCapabilityDownloadFile: r, NavigatorCapabilityInfo: r, NavigatorCapabilityGenerateThumb: r, NavigatorCapabilityEnterFolder: l, NavigatorCapabilityListChildren: l, NavigatorCapabilityUploadFile: create || mod, NavigatorCapabilityCreateFile: create, NavigatorCapabilityRenameFile: mod, NavigatorCapabilitySoftDelete: del, NavigatorCapabilityDeleteFile: del, NavigatorCapabilityLockFile: create || mod || del, NavigatorCapabilityVersionControl: r}, c)
	return c
}
func (n *shareNavigator) caps(f *File) *boolset.BooleanSet {
	return shareCaps(n.mask(f), n.singleFileShare)
}

// The owner guard for other filesystems is never weakened. For folder rename/delete
// every descendant must be authorized (including those hidden from the listing).
func authorizeWrite(ctx context.Context, n Navigator, f *File, actor int, mask uint8, tree bool) error {
	sn, ok := n.(*shareNavigator)
	if !ok {
		if bypass, _ := ctx.Value(ByPassOwnerCheckCtxKey{}).(bool); !bypass && f.OwnerID() != actor {
			return fs.ErrOwnerOnly
		}
		return nil
	}
	if sn.singleFileShare && (mask == types.AccessCreate || f == sn.shareRoot) {
		return ErrPermissionDenied
	}
	if f.IsSymbolic() || sn.mask(f)&mask == 0 {
		return ErrPermissionDenied
	}
	if tree && f.Type() == types.FileTypeFolder && actor != sn.owner.ID {
		limit := max(1, sn.user.Edges.Group.Settings.MaxWalkedFiles)
		visited := 0
		return sn.baseNavigator.walk(ctx, []*File{f}, limit+1, intsets.MaxInt, func(files []*File, _ int) error {
			visited += len(files)
			if visited > limit {
				return ErrFileCountLimitedReached
			}
			for _, f := range files {
				if sn.mask(f)&mask == 0 {
					return ErrPermissionDenied
				}
			}
			return nil
		})
	}
	return nil
}
