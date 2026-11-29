package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/cloudreve/Cloudreve/v4/application/constants"
	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/entity"
	"github.com/cloudreve/Cloudreve/v4/ent/file"
	"github.com/cloudreve/Cloudreve/v4/ent/task"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs/dbfs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/manager"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/cloudreve/Cloudreve/v4/pkg/queue"
)

type relocateItem struct {
	ID     int     `json:"id"`
	URI    *fs.URI `json:"uri"`
	Folder bool    `json:"folder,omitempty"`
	Bound  int     `json:"bound,omitempty"`
}
type relocateState struct {
	Roots  []relocateItem `json:"roots"`
	Policy int            `json:"policy"`
	Name   string         `json:"name"`
	Bind   bool           `json:"bind,omitempty"`
	Phase  string         `json:"phase,omitempty"`
	Total  int            `json:"total,omitempty"`
	Done   int            `json:"done,omitempty"`
	// Unpublished objects have no file edges. Recording them in the same transaction
	// as their reservation makes interrupted uploads recoverable, even across restart.
	Pending []int `json:"pending,omitempty"`
}
type RelocateTask struct {
	*queue.DBTask
	progress queue.Progress
}

func init() {
	queue.RegisterResumableTaskFactory(queue.RelocateTaskType, func(m *ent.Task) queue.Task { return &RelocateTask{DBTask: &queue.DBTask{Task: m}} })
}

func NewRelocateTask(ctx context.Context, d dependency.Dep, u *ent.User, paths []string, policy int, bind bool) (queue.Task, error) {
	if !inventory.GroupAllowsStoragePolicy(u.Edges.Group, policy) {
		return nil, fs.ErrOwnerOnly
	}
	p, err := d.StoragePolicyClient().GetPolicyByID(ctx, policy)
	if err != nil {
		return nil, err
	}
	s := relocateState{Policy: policy, Name: p.Name, Bind: bind}
	m := manager.NewFileManager(d, u)
	defer m.Recycle()
	seen := map[int]bool{}
	for _, raw := range paths {
		uri, err := fs.NewUriFromString(raw)
		if err != nil || uri.FileSystem() != constants.FileSystemMy || uri.Path() == "/" || uri.U.RawQuery != "" || uri.U.Fragment != "" {
			return nil, fmt.Errorf("select a file or folder inside My files")
		}
		f, err := m.Get(ctx, uri, dbfs.WithNotRoot())
		if err != nil {
			return nil, err
		}
		if f.OwnerID() != u.ID || f.IsSymbolic() || f.InTrashBin() {
			return nil, fs.ErrOwnerOnly
		}
		if !seen[f.ID()] {
			seen[f.ID()] = true
			s.Roots = append(s.Roots, relocateItem{f.ID(), uri, f.Type() == types.FileTypeFolder, f.PolicyID()})
		}
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return &RelocateTask{DBTask: &queue.DBTask{DirectOwner: u, Task: &ent.Task{Type: queue.RelocateTaskType, CorrelationID: logging.CorrelationID(ctx), PrivateState: string(raw), PublicState: &types.TaskPublicState{}}}}, nil
}
func (t *RelocateTask) Summarize(h hashid.Encoder) *queue.Summary {
	var s relocateState
	if json.Unmarshal([]byte(t.State()), &s) != nil {
		return &queue.Summary{}
	}
	uris := make([]string, 0, len(s.Roots))
	for _, r := range s.Roots {
		uris = append(uris, r.URI.String())
	}
	return &queue.Summary{NodeID: 1, Phase: s.Phase, Props: map[string]any{SummaryKeySrcMultiple: uris, SummaryKeySrcDstPolicyID: hashid.EncodePolicyID(h, s.Policy), "policy_name": s.Name, "done": s.Done, SummaryKeyTotal: s.Total}}
}
func (t *RelocateTask) Progress(context.Context) queue.Progresses {
	t.Lock()
	defer t.Unlock()
	p := t.progress
	return queue.Progresses{"relocate": &p}
}
func (t *RelocateTask) remember(s *relocateState) {
	raw, _ := json.Marshal(s)
	t.Lock()
	defer t.Unlock()
	t.Task.PrivateState = string(raw)
	t.progress = queue.Progress{Current: int64(s.Done), Total: int64(s.Total)}
}
func (t *RelocateTask) checkpoint(ctx context.Context, db *ent.Client, s *relocateState) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	n, err := db.Task.Update().Where(task.ID(t.ID()), task.StatusEQ(task.StatusProcessing)).SetPrivateState(string(raw)).Save(ctx)
	if err == nil && n != 1 {
		return fmt.Errorf("migration is no longer active")
	}
	return err
}
func relocationUser(ctx context.Context, d dependency.Dep, id, policy int) (*ent.User, error) {
	u, err := d.UserClient().GetActiveByID(context.WithValue(ctx, inventory.LoadUserGroup{}, true), id)
	if err != nil {
		return nil, err
	}
	if !inventory.GroupAllowsStoragePolicy(u.Edges.Group, policy) {
		return nil, fmt.Errorf("destination policy is no longer assigned to this group")
	}
	return u, nil
}
func matches(ctx context.Context, m manager.FileManager, u *ent.User, item relocateItem) error {
	f, err := m.Get(ctx, item.URI, dbfs.WithNotRoot())
	if err != nil {
		return err
	}
	if f.ID() != item.ID || f.OwnerID() != u.ID || f.IsSymbolic() || f.InTrashBin() {
		return fmt.Errorf("selection changed: %s", item.URI.Path())
	}
	return nil
}

// Page through real child edges; never follow shortcuts or silently truncate a directory
// at the group walk limit. Only IDs/paths (not file bytes or version objects) are indexed.
func indexRelocation(ctx context.Context, db *ent.Client, u *ent.User, roots []relocateItem) ([]relocateItem, error) {
	limit := 1
	if u.Edges.Group.Settings != nil {
		limit = max(1, u.Edges.Group.Settings.MaxWalkedFiles)
	}
	seen := make(map[int]bool)
	var folders, files []relocateItem
	add := func(v relocateItem) error {
		if seen[v.ID] {
			return nil
		}
		if len(seen) >= limit {
			return fmt.Errorf("selection exceeds group traversal limit (%d)", limit)
		}
		seen[v.ID] = true
		if v.Folder {
			folders = append(folders, v)
		} else {
			files = append(files, v)
		}
		return nil
	}
	for _, r := range roots {
		if err := add(r); err != nil {
			return nil, err
		}
	}
	for i := 0; i < len(folders); i++ {
		dir := folders[i]
		after := 0
		for {
			children, err := db.File.Query().Where(file.FileChildrenEQ(dir.ID), file.OwnerIDEQ(u.ID), file.IsSymbolicEQ(false), file.IDGT(after)).Order(ent.Asc(file.FieldID)).Limit(256).All(ctx)
			if err != nil {
				return nil, err
			}
			for _, ch := range children {
				if err := add(relocateItem{ID: ch.ID, URI: dir.URI.Join(ch.Name), Folder: ch.Type == int(types.FileTypeFolder)}); err != nil {
					return nil, err
				}
				after = ch.ID
			}
			if len(children) < 256 {
				break
			}
		}
	}
	return files, nil
}
func (t *RelocateTask) abandon(ctx context.Context, db *ent.Client, s *relocateState) error {
	if len(s.Pending) == 0 {
		return nil
	}
	_, err := db.Entity.Update().Where(entity.IDIn(s.Pending...), entity.ReferenceCountEQ(1), entity.Not(entity.HasFile())).SetReferenceCount(0).Save(ctx)
	if err == nil {
		s.Pending = nil
		t.remember(s)
	}
	return err
}

// Cleanup can also run after a queue timeout. Read the authoritative journal;
// a successful per-file transaction has already removed published IDs from it.
func (t *RelocateTask) Cleanup(ctx context.Context) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	db := dependency.FromContext(ctx).DBClient()
	row, err := db.Task.Get(cleanup, t.ID())
	if err != nil {
		return err
	}
	var saved relocateState
	if err = json.Unmarshal([]byte(row.PrivateState), &saved); err != nil {
		return err
	}
	if len(saved.Pending) == 0 {
		return nil
	}
	_, err = db.Entity.Update().Where(entity.IDIn(saved.Pending...), entity.ReferenceCountEQ(1), entity.Not(entity.HasFile())).SetReferenceCount(0).Save(cleanup)
	return err
}

func (t *RelocateTask) Do(ctx context.Context) (task.Status, error) {
	var s relocateState
	if err := json.Unmarshal([]byte(t.State()), &s); err != nil {
		return task.StatusError, err
	}
	d := dependency.FromContext(ctx)
	db := d.DBClient()
	if err := t.abandon(ctx, db, &s); err != nil {
		return task.StatusError, err
	}
	u, err := relocationUser(ctx, d, t.Owner().ID, s.Policy)
	if err != nil {
		return task.StatusError, errors.Join(err, queue.CriticalErr)
	}
	m := manager.NewFileManager(d, u)
	defer m.Recycle()
	for _, r := range s.Roots {
		if err := matches(ctx, m, u, r); err != nil {
			return task.StatusError, errors.Join(err, queue.CriticalErr)
		}
	}
	items, err := indexRelocation(ctx, db, u, s.Roots)
	if err != nil {
		return task.StatusError, errors.Join(err, queue.CriticalErr)
	}
	s.Phase = "transfer"
	s.Done = 0
	s.Total = len(items)
	t.remember(&s)
	if err := t.checkpoint(ctx, db, &s); err != nil {
		return task.StatusError, err
	}
	for _, it := range items {
		if err := t.relocateFile(ctx, d, u, &s, it); err != nil {
			cleanErr := t.abandon(ctx, db, &s)
			return task.StatusError, errors.Join(fmt.Errorf("%s: %w", it.URI.Path(), err), cleanErr, queue.CriticalErr)
		}
		s.Done++
		t.remember(&s)
	}
	s.Phase = "finish"
	t.remember(&s)
	if s.Bind {
		if err := bindRelocatedRoots(ctx, d, u, &s); err != nil {
			return task.StatusError, errors.Join(err, queue.CriticalErr)
		}
	}
	return task.StatusCompleted, nil
}
func bindRelocatedRoots(ctx context.Context, d dependency.Dep, u *ent.User, s *relocateState) error {
	if _, err := relocationUser(ctx, d, u.ID, s.Policy); err != nil {
		return err
	}
	m := manager.NewFileManager(d, u)
	defer m.Recycle()
	parents := make(map[int]int)
	for _, r := range s.Roots {
		if !r.Folder {
			continue
		}
		if err := matches(ctx, m, u, r); err != nil {
			return err
		}
		parent, err := m.Get(ctx, r.URI.DirUri())
		if err != nil {
			return err
		}
		parents[r.ID] = parent.ID()
	}
	tx, err := d.DBClient().Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range s.Roots {
		if !r.Folder {
			continue
		}
		q := tx.File.Update().Where(file.ID(r.ID), file.FileChildrenEQ(parents[r.ID]), file.NameEQ(r.URI.Name()), file.OwnerIDEQ(u.ID), file.IsSymbolicEQ(false), file.TypeEQ(int(types.FileTypeFolder)))
		if r.Bound == 0 {
			q.Where(file.Or(file.StoragePolicyFilesIsNil(), file.StoragePolicyFilesEQ(s.Policy)))
		} else {
			q.Where(file.StoragePolicyFilesIn(r.Bound, s.Policy))
		}
		n, err := q.SetStoragePolicyFiles(s.Policy).Save(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("folder binding changed during migration: %s", r.URI.Path())
		}
	}
	return tx.Commit()
}
func landed(p *ent.StoragePolicy, id int) bool {
	if p.Type != types.PolicyTypeBalance {
		return id == p.ID
	}
	return p.Settings != nil && slices.ContainsFunc(p.Settings.Members, func(m types.WeightedPolicy) bool { return m.ID == id && m.Weight > 0 })
}
