package middleware

import (
	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/activitylog"
	"github.com/gin-gonic/gin"
	"net/http"
	"strings"
)

// Record administrative mutation attempts. The API returns business errors in HTTP 200,
// so these events intentionally do not label an attempted operation as a success.
func AuditAdminMutation(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		d := dependency.FromContext(c)
		uid := inventory.UserFromContext(c).ID
		// Store a route template only; query strings, credentials and request bodies never belong in an audit feed.
		action := "admin.attempt:" + c.Request.Method + " " + strings.TrimPrefix(c.FullPath(), "/api/v4/admin/")
		if err := activitylog.Record(c, d.DBClient(), action, uid, uid, 0); err != nil {
			d.Logger().Warning("Unable to record admin activity: %s", err)
		}
	}
	c.Next()
}
