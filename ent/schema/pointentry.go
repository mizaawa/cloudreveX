package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type PointEntry struct{ ent.Schema }

func (PointEntry) Mixin() []ent.Mixin { return []ent.Mixin{CommonMixin{}} }
func (PointEntry) Fields() []ent.Field {
	return []ent.Field{
		field.Int("account"),
		field.Int("order_id"),
		field.Int64("delta"),
		field.String("reason").MaxLen(24),
	}
}
func (PointEntry) Indexes() []ent.Index {
	return []ent.Index{index.Fields("account", "order_id", "reason").Unique()}
}
