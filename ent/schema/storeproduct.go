package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

type StoreProduct struct{ ent.Schema }

func (StoreProduct) Mixin() []ent.Mixin { return []ent.Mixin{CommonMixin{}} }
func (StoreProduct) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty().MaxLen(100),
		field.String("kind").MaxLen(16),
		field.Int64("value"),
		field.Int("days").Default(0),
		field.Int64("price"),
		field.Bool("active").Default(true),
	}
}
