package services

import (
	"testing"

	"github.com/stretchr/testify/require"
	pb "github.com/texauhq/texau-v3-workflows/pkg/proto/backend"
)

const testMillicreditsPerCredit int32 = 1000

func TestGetMilestoneCredits_ReturnsMillicredits(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		milestoneType pb.MilestoneType
		wantMilli     int32
		wantDisplay   int32
	}{
		{
			name:          "import CRM data",
			milestoneType: pb.MilestoneType_MILESTONE_TYPE_IMPORT_CRM_DATA,
			wantMilli:     100_000,
			wantDisplay:   100,
		},
		{
			name:          "run table waterfall",
			milestoneType: pb.MilestoneType_MILESTONE_TYPE_RUN_TABLE_WATERFALL,
			wantMilli:     50_000,
			wantDisplay:   50,
		},
		{
			name:          "run table webhook",
			milestoneType: pb.MilestoneType_MILESTONE_TYPE_RUN_TABLE_WEBHOOK,
			wantMilli:     50_000,
			wantDisplay:   50,
		},
		{
			name:          "run table scheduler",
			milestoneType: pb.MilestoneType_MILESTONE_TYPE_RUN_TABLE_SCHEDULER,
			wantMilli:     50_000,
			wantDisplay:   50,
		},
		{
			name:          "save table template",
			milestoneType: pb.MilestoneType_MILESTONE_TYPE_SAVE_TABLE_TEMPLATE,
			wantMilli:     50_000,
			wantDisplay:   50,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := getMilestoneCredits(tc.milestoneType)
			require.True(t, ok)
			require.Equal(t, tc.wantMilli, got)

			// Milestone credit values must be stored in milli-credits.
			require.Equal(t, int32(0), got%testMillicreditsPerCredit)
			require.Equal(t, tc.wantDisplay, got/testMillicreditsPerCredit)
		})
	}
}

func TestGetMilestoneCredits_UnknownMilestone(t *testing.T) {
	t.Parallel()

	got, ok := getMilestoneCredits(pb.MilestoneType_MILESTONE_TYPE_UNSPECIFIED)
	require.False(t, ok)
	require.Equal(t, int32(0), got)
}

func TestGetAllMilestoneConfigs_AreExpressedInMillicredits(t *testing.T) {
	t.Parallel()

	configs := getAllMilestoneConfigs()
	require.NotEmpty(t, configs)

	for _, cfg := range configs {
		require.NotEmpty(t, cfg.Name)
		require.Greater(t, cfg.Credits, int32(0))
		require.Equal(t, int32(0), cfg.Credits%testMillicreditsPerCredit)
	}
}
