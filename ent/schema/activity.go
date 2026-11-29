package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// Activity is intentionally independent of the lifetimes of its actor and file.
type Activity struct{ ent.Schema }

func (Activity) Mixin() []ent.Mixin { return []ent.Mixin{CommonMixin{}} }
func (Activity) Fields() []ent.Field {
	return []ent.Field{field.String("action").MaxLen(64).NotEmpty(), field.Int("actor_id").Default(0), field.Int("owner_id").Default(0), field.Int("file_id").Optional(), field.String("address").MaxLen(64).Optional(), field.String("agent").MaxLen(512).Optional(), field.Bool("archived").Default(false)}
}
func (Activity) Indexes() []ent.Index {
	return []ent.Index{index.Fields("actor_id", "id"), index.Fields("owner_id", "file_id", "id"), index.Fields("archived", "id")}
}
