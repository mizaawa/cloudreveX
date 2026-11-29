package inventory

import (
	"context"
	"encoding/json"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/setting"
)

const storeRulesKey = "cloudrevex_market_rules"

type StoreRules struct {
	AnonymousWrites bool `json:"anonymous_writes"`
	Commission      int  `json:"commission"`
}

func ReadStoreRules(ctx context.Context, c *ent.Client) (StoreRules, error) {
	r := StoreRules{Commission: 80}
	s, e := c.Setting.Query().Where(setting.NameEQ(storeRulesKey)).Only(ctx)
	if ent.IsNotFound(e) {
		return r, nil
	}
	if e != nil {
		return r, e
	}
	e = json.Unmarshal([]byte(s.Value), &r)
	return r, e
}
func SaveStoreRules(ctx context.Context, c *ent.Client, r StoreRules) error {
	if r.Commission < 0 || r.Commission > 100 {
		return ErrStoreInput
	}
	v, e := json.Marshal(r)
	if e != nil {
		return e
	}
	return c.Setting.Create().SetName(storeRulesKey).SetValue(string(v)).OnConflictColumns(setting.FieldName).UpdateNewValues().Exec(ctx)
}
