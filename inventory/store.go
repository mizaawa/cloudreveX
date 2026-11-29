// Store operations commit balances, order state and entitlements together.
package inventory

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/share"
	"github.com/cloudreve/Cloudreve/v4/ent/storeorder"
	"github.com/cloudreve/Cloudreve/v4/ent/storeproduct"
	"github.com/cloudreve/Cloudreve/v4/ent/user"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"math"
	"regexp"
	"strings"
	"time"
)

const (
	StoreCapacity = "capacity"
	StoreMember   = "member"
	StorePoints   = "points"
	StoreShare    = "share"
	storePending  = "pending"
	storePaid     = "paid"
	storeVoucher  = "issued"
)

var ErrStoreInput = errors.New("invalid product, amount or order")
var ErrStoreConflict = errors.New("order no longer available or has changed")
var storeRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{12,80}$`)

func marketGroup(ctx context.Context, c *ent.Client, id int) (*ent.Group, error) {
	g, e := c.Group.Get(ctx, id)
	if e != nil {
		return nil, e
	}
	if g.ID == 1 || g.Permissions == nil || g.Permissions.Enabled(int(types.GroupPermissionIsAdmin)) || g.Permissions.Enabled(int(types.GroupPermissionIsAnonymous)) {
		return nil, ErrStoreInput
	}
	return g, nil
}
func SaveProduct(ctx context.Context, c *ent.Client, p *ent.StoreProduct) (*ent.StoreProduct, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len([]rune(p.Name)) > 100 || p.Price <= 0 || p.Price > 1_000_000_000 || p.Value <= 0 || p.Days < 0 || p.Days > 3650 {
		return nil, ErrStoreInput
	}
	switch p.Kind {
	case StoreCapacity:
		if p.Value > 1<<50 || p.Days == 0 {
			return nil, ErrStoreInput
		}
	case StoreMember:
		if p.Days == 0 {
			return nil, ErrStoreInput
		}
		if _, e := marketGroup(ctx, c, int(p.Value)); e != nil {
			return nil, e
		}
	case StorePoints:
		if p.Value > 1_000_000_000 || p.Days != 0 {
			return nil, ErrStoreInput
		}
	default:
		return nil, ErrStoreInput
	}
	if p.ID == 0 {
		return c.StoreProduct.Create().SetKind(p.Kind).SetName(p.Name).SetValue(p.Value).SetDays(p.Days).SetPrice(p.Price).SetActive(p.Active).Save(ctx)
	}
	return c.StoreProduct.UpdateOneID(p.ID).SetKind(p.Kind).SetName(p.Name).SetValue(p.Value).SetDays(p.Days).SetPrice(p.Price).SetActive(p.Active).Save(ctx)
}
func storeTx(ctx context.Context, c *ent.Client, op func(*ent.Client) (*ent.StoreOrder, error)) (*ent.StoreOrder, error) {
	tx, e := c.Tx(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	o, e := op(tx.Client())
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return o, nil
}
func adjustPoints(ctx context.Context, c *ent.Client, uid int, delta int64, order int, reason string) error {
	if delta == 0 {
		return nil
	}
	q := c.User.Update().Where(user.ID(uid), user.StatusEQ(user.StatusActive))
	if delta < 0 {
		q.Where(user.PointsGTE(-delta))
	} else {
		q.Where(user.PointsLTE(math.MaxInt64 - delta))
	}
	n, e := q.AddPoints(delta).Save(ctx)
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrInsufficientPoints
	}
	return c.PointEntry.Create().SetAccount(uid).SetOrderID(order).SetDelta(delta).SetReason(reason).Exec(ctx)
}

// expireMembership never overwrites an intervening manual group change or a renewal.
func expireMembership(ctx context.Context, c *ent.Client, u *ent.User) (bool, error) {
	if u == nil || u.MembershipUntil == nil || u.MembershipUntil.After(time.Now()) {
		return false, nil
	}
	q := c.User.Update().Where(user.ID(u.ID), user.GroupUsersEQ(u.GroupUsers), user.MembershipUntilLTE(time.Now()), user.MembershipGroupEQ(u.MembershipGroup))
	if u.GroupUsers == u.MembershipGroup && u.PreviousGroup > 0 {
		q.SetGroupUsers(u.PreviousGroup)
	}
	_, e := q.ClearMembershipUntil().SetPreviousGroup(0).SetMembershipGroup(0).Save(ctx)
	return true, e
}
func (c *userClient) withLiveMembership(ctx context.Context, q *ent.UserQuery) (*ent.User, error) {
	// Ent adds foreign-key predicates to eager loaders while executing a query.
	// Keep an untouched query for reloading the restored group and other requested edges.
	u, e := q.Clone().First(ctx)
	if e != nil {
		return nil, e
	}
	changed, e := expireMembership(ctx, c.client, u)
	if e != nil {
		return nil, e
	}
	if changed {
		// Preserve all caller-selected edges and predicates (including WebDAV credentials).
		return q.Where(user.ID(u.ID)).First(ctx)
	}
	return u, nil
}
func FulfilledCapacity(ctx context.Context, c *ent.Client, uid int, base int64) (int64, error) {
	var vals []int64
	e := c.StoreOrder.Query().Where(storeorder.BuyerEQ(uid), storeorder.KindEQ(StoreCapacity), storeorder.StateEQ(storePaid), storeorder.EndsAtGT(time.Now())).Select(storeorder.FieldValue).Scan(ctx, &vals)
	if e != nil {
		return 0, e
	}
	for _, v := range vals {
		if base > math.MaxInt64-v {
			return math.MaxInt64, nil
		}
		base += v
	}
	return base, nil
}
func grant(ctx context.Context, c *ent.Client, o *ent.StoreOrder) error {
	now := time.Now()
	switch o.Kind {
	case StorePoints:
		return adjustPoints(ctx, c, o.Buyer, o.Value, o.ID, "credit")
	case StoreCapacity:
		return c.StoreOrder.UpdateOneID(o.ID).SetEndsAt(now.AddDate(0, 0, o.Days)).Exec(ctx)
	case StoreMember:
		g, e := marketGroup(ctx, c, int(o.Value))
		if e != nil {
			return e
		}
		u, e := c.User.Query().Where(user.ID(o.Buyer)).WithGroup().Only(ctx)
		if e != nil {
			return e
		}
		if u.Edges.Group.Permissions.Enabled(int(types.GroupPermissionIsAdmin)) {
			return ErrStoreInput
		}
		previous := u.GroupUsers
		base := now
		if u.MembershipUntil != nil && u.MembershipGroup == u.GroupUsers {
			previous = u.PreviousGroup
			if u.MembershipUntil.After(now) {
				if u.MembershipGroup != g.ID {
					return ErrStoreConflict
				}
				base = *u.MembershipUntil
			}
		}
		until := base.AddDate(0, 0, o.Days)
		q := c.User.Update().Where(user.ID(u.ID), user.GroupUsersEQ(u.GroupUsers))
		if u.MembershipUntil == nil {
			q.Where(user.MembershipUntilIsNil())
		} else {
			q.Where(user.MembershipUntilEQ(*u.MembershipUntil))
		}
		n, e := q.SetMembershipGroup(g.ID).SetGroupUsers(g.ID).SetPreviousGroup(previous).SetMembershipUntil(until).Save(ctx)
		if e != nil {
			return e
		}
		if n != 1 {
			return ErrStoreConflict
		}
		return c.StoreOrder.UpdateOneID(o.ID).SetEndsAt(until).Exec(ctx)
	default:
		return ErrStoreInput
	}
}
func productOrder(c *ent.Client, p *ent.StoreProduct, key string, uid int, state string) *ent.StoreOrderCreate {
	return c.StoreOrder.Create().SetOrderKey(key).SetBuyer(uid).SetProduct(p.ID).SetKind(p.Kind).SetValue(p.Value).SetDays(p.Days).SetPrice(p.Price).SetLabel(p.Name).SetState(state)
}
func BuyProduct(ctx context.Context, c *ent.Client, uid, pid int, key string) (*ent.StoreOrder, error) {
	if uid < 1 || !storeRequestID.MatchString(key) {
		return nil, ErrStoreInput
	}
	key = fmt.Sprintf("buy:%d:%s", uid, key)
	return storeTx(ctx, c, func(c *ent.Client) (*ent.StoreOrder, error) {
		prior, e := c.StoreOrder.Query().Where(storeorder.OrderKeyEQ(key)).Only(ctx)
		if e == nil {
			if prior.Product != pid {
				return nil, ErrStoreConflict
			}
			return prior, nil
		}
		if !ent.IsNotFound(e) {
			return nil, e
		}
		p, e := c.StoreProduct.Query().Where(storeproduct.ID(pid), storeproduct.Active(true)).Only(ctx)
		if e != nil {
			return nil, e
		}
		state := storePaid
		if p.Kind == StorePoints {
			state = storePending
		}
		o, e := productOrder(c, p, key, uid, state).Save(ctx)
		if e != nil {
			return nil, e
		}
		if state == storePending {
			return o, nil
		}
		if e := adjustPoints(ctx, c, uid, -p.Price, o.ID, "purchase"); e != nil {
			return nil, e
		}
		if e := grant(ctx, c, o); e != nil {
			return nil, e
		}
		return c.StoreOrder.Get(ctx, o.ID)
	})
}

// Only a trusted settlement channel may call this, never the buyer's UI.
func SettleTopup(ctx context.Context, c *ent.Client, id int, cents int64) (*ent.StoreOrder, error) {
	return storeTx(ctx, c, func(c *ent.Client) (*ent.StoreOrder, error) {
		o, e := c.StoreOrder.Get(ctx, id)
		if e != nil {
			return nil, e
		}
		if o.Kind != StorePoints || o.Price != cents || cents <= 0 || !strings.HasPrefix(o.OrderKey, "buy:") {
			return nil, ErrStoreInput
		}
		if o.State == storePaid {
			return o, nil
		}
		n, e := c.StoreOrder.Update().Where(storeorder.ID(id), storeorder.StateEQ(storePending)).SetState(storePaid).Save(ctx)
		if e != nil {
			return nil, e
		}
		if n != 1 {
			return nil, ErrStoreConflict
		}
		if e := grant(ctx, c, o); e != nil {
			return nil, e
		}
		return c.StoreOrder.Get(ctx, id)
	})
}
func codeKey(code string) string {
	h := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return "gift:" + hex.EncodeToString(h[:])
}
func IssueCode(ctx context.Context, c *ent.Client, pid int) (string, error) {
	p, e := c.StoreProduct.Get(ctx, pid)
	if e != nil {
		return "", e
	}
	var b [16]byte
	if _, e = rand.Read(b[:]); e != nil {
		return "", e
	}
	code := strings.ToUpper(hex.EncodeToString(b[:]))
	_, e = productOrder(c, p, codeKey(code), 0, storeVoucher).SetPrice(0).Save(ctx)
	return code, e
}
func RedeemCode(ctx context.Context, c *ent.Client, uid int, code string) (*ent.StoreOrder, error) {
	if uid <= 0 || len(strings.TrimSpace(code)) != 32 {
		return nil, ErrStoreInput
	}
	return storeTx(ctx, c, func(c *ent.Client) (*ent.StoreOrder, error) {
		key := codeKey(code)
		n, e := c.StoreOrder.Update().Where(storeorder.OrderKeyEQ(key), storeorder.StateEQ(storeVoucher), storeorder.BuyerEQ(0)).SetBuyer(uid).SetState(storePaid).Save(ctx)
		if e != nil {
			return nil, e
		}
		if n != 1 {
			return nil, ErrStoreConflict
		}
		o, e := c.StoreOrder.Query().Where(storeorder.OrderKeyEQ(key)).Only(ctx)
		if e != nil {
			return nil, e
		}
		if e := grant(ctx, c, o); e != nil {
			return nil, e
		}
		return c.StoreOrder.Get(ctx, o.ID)
	})
}
func HasPurchasedShare(ctx context.Context, c *ent.Client, uid, sid int) (bool, error) {
	return c.StoreOrder.Query().Where(storeorder.BuyerEQ(uid), storeorder.ShareIDEQ(sid), storeorder.KindEQ(StoreShare), storeorder.StateEQ(storePaid)).Exist(ctx)
}
func BuyShare(ctx context.Context, c *ent.Client, uid, sid int, pwd string, quoted int64, percent int) (*ent.StoreOrder, error) {
	if uid <= 0 || percent < 0 || percent > 100 {
		return nil, ErrStoreInput
	}
	return storeTx(ctx, c, func(c *ent.Client) (*ent.StoreOrder, error) {
		s, e := c.Share.Query().Where(share.ID(sid)).WithUser().WithFile().Only(ctx)
		if e != nil {
			return nil, e
		}
		if e = IsValidShare(s); e != nil {
			return nil, e
		}
		if s.Password != pwd || uid == s.Edges.User.ID || s.Props == nil || s.Props.Price <= 0 || s.Props.Price != quoted {
			return nil, ErrStoreInput
		}
		key := fmt.Sprintf("share:%d:%d", sid, uid)
		o, e := c.StoreOrder.Query().Where(storeorder.OrderKeyEQ(key)).Only(ctx)
		if e == nil {
			return o, nil
		}
		if !ent.IsNotFound(e) {
			return nil, e
		}
		earned := quoted * int64(percent) / 100
		o, e = c.StoreOrder.Create().SetOrderKey(key).SetBuyer(uid).SetShareID(sid).SetSeller(s.Edges.User.ID).SetKind(StoreShare).SetValue(earned).SetPrice(quoted).SetState(storePaid).SetLabel(s.Edges.File.Name).Save(ctx)
		if e != nil {
			return nil, e
		}
		if e = adjustPoints(ctx, c, uid, -quoted, o.ID, "share_purchase"); e != nil {
			return nil, e
		}
		if e = adjustPoints(ctx, c, o.Seller, earned, o.ID, "commission"); e != nil {
			return nil, e
		}
		return o, nil
	})
}
