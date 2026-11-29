package user

import (
	"context"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/share"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs/dbfs"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"strings"
)

// Called inside the first successful registration transaction only; store pointers, not file copies.
func seedDefaultShares(ctx context.Context, fc inventory.FileClient, encoder hashid.Encoder, uid int, raw string) error {
	var root *ent.File
	seen := map[int]bool{}
	db := fc.GetClient()
	for _, key := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' }) {
		id, e := encoder.Decode(key, hashid.ShareID)
		if e != nil || seen[id] {
			continue
		}
		seen[id] = true
		s, e := db.Share.Query().Where(share.IDEQ(id)).WithFile().WithUser().Only(ctx)
		if ent.IsNotFound(e) {
			continue
		}
		if e != nil {
			return e
		}
		if s.Password != "" || inventory.IsValidShare(s) != nil {
			continue
		}
		if root == nil {
			root, e = fc.CreateFolder(ctx, nil, &inventory.CreateFolderParameters{Owner: uid, Name: inventory.RootFolderName})
			if e != nil {
				return e
			}
		}
		_, e = fc.CreateFolder(ctx, root, &inventory.CreateFolderParameters{Owner: uid, Name: "Share-" + key, IsSymbolic: true, Metadata: map[string]string{dbfs.MetadataSharedRedirect: fs.NewShareUri(key, "")}})
		if e != nil {
			return e
		}
	}
	return nil
}
