package workflows

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"slices"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/entity"
	"github.com/cloudreve/Cloudreve/v4/ent/file"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs/dbfs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/manager"
	"github.com/gofrs/uuid"
)

// Only other migration workers wait here, not browser reads, uploads or edits.
var relocateGates = func() (out [128]chan struct{}) {
	for i := range out {
		out[i] = make(chan struct{}, 1)
	}
	return
}()

type stagedVersion struct{ old, staged *ent.Entity }

func entityIDs(es []*ent.Entity) []int {
	ids := make([]int, len(es))
	for i, e := range es {
		ids[i] = e.ID
	}
	slices.Sort(ids)
	return ids
}
func (t *RelocateTask) relocateFile(ctx context.Context, d dependency.Dep, u *ent.User, s *relocateState, it relocateItem) error {
	gate := relocateGates[it.ID%len(relocateGates)]
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if _, err := relocationUser(ctx, d, u.ID, s.Policy); err != nil {
		return err
	}
	m := manager.NewFileManager(d, u)
	defer m.Recycle()
	if err := matches(ctx, m, u, it); err != nil {
		return err
	}
	original, err := d.DBClient().File.Query().Where(file.ID(it.ID), file.OwnerIDEQ(u.ID), file.IsSymbolicEQ(false)).WithEntities().Only(ctx)
	if err != nil {
		return err
	}
	policy, err := d.StoragePolicyClient().GetPolicyByID(ctx, s.Policy)
	if err != nil {
		return err
	}
	if policy.Settings == nil {
		return fmt.Errorf("unconfigured destination")
	}
	if policy.Type == types.PolicyTypeBalance {
		if _, err := policy.Settings.MemberWeight(); err != nil {
			return err
		}
	}
	primary := original.PrimaryEntity
	physical := original.StoragePolicyFiles
	foundPrimary := primary == 0
	versions := []stagedVersion{}
	for _, old := range original.Edges.Entities {
		if old.UploadSessionID != nil {
			return fmt.Errorf("upload in progress; retry once it finishes")
		}
		if old.ID == primary {
			foundPrimary = true
			physical = old.StoragePolicyEntities
		}
		if landed(policy, old.StoragePolicyEntities) {
			continue
		}
		leaf, err := inventory.ResolveWritePolicy(ctx, d.StoragePolicyClient(), policy, 0)
		if err != nil {
			return err
		}
		stage, err := t.stageVersion(ctx, d, m, u, s, it, old, leaf)
		if err != nil {
			return err
		}
		versions = append(versions, stagedVersion{old, stage})
		if old.ID == primary {
			physical = stage.StoragePolicyEntities
		}
	}
	if !foundPrimary {
		return fmt.Errorf("current version is missing")
	}
	if primary == 0 && !landed(policy, physical) {
		leaf, err := inventory.ResolveWritePolicy(ctx, d.StoragePolicyClient(), policy, 0)
		if err != nil {
			return err
		}
		physical = leaf.ID
	}
	if len(versions) == 0 && physical == original.StoragePolicyFiles {
		return nil
	}
	// Acquire the application's normal file mutation lock only for the short publish step.
	fresh := manager.NewFileManager(d, u)
	defer fresh.Recycle()
	ls, err := fresh.Lock(ctx, time.Minute, u, true, fs.LockApp(fs.ApplicationRelocate), it.URI, "")
	if err != nil {
		return err
	}
	defer fresh.Unlock(context.WithoutCancel(ctx), ls.LastToken())
	if err := matches(ctx, fresh, u, it); err != nil {
		return err
	}
	if _, err := relocationUser(ctx, d, u.ID, s.Policy); err != nil {
		return err
	}
	nowPolicy, err := d.StoragePolicyClient().GetPolicyByID(ctx, s.Policy)
	if err != nil {
		return err
	}
	for _, v := range versions {
		if !landed(nowPolicy, v.staged.StoragePolicyEntities) {
			return fmt.Errorf("destination pool changed during transfer")
		}
	}
	tx, err := d.DBClient().Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := tx.File.Query().Where(file.ID(it.ID), file.OwnerIDEQ(u.ID), file.NameEQ(original.Name), file.FileChildrenEQ(original.FileChildren)).WithEntities().Only(ctx)
	if err != nil {
		return err
	}
	if current.PrimaryEntity != primary || !slices.Equal(entityIDs(current.Edges.Entities), entityIDs(original.Edges.Entities)) {
		return fmt.Errorf("file versions changed; retry migration")
	}
	for _, v := range versions {
		newID, err := publishVersion(ctx, tx, current, v)
		if err != nil {
			return err
		}
		if v.old.ID == primary {
			primary = newID
		}
	}
	q := tx.File.Update().Where(file.ID(current.ID), file.OwnerIDEQ(u.ID), file.FileChildrenEQ(original.FileChildren), file.NameEQ(original.Name)).SetUpdatedAt(current.UpdatedAt).SetStoragePolicyFiles(physical)
	if current.PrimaryEntity != 0 {
		q.Where(file.PrimaryEntityEQ(current.PrimaryEntity)).SetPrimaryEntity(primary)
	} else {
		q.Where(file.PrimaryEntityIsNil())
	}
	if n, err := q.Save(ctx); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("file changed during commit")
	}
	next := *s
	next.Pending = nil
	next.Done++
	if err := t.checkpoint(ctx, tx.Client(), &next); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.Pending = nil
	return nil
}

// A reserved version is invisible to file listings and cannot be collected while
// being written. The task's persisted journal releases it on failure/restart.
func (t *RelocateTask) stageVersion(ctx context.Context, d dependency.Dep, m manager.FileManager, u *ent.User, s *relocateState, it relocateItem, old *ent.Entity, leaf *ent.StoragePolicy) (*ent.Entity, error) {
	id, err := uuid.NewV4()
	if err != nil {
		return nil, err
	}
	req := &fs.UploadRequest{Props: &fs.UploadProps{Size: old.Size, Uri: it.URI, UploadSessionID: id.String(), EntityType: new(types.EntityType)}}
	*req.Props.EntityType = types.EntityType(old.Type)
	key, err := dbfs.RelocationPath(leaf, req, u, id.String())
	if err != nil {
		return nil, err
	}
	req.Props.SavePath = key
	session := &fs.UploadSession{Policy: leaf, Props: req.Props}
	var props *types.EntityProps
	if leaf.Settings.Encryption {
		crypt, err := d.EncryptorFactory(ctx)(types.CipherAES256CTR)
		if err != nil {
			return nil, err
		}
		meta, err := crypt.GenerateMetadata(ctx)
		if err != nil {
			return nil, err
		}
		session.EncryptMetadata = meta
		props = &types.EntityProps{EncryptMetadata: &types.EncryptMetadata{Algorithm: meta.Algorithm, Key: meta.Key, IV: meta.IV}}
	}
	tx, err := d.DBClient().Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	b := tx.Entity.Create().SetSource(key).SetStoragePolicyID(leaf.ID).SetReferenceCount(1).SetSize(old.Size).SetType(old.Type).SetCreatedAt(old.CreatedAt).SetUpdatedAt(old.UpdatedAt)
	if old.CreatedBy != 0 {
		b.SetCreatedBy(old.CreatedBy)
	}
	if props != nil {
		b.SetProps(props)
	}
	e, err := b.Save(ctx)
	if err != nil {
		return nil, err
	}
	next := *s
	next.Pending = append(slices.Clone(s.Pending), e.ID)
	if err := t.checkpoint(ctx, tx.Client(), &next); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.Pending = next.Pending
	t.remember(s)
	src, err := m.GetEntitySource(ctx, old.ID, fs.WithEntity(fs.NewEntity(old)))
	if err != nil {
		return nil, err
	}
	defer src.Close()
	reader := &digestReader{ctx: ctx, src: src, h: sha256.New()}
	req.File = reader // non-seekable: transport retries must replay a buffer, not double-count the digest
	if err := m.Upload(ctx, req, leaf, session); err != nil {
		return nil, fmt.Errorf("writing destination: %w", err)
	}
	if reader.n != old.Size {
		return nil, fmt.Errorf("source size mismatch: expected %d, read %d", old.Size, reader.n)
	}
	dst, err := m.GetEntitySource(ctx, e.ID, fs.WithEntity(fs.NewEntity(e)), fs.WithPolicy(leaf))
	if err != nil {
		return nil, err
	}
	defer dst.Close()
	verify := &digestReader{ctx: ctx, src: dst, h: sha256.New()}
	if _, err := io.Copy(io.Discard, verify); err != nil {
		return nil, fmt.Errorf("reading destination: %w", err)
	}
	if verify.n != old.Size || !bytes.Equal(verify.h.Sum(nil), reader.h.Sum(nil)) {
		return nil, fmt.Errorf("destination content verification failed")
	}
	return e, nil
}

type digestReader struct {
	ctx context.Context
	src io.Reader
	h   hash.Hash
	n   int64
}

func (r *digestReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.src.Read(p)
	r.h.Write(p[:n])
	r.n += int64(n)
	return n, err
}
func (r *digestReader) Close() error { return nil } // owned and closed by stageVersion

// For an exclusively referenced blob, retain its public version ID and turn the
// staging row into a GC record for the old object. For shared blobs detach only
// this file; other files, accounts and versions keep their original bytes.
func publishVersion(ctx context.Context, tx *ent.Tx, f *ent.File, v stagedVersion) (int, error) {
	old, stage := v.old, v.staged
	guard := tx.Entity.Update().Where(entity.ID(old.ID), entity.SourceEQ(old.Source), entity.StoragePolicyEntitiesEQ(old.StoragePolicyEntities), entity.UploadSessionIDIsNil(), entity.HasFileWith(file.ID(f.ID)), entity.ReferenceCountEQ(1)).SetSource(stage.Source).SetStoragePolicyID(stage.StoragePolicyEntities).SetUpdatedAt(old.UpdatedAt)
	if stage.Props == nil {
		guard.ClearProps()
	} else {
		guard.SetProps(stage.Props)
	}
	if n, err := guard.Save(ctx); err != nil {
		return 0, err
	} else if n == 1 {
		// Imports can represent the same physical key as distinct entity rows. Never
		// let collection of this GC row delete an object still owned by another row.
		alias, err := tx.Entity.Query().Where(entity.IDNEQ(old.ID), entity.SourceEQ(old.Source), entity.ReferenceCountGT(0)).Exist(ctx)
		if err != nil {
			return 0, err
		}
		gc := tx.Entity.UpdateOneID(stage.ID).SetSource(old.Source).SetStoragePolicyID(old.StoragePolicyEntities).SetReferenceCount(0)
		if alias {
			gc.SetProps(&types.EntityProps{UnlinkOnly: true})
		} else if old.Props != nil {
			gc.SetProps(old.Props)
		} else {
			gc.ClearProps()
		}
		return old.ID, gc.Exec(ctx)
	}
	n, err := tx.Entity.Update().Where(entity.ID(old.ID), entity.HasFileWith(file.ID(f.ID)), entity.ReferenceCountGT(1), entity.SourceEQ(old.Source), entity.StoragePolicyEntitiesEQ(old.StoragePolicyEntities), entity.UploadSessionIDIsNil()).AddReferenceCount(-1).RemoveFileIDs(f.ID).SetUpdatedAt(old.UpdatedAt).Save(ctx)
	if err != nil {
		return 0, err
	}
	if n != 1 {
		return 0, fmt.Errorf("source changed during transfer")
	}
	return stage.ID, tx.Entity.UpdateOneID(stage.ID).AddFileIDs(f.ID).SetUpdatedAt(old.UpdatedAt).Exec(ctx)
}
