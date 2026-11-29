package routers

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/pointentry"
	"github.com/cloudreve/Cloudreve/v4/ent/storeorder"
	"github.com/cloudreve/Cloudreve/v4/ent/storeproduct"
	"github.com/cloudreve/Cloudreve/v4/ent/user"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/inventory/types"
	"github.com/cloudreve/Cloudreve/v4/middleware"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/fs/dbfs"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/manager"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/gin-gonic/gin"
	"os"
	"time"
)

type storefront func(*gin.Context, dependency.Dep) (any, error)

func storeHandler(fn storefront) gin.HandlerFunc {
	return func(c *gin.Context) {
		v, e := fn(c, dependency.FromContext(c))
		if e != nil {
			switch {
			case errors.Is(e, inventory.ErrStoreInput), errors.Is(e, inventory.ErrStoreConflict), errors.Is(e, inventory.ErrInsufficientPoints):
				e = serializer.NewError(serializer.CodeParamErr, e.Error(), nil)
			case ent.IsNotFound(e):
				e = serializer.NewError(serializer.CodeNotFound, "Not found", nil)
			}
			c.JSON(200, serializer.Err(c, e))
			return
		}
		c.JSON(200, serializer.Response{Data: v})
	}
}
func body[T any](c *gin.Context) (T, error) {
	var b T
	e := c.ShouldBindJSON(&b)
	if e != nil {
		return b, inventory.ErrStoreInput
	}
	return b, nil
}
func initStoreRoutes(auth *gin.RouterGroup) {
	g := auth.Group("store", middleware.RequiredScopes(types.ScopeFinanceRead))
	w := middleware.RequiredScopes(types.ScopeFinanceWrite)
	g.GET("", storeHandler(storeHome))
	g.POST("buy", w, storeHandler(storeBuy))
	g.POST("redeem", w, storeHandler(storeRedeem))
	g.POST("share/:id", w, storeHandler(storeBuyShare))
	auth.GET("file/access", middleware.RequiredScopes(types.ScopeFilesRead), storeHandler(fileAccess))
	auth.PUT("file/access", middleware.RequiredScopes(types.ScopeFilesWrite), storeHandler(fileAccess))
}
func initAdminStoreRoutes(a *gin.RouterGroup) {
	g := a.Group("store")
	w := middleware.RequiredScopes(types.ScopeAdminWrite)
	g.GET("", storeHandler(adminStore))
	g.PUT("product", w, storeHandler(func(c *gin.Context, d dependency.Dep) (any, error) {
		b, e := body[ent.StoreProduct](c)
		if e != nil {
			return nil, e
		}
		return inventory.SaveProduct(c, d.DBClient(), &b)
	}))
	g.PUT("rules", w, storeHandler(func(c *gin.Context, d dependency.Dep) (any, error) {
		b, e := body[inventory.StoreRules](c)
		if e != nil {
			return nil, e
		}
		return b, inventory.SaveStoreRules(c, d.DBClient(), b)
	}))
	g.POST("voucher", w, storeHandler(func(c *gin.Context, d dependency.Dep) (any, error) {
		b, e := body[productRequest](c)
		if e != nil {
			return nil, e
		}
		code, e := inventory.IssueCode(c, d.DBClient(), b.Product)
		return gin.H{"code": code}, e
	}))
	g.POST("confirm", w, storeHandler(func(c *gin.Context, d dependency.Dep) (any, error) {
		b, e := body[settlement](c)
		if e != nil {
			return nil, e
		}
		return inventory.SettleTopup(c, d.DBClient(), b.Order, b.Amount)
	}))
}
func adminStore(c *gin.Context, d dependency.Dep) (any, error) {
	db := d.DBClient()
	products, e := db.StoreProduct.Query().Order(ent.Desc(storeproduct.FieldID)).All(c)
	if e != nil {
		return nil, e
	}
	pending, e := db.StoreOrder.Query().Where(storeorder.StateEQ("pending")).Order(ent.Asc(storeorder.FieldID)).Limit(100).All(c)
	if e != nil {
		return nil, e
	}
	rules, e := inventory.ReadStoreRules(c, db)
	if e != nil {
		return nil, e
	}
	gs, e := db.Group.Query().All(c)
	if e != nil {
		return nil, e
	}
	groups := []gin.H{}
	for _, g := range gs {
		if g.ID != 1 && g.Permissions != nil && !g.Permissions.Enabled(int(types.GroupPermissionIsAdmin)) && !g.Permissions.Enabled(int(types.GroupPermissionIsAnonymous)) {
			groups = append(groups, gin.H{"id": g.ID, "name": g.Name})
		}
	}
	return gin.H{"products": products, "pending": pending, "rules": rules, "groups": groups}, nil
}
func storeHome(c *gin.Context, d dependency.Dep) (any, error) {
	// Authentication may have read the user before a concurrent settlement committed.
	// Read the balance, group, orders and ledger from one snapshot, not from middleware.
	tx, e := d.DBClient().BeginTx(c, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	db := tx.Client()
	u, e := db.User.Query().Where(user.ID(inventory.UserIDFromContext(c))).WithGroup().Only(c)
	if e != nil {
		return nil, e
	}
	ps, e := db.StoreProduct.Query().Where(storeproduct.Active(true)).Order(ent.Asc(storeproduct.FieldID)).All(c)
	if e != nil {
		return nil, e
	}
	os, e := db.StoreOrder.Query().Where(storeorder.BuyerEQ(u.ID)).Order(ent.Desc(storeorder.FieldID)).Limit(50).All(c)
	if e != nil {
		return nil, e
	}
	ledger, e := db.PointEntry.Query().Where(pointentry.AccountEQ(u.ID)).Order(ent.Desc(pointentry.FieldID)).Limit(50).All(c)
	if e != nil {
		return nil, e
	}
	group, e := u.Edges.GroupOrErr()
	if e != nil {
		return nil, e
	}
	space, e := inventory.FulfilledCapacity(c, db, u.ID, group.MaxStorage)
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	c.Header("Cache-Control", "private, no-store")
	return gin.H{"products": ps, "orders": os, "ledger": ledger, "points": u.Points, "group": group.Name, "membership_until": u.MembershipUntil, "capacity": space}, nil
}

type productRequest struct {
	Product int    `json:"product" binding:"required"`
	Key     string `json:"key"`
}

func storeBuy(c *gin.Context, d dependency.Dep) (any, error) {
	b, e := body[productRequest](c)
	if e != nil {
		return nil, e
	}
	return inventory.BuyProduct(c, d.DBClient(), inventory.UserIDFromContext(c), b.Product, b.Key)
}
func storeRedeem(c *gin.Context, d dependency.Dep) (any, error) {
	b, e := body[struct {
		Code string `json:"code" binding:"required"`
	}](c)
	if e != nil {
		return nil, e
	}
	return inventory.RedeemCode(c, d.DBClient(), inventory.UserIDFromContext(c), b.Code)
}
func storeBuyShare(c *gin.Context, d dependency.Dep) (any, error) {
	b, e := body[struct {
		Password string `json:"password"`
		Price    int64  `json:"price" binding:"min=1,max=1000000000"`
	}](c)
	if e != nil {
		return nil, e
	}
	id, e := d.HashIDEncoder().Decode(c.Param("id"), hashid.ShareID)
	if e != nil {
		return nil, inventory.ErrStoreInput
	}
	if !inventory.UserFromContext(c).Edges.Group.Permissions.Enabled(int(types.GroupPermissionShareDownload)) {
		return nil, dbfs.ErrPermissionDenied
	}
	r, e := inventory.ReadStoreRules(c, d.DBClient())
	if e != nil {
		return nil, e
	}
	return inventory.BuyShare(c, d.DBClient(), inventory.UserIDFromContext(c), id, b.Password, b.Price, r.Commission)
}

type settlement struct {
	Order     int   `json:"order" binding:"min=1"`
	Amount    int64 `json:"amount" binding:"min=1"`
	Timestamp int64 `json:"timestamp"`
}

// Optional trusted merchant adapter, disabled without a separately provisioned key.
func storeSettlement(c *gin.Context, d dependency.Dep) (any, error) {
	b, e := body[settlement](c)
	if e != nil {
		return nil, e
	}
	secret := os.Getenv("CLOUDREVEX_SETTLEMENT_KEY")
	now := time.Now().Unix()
	if len(secret) < 32 || b.Timestamp < now-300 || b.Timestamp > now+300 {
		return nil, dbfs.ErrPermissionDenied
	}
	h := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(h, "v1:%d:%d:%d", b.Order, b.Amount, b.Timestamp)
	sig, e := hex.DecodeString(c.GetHeader("X-Settlement-Signature"))
	if e != nil || !hmac.Equal(sig, h.Sum(nil)) {
		return nil, dbfs.ErrPermissionDenied
	}
	_, e = inventory.SettleTopup(c, d.DBClient(), b.Order, b.Amount)
	return gin.H{"accepted": e == nil}, e
}
func fileAccess(c *gin.Context, d dependency.Dep) (any, error) {
	uri, e := fs.NewUriFromString(c.Query("uri"))
	if e != nil || uri.FileSystem() != "my" {
		return nil, inventory.ErrStoreInput
	}
	u := inventory.UserFromContext(c)
	m := manager.NewFileManager(d, u)
	defer m.Recycle()
	f, e := m.Get(c, uri)
	if e != nil {
		return nil, e
	}
	if f.OwnerID() != u.ID {
		return nil, fs.ErrOwnerOnly
	}
	if c.Request.Method == "GET" {
		if props := f.(*dbfs.File).Model.Props; props != nil {
			return gin.H{"access": props.Access}, nil
		}
		return gin.H{"access": nil}, nil
	}
	b, e := body[struct {
		Access  *types.AccessRules `json:"access"`
		Inherit bool               `json:"inherit"`
	}](c)
	if e != nil || !b.Access.Valid() || b.Inherit != (b.Access == nil) {
		return nil, inventory.ErrStoreInput
	}
	return gin.H{"access": b.Access}, m.PatchAccess(c, uri, b.Access)
}
