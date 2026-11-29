// Package activitylog writes application events after the business transaction has committed.
package activitylog

import (
	"context"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/pkg/auth/requestinfo"
	"strings"
	"unicode/utf8"
)

func clip(s string, n int) string {
	s = strings.ToValidUTF8(s, "?")
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
func Record(ctx context.Context, db *ent.Client, action string, actor, owner, file int) error {
	s := db.Activity.Create().SetAction(clip(action, 64)).SetActorID(actor).SetOwnerID(owner).SetFileID(file)
	if ri := requestinfo.RequestInfoFromContext(ctx); ri != nil {
		s.SetAgent(clip(ri.UserAgent, 512)).SetAddress(clip(ri.IP, 64))
	}
	return s.Exec(ctx)
}
