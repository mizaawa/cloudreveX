package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type StoreOrder struct{ ent.Schema }

func (StoreOrder) Mixin() []ent.Mixin { return []ent.Mixin{CommonMixin{}} }
func (StoreOrder) Fields() []ent.Field {
	return []ent.Field{
		field.String("order_key").MaxLen(160).Unique().Sensitive(),
		field.Int("buyer"),
		field.Int("product").Default(0),
		field.Int("share_id").Default(0),
		field.Int("seller").Default(0),
		field.String("label").MaxLen(255),
		field.String("kind").MaxLen(16),
		field.String("state").MaxLen(16),
		field.Int64("value"),
		field.Int64("price").Default(0),
		field.Int("days").Default(0),
		field.Time("ends_at").Nillable().Optional(),
	}
}
func (StoreOrder) Indexes() []ent.Index {
	return []ent.Index{index.Fields("buyer", "state", "kind", "ends_at")}
}
