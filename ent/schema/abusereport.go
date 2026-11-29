package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AbuseReport records a user complaint without exposing the reporter to its subject.
type AbuseReport struct{ ent.Schema }

func (AbuseReport) Mixin() []ent.Mixin { return []ent.Mixin{CommonMixin{}} }
func (AbuseReport) Fields() []ent.Field {
	return []ent.Field{field.Enum("target_kind").Values("user", "share"), field.Int("target_id").Positive(), field.Int("reporter_id").Positive(), field.String("reason").MaxLen(2000).NotEmpty(), field.Enum("status").Values("open", "resolved", "dismissed").Default("open"), field.Int("reviewer_id").Optional(), field.String("resolution").MaxLen(2000).Optional()}
}
func (AbuseReport) Indexes() []ent.Index {
	return []ent.Index{index.Fields("status", "id"), index.Fields("reporter_id", "created_at")}
}
