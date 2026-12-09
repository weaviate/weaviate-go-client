package backup_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate-go-client/v6/backup"
	"github.com/weaviate/weaviate-go-client/v6/internal/api"
	"github.com/weaviate/weaviate-go-client/v6/internal/testkit"
)

func TestNewClient(t *testing.T) {
	require.Panics(t, func() {
		backup.NewClient(nil)
	}, "nil transport")
}

func TestClient_Create(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options backup.CreateOptions
		stubs   []testkit.Stub[api.CreateBackupRequest, api.BackupInfo]
		want    *backup.Info  // Expected return value.
		err     testkit.Error // Expected error.
	}{
		{
			name: "successfully",
			options: backup.CreateOptions{
				Backend:            "filesystem",
				ID:                 "bak-1",
				Path:               "/path/to/backup",
				Endpoint:           "s3.amazonaws.com",
				Bucket:             "my-backups",
				IncludeCollections: []string{"Songs"},
				ExcludeCollections: []string{"Pizza"},
				BaseBackupID:       "bak-0",
				MaxCPUPercentage:   92,
				ChunkSizeMiB:       20,
				CompressionLevel:   backup.CompressionLevelDefault,
				Deduplicated:       true,
				ConvergenceTimeout: 30 * time.Second,
			},
			stubs: []testkit.Stub[api.CreateBackupRequest, api.BackupInfo]{
				{
					Request: &api.CreateBackupRequest{
						Backend:            "filesystem",
						ID:                 "bak-1",
						BackupPath:         "/path/to/backup",
						Endpoint:           "s3.amazonaws.com",
						Bucket:             "my-backups",
						IncludeCollections: []string{"Songs"},
						ExcludeCollections: []string{"Pizza"},
						BaseBackupID:       "bak-0",
						MaxCPUPercentage:   92,
						ChunkSizeMiB:       20,
						CompressionLevel:   api.BackupCompressionLevelDefault,
						Deduplicated:       true,
						ConvergenceTimeout: 30 * time.Second,
					},
					Response: api.BackupInfo{
						Backend:             "filesystem",
						ID:                  "bak-1",
						Path:                "/path/to/backup",
						Bucket:              "my-backups",
						Status:              api.BackupStatusStarted,
						IncludesCollections: []string{"Songs"},
					},
				},
			},
			want: &backup.Info{
				Backend:             "filesystem",
				ID:                  "bak-1",
				Path:                "/path/to/backup",
				Bucket:              "my-backups",
				Status:              backup.StatusStarted,
				IncludesCollections: []string{"Songs"},
			},
		},
		{
			name: "with error",
			stubs: []testkit.Stub[api.CreateBackupRequest, api.BackupInfo]{
				{Err: testkit.ErrWhaam},
			},
			err: testkit.ExpectError,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			transport := testkit.NewTransport(t, tt.stubs)
			c := backup.NewClient(transport)
			require.NotNil(t, c, "nil client")

			got, err := c.Create(t.Context(), tt.options)
			tt.err.Require(t, err, "create error")
			require.EqualExportedValues(t, tt.want, got, "returned info")
		})
	}
}

func TestClient_Restore(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options backup.RestoreOptions
		stubs   []testkit.Stub[api.RestoreBackupRequest, api.BackupInfo]
		want    *backup.Info  // Expected return value.
		err     testkit.Error // Expected error.
	}{
		{
			name: "successfully",
			options: backup.RestoreOptions{
				Backend:            "filesystem",
				ID:                 "bak-1",
				Path:               "/path/to/backup",
				Endpoint:           "s3.amazonaws.com",
				Bucket:             "my-backups",
				IncludeCollections: []string{"Songs"},
				ExcludeCollections: []string{"Pizza"},
				MaxCPUPercentage:   92,
				OverwriteAlias:     true,
				RestoreUsers:       backup.RBACRestoreAll,
				RestoreRoles:       backup.RBACRestoreNone,
				NodeMapping:        map[string]string{"node-1": "node-a"},
			},
			stubs: []testkit.Stub[api.RestoreBackupRequest, api.BackupInfo]{
				{
					Request: &api.RestoreBackupRequest{
						Backend:            "filesystem",
						ID:                 "bak-1",
						BackupPath:         "/path/to/backup",
						Endpoint:           "s3.amazonaws.com",
						Bucket:             "my-backups",
						IncludeCollections: []string{"Songs"},
						ExcludeCollections: []string{"Pizza"},
						MaxCPUPercentage:   92,
						OverwriteAlias:     true,
						RestoreUsers:       api.RBACRestoreAll,
						RestoreRoles:       api.RBACRestoreNone,
						NodeMapping:        map[string]string{"node-1": "node-a"},
					},
					Response: api.BackupInfo{
						Backend:             "filesystem",
						ID:                  "bak-1",
						Path:                "/path/to/backup",
						Status:              api.BackupStatusSuccess,
						IncludesCollections: []string{"Songs"},
						SizeGiB:             testkit.Ptr[float32](.6),
					},
				},
			},
			want: &backup.Info{
				Backend:             "filesystem",
				ID:                  "bak-1",
				Path:                "/path/to/backup",
				Status:              backup.StatusSuccess,
				IncludesCollections: []string{"Songs"},
				SizeGiB:             testkit.Ptr[float32](.6),
			},
		},
		{
			name: "with error",
			stubs: []testkit.Stub[api.RestoreBackupRequest, api.BackupInfo]{
				{Err: testkit.ErrWhaam},
			},
			err: testkit.ExpectError,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			transport := testkit.NewTransport(t, tt.stubs)
			c := backup.NewClient(transport)
			require.NotNil(t, c, "nil client")

			got, err := c.Restore(t.Context(), tt.options)
			tt.err.Require(t, err, "restore error")
			require.EqualExportedValues(t, tt.want, got, "returned info")
		})
	}
}

func TestClient_List(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options backup.ListOptions
		stubs   []testkit.Stub[api.ListBackupsRequest, []api.BackupInfo]
		want    []backup.Info // Expected return value.
		err     testkit.Error // Expected error.
	}{
		{
			name: "successfully",
			options: backup.ListOptions{
				Backend:         "filesystem",
				StartingTimeAsc: true,
			},
			stubs: []testkit.Stub[api.ListBackupsRequest, []api.BackupInfo]{
				{
					Request: &api.ListBackupsRequest{
						Backend:         "filesystem",
						StartingTimeAsc: true,
					},
					Response: []api.BackupInfo{
						{ID: "bak-1", BaseBackupID: "bak-0"},
						{ID: "bak-2", BaseBackupID: "bak-1"},
						{ID: "bak-3"},
					},
				},
			},
			want: []backup.Info{
				{ID: "bak-1", BaseBackupID: "bak-0"},
				{ID: "bak-2", BaseBackupID: "bak-1"},
				{ID: "bak-3"},
			},
		},
		{
			name: "with error",
			stubs: []testkit.Stub[api.ListBackupsRequest, []api.BackupInfo]{
				{Err: testkit.ErrWhaam},
			},
			err: testkit.ExpectError,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			transport := testkit.NewTransport(t, tt.stubs)
			c := backup.NewClient(transport)
			require.NotNil(t, c, "nil client")

			got, err := c.List(t.Context(), tt.options)
			tt.err.Require(t, err, "list error")
			require.EqualExportedValues(t, tt.want, got, "returned info")
		})
	}
}

func TestClient_Cancel(t *testing.T) {
	for _, tt := range []struct {
		name   string
		cancel func(context.Context, *backup.Client) error // Call appropriate cancel function.
		stubs  []testkit.Stub[api.CancelBackupRequest, any]
		err    testkit.Error // Expected error.
	}{
		{
			name: "cancel create successfully",
			cancel: func(ctx context.Context, c *backup.Client) error {
				return c.CancelCreate(ctx, backup.CancelOptions{
					Backend: "filesystem",
					ID:      "bak-1",
				})
			},
			stubs: []testkit.Stub[api.CancelBackupRequest, any]{
				{
					Request: &api.CancelBackupRequest{
						Backend:   "filesystem",
						ID:        "bak-1",
						Operation: api.BackupOperationCreate,
					},
				},
			},
		},
		{
			name: "cancel create with error",
			cancel: func(ctx context.Context, c *backup.Client) error {
				return c.CancelCreate(ctx, backup.CancelOptions{})
			},
			stubs: []testkit.Stub[api.CancelBackupRequest, any]{
				{Err: testkit.ErrWhaam},
			},
			err: testkit.ExpectError,
		},
		{
			name: "cancel restore successfully",
			cancel: func(ctx context.Context, c *backup.Client) error {
				return c.CancelRestore(ctx, backup.CancelOptions{
					Backend: "filesystem",
					ID:      "bak-1",
				})
			},
			stubs: []testkit.Stub[api.CancelBackupRequest, any]{
				{
					Request: &api.CancelBackupRequest{
						Backend:   "filesystem",
						ID:        "bak-1",
						Operation: api.BackupOperationRestore,
					},
				},
			},
		},
		{
			name: "cancel restore with error",
			cancel: func(ctx context.Context, c *backup.Client) error {
				return c.CancelRestore(ctx, backup.CancelOptions{})
			},
			stubs: []testkit.Stub[api.CancelBackupRequest, any]{
				{Err: testkit.ErrWhaam},
			},
			err: testkit.ExpectError,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			transport := testkit.NewTransport(t, tt.stubs)
			c := backup.NewClient(transport)
			require.NotNil(t, c, "nil client")

			err := tt.cancel(t.Context(), c)
			tt.err.Require(t, err, "cancel error")
		})
	}
}
