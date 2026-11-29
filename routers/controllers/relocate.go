package controllers

import (
	"github.com/cloudreve/Cloudreve/v4/application/dependency"
	"github.com/cloudreve/Cloudreve/v4/inventory"
	"github.com/cloudreve/Cloudreve/v4/pkg/filemanager/workflows"
	"github.com/cloudreve/Cloudreve/v4/pkg/hashid"
	"github.com/gin-gonic/gin"
)

// Only resolve the explicitly selected roots in the request. Discovery, I/O and
// integrity checks belong to the resumable worker, not the HTTP goroutine.
func RelocateStorage(c *gin.Context) {
	var in struct {
		Src         []string `json:"src" binding:"required,min=1,max=64,dive,required,max=65535"`
		Policy      string   `json:"dst_policy_id" binding:"required,max=128"`
		BindFolders bool     `json:"bind_folders"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		invalid(c, "Invalid migration request")
		return
	}
	d := dependency.FromContext(c)
	u := inventory.UserFromContext(c)
	id, err := d.HashIDEncoder().Decode(in.Policy, hashid.PolicyID)
	if err != nil || !inventory.GroupAllowsStoragePolicy(u.Edges.Group, id) {
		invalid(c, "Storage policy is not available to this group")
		return
	}
	job, err := workflows.NewRelocateTask(c, d, u, in.Src, id, in.BindFolders)
	if err != nil {
		reply(c, nil, err)
		return
	}
	if err = d.IoIntenseQueue(c).QueueTask(c, job); err != nil {
		reply(c, nil, err)
		return
	}
	// The worker may already be updating this job. Only return its stable ID;
	// the task list is the authoritative source for status and progress.
	reply(c, gin.H{"id": hashid.EncodeTaskID(d.HashIDEncoder(), job.ID())}, nil)
}
