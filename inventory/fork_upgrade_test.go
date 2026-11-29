package inventory

import (
	"context"
	"entgo.io/ent/dialect/sql/schema"
	"github.com/cloudreve/Cloudreve/v4/ent"
	entmigrate "github.com/cloudreve/Cloudreve/v4/ent/migrate"
	"github.com/cloudreve/Cloudreve/v4/ent/setting"
	"github.com/cloudreve/Cloudreve/v4/pkg/boolset"
	"github.com/cloudreve/Cloudreve/v4/pkg/cache"
	"github.com/cloudreve/Cloudreve/v4/pkg/logging"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
)

// Use a disposable database only; SQLite defaults to a fresh temporary file.
func TestForkSchemaUpgrade(t *testing.T) {
	driver, dsn := os.Getenv("CLOUDREVEX_TEST_DRIVER"), os.Getenv("CLOUDREVEX_TEST_DSN")
	if driver == "" {
		driver = "sqlite3"
		dsn = "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "old.db"))
	} else {
		require.NotEmpty(t, dsn)
	}
	client, err := ent.Open(driver, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	ctx := context.Background()
	legacy := make([]*schema.Table, 0, len(entmigrate.Tables))
	for _, tbl := range entmigrate.Tables {
		if tbl.Name != "activities" && tbl.Name != "abuse_reports" {
			legacy = append(legacy, tbl)
		}
	}
	require.NoError(t, entmigrate.Create(ctx, client.Schema, legacy))
	_, err = client.Activity.Query().Count(ctx)
	require.Error(t, err)
	p := client.StoragePolicy.Create().SetName("existing").SetType("local").SaveX(ctx)
	g := client.Group.Create().SetName("existing").SetStoragePolicyID(p.ID).SetMaxStorage(4096).SetPermissions(&boolset.BooleanSet{}).SaveX(ctx)
	u := client.User.Create().SetEmail("upgrade@example.net").SetNick("upgrade").SetGroupID(g.ID).SaveX(ctx)
	f := client.File.Create().SetName("saved").SetOwnerID(u.ID).SetType(1).SaveX(ctx)
	s := client.Share.Create().SetFile(f).SetUser(u).SaveX(ctx)
	const version = "4.19.1"
	client.Setting.Create().SetName(DBVersionPrefix + version).SetValue("installed").SaveX(ctx)
	client.Setting.Create().SetName("siteName").SetValue("keep-me").SaveX(ctx)
	l := logging.NewConsoleLogger(logging.LevelError)
	kv := cache.NewMemoStore("", l)
	for i := 0; i < 2; i++ {
		_, e := InitializeDBClient(l, client, kv, version)
		require.NoError(t, e)
	}
	require.Equal(t, "keep-me", client.Setting.Query().Where(setting.NameEQ("siteName")).OnlyX(ctx).Value)
	require.Equal(t, u.ID, client.File.GetX(ctx, f.ID).OwnerID)
	require.Equal(t, f.ID, s.QueryFile().OnlyX(ctx).ID)
	group := client.Group.GetX(ctx, g.ID)
	require.Equal(t, p.ID, group.StoragePolicyID)
	require.EqualValues(t, 4096, group.MaxStorage)
	require.Zero(t, client.AbuseReport.Query().CountX(ctx))
	require.Zero(t, client.Activity.Query().CountX(ctx))
	require.Equal(t, 1, client.Setting.Query().Where(setting.NameEQ("cloudrevex_schema_1")).CountX(ctx))
}
