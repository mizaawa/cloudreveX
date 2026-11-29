package controllers

import (
	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/ent/abusereport"
	"github.com/cloudreve/Cloudreve/v4/ent/activity"
	"github.com/cloudreve/Cloudreve/v4/ent/schema"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/gin-gonic/gin"
	"strconv"
	"strings"
	"time"
)

func reply(c *gin.Context, data any, err error) {
	if err != nil {
		c.JSON(200, serializer.Err(c, err))
		return
	}
	c.JSON(200, serializer.Response{Data: data})
}
func invalid(c *gin.Context, msg string) {
	reply(c, nil, serializer.NewError(serializer.CodeParamErr, msg, nil))
}
func ReportAbuse(c *gin.Context) {
	var input struct {
		Kind   string `json:"kind" binding:"required,oneof=user share"`
		Target string `json:"target" binding:"required,max=80"`
		Reason string `json:"reason" binding:"required,max=2000"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.Reason) == "" {
		invalid(c, "Invalid abuse report")
		return
	}
	d := dependency.FromContext(c)
	kind := hashid.UserID
	if input.Kind == "share" {
		kind = hashid.ShareID
	}
	id, err := d.HashIDEncoder().Decode(input.Target, kind)
	if err != nil || id < 1 {
		invalid(c, "Invalid target")
		return
	}
	db := d.DBClient()
	if input.Kind == "share" {
		_, err = db.Share.Get(c, id)
	} else {
		_, err = db.User.Get(c, id)
	}
	if err != nil {
		reply(c, nil, serializer.NewError(serializer.CodeNotFound, "Target unavailable", nil))
		return
	}
	uid := inventory.UserFromContext(c).ID
	count, err := db.AbuseReport.Query().Where(abusereport.ReporterIDEQ(uid), abusereport.CreatedAtGT(time.Now().Add(-time.Hour))).Count(c)
	if err != nil {
		reply(c, nil, err)
		return
	}
	if count >= 10 {
		invalid(c, "Hourly report limit reached")
		return
	}
	v, err := db.AbuseReport.Create().SetTargetKind(abusereport.TargetKind(input.Kind)).SetTargetID(id).SetReporterID(uid).SetReason(strings.TrimSpace(input.Reason)).Save(c)
	if err != nil {
		reply(c, nil, err)
		return
	}
	reply(c, gin.H{"id": v.ID, "status": v.Status}, nil)
}
func ModerationQueue(c *gin.Context) {
	q := dependency.FromContext(c).DBClient().AbuseReport.Query()
	if k := c.Query("status"); k != "" {
		if k != "open" && k != "resolved" && k != "dismissed" {
			invalid(c, "Invalid status")
			return
		}
		q.Where(abusereport.StatusEQ(abusereport.Status(k)))
	}
	if before, _ := strconv.Atoi(c.Query("before")); before > 0 {
		q.Where(abusereport.IDLT(before))
	}
	v, e := q.Order(ent.Desc(abusereport.FieldID)).Limit(50).All(c)
	reply(c, v, e)
}
func ReviewAbuse(c *gin.Context) {
	var i struct {
		Status     string `json:"status" binding:"required,oneof=resolved dismissed"`
		Resolution string `json:"resolution" binding:"required,max=2000"`
	}
	id, e := strconv.Atoi(c.Param("id"))
	if e != nil || id < 1 || c.ShouldBindJSON(&i) != nil || strings.TrimSpace(i.Resolution) == "" {
		invalid(c, "Invalid review")
		return
	}
	n, e := dependency.FromContext(c).DBClient().AbuseReport.Update().Where(abusereport.IDEQ(id), abusereport.StatusEQ(abusereport.StatusOpen)).SetStatus(abusereport.Status(i.Status)).SetResolution(strings.TrimSpace(i.Resolution)).SetReviewerID(inventory.UserFromContext(c).ID).Save(c)
	if e == nil && n != 1 {
		e = serializer.NewError(serializer.CodeConflict, "Report is no longer open", nil)
	}
	reply(c, n, e)
}
func ActivityFeed(admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		d := dependency.FromContext(c)
		q := d.DBClient().Activity.Query()
		q.Where(activity.ArchivedEQ(admin && c.Query("archived") == "true"))
		uid := inventory.UserFromContext(c).ID
		if s := c.Query("file"); s != "" {
			id, e := d.HashIDEncoder().Decode(s, hashid.FileID)
			if e != nil {
				invalid(c, "Invalid file")
				return
			}
			q.Where(activity.FileIDEQ(id))
			if !admin {
				q.Where(activity.OwnerIDEQ(uid))
			}
		} else if !admin {
			q.Where(activity.ActorIDEQ(uid))
		}
		if n, _ := strconv.Atoi(c.Query("before")); n > 0 {
			q.Where(activity.IDLT(n))
		}
		rows, err := q.Order(ent.Desc(activity.FieldID)).Limit(50).All(c)
		if err != nil {
			reply(c, nil, err)
			return
		}
		if !admin {
			for _, r := range rows {
				r.Address = ""
				r.Agent = ""
			}
		}
		reply(c, rows, nil)
	}
}
func ChangeActivity(c *gin.Context) {
	var i struct {
		IDs    []int  `json:"ids" binding:"required,min=1,max=1000,dive,min=1"`
		Action string `json:"action" binding:"required,oneof=archive delete"`
	}
	if c.ShouldBindJSON(&i) != nil {
		invalid(c, "Invalid activity change")
		return
	}
	db := dependency.FromContext(c).DBClient()
	var n int
	var err error
	if i.Action == "archive" {
		n, err = db.Activity.Update().Where(activity.IDIn(i.IDs...), activity.ArchivedEQ(false)).SetArchived(true).Save(c)
	} else {
		n, err = db.Activity.Delete().Where(activity.IDIn(i.IDs...), activity.ArchivedEQ(true)).Exec(schema.SkipSoftDelete(c))
	}
	reply(c, n, err)
}
