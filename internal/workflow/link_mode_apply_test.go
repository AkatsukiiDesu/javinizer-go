package workflow

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/javinizer/javinizer-go/internal/history"
	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/javinizer/javinizer-go/internal/operationmode"
	"github.com/javinizer/javinizer-go/internal/organizer"
	"github.com/javinizer/javinizer-go/internal/template"
	"github.com/javinizer/javinizer-go/internal/videocollision"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These run the FENCED apply that the WebUI and CLI use; it publishes through
// ExecuteOrganizePlan, so organizer-only tests cannot cover the link mode.

func linkApplyEnv(t *testing.T, slug string, configured organizer.LinkMode) (*copyIntentE2EEnv, ApplyCmd) {
	t.Helper()
	env := setupCopyIntentE2E(t, slug)
	env.org = organizer.NewOrganizer(env.fs, &organizer.Config{FolderFormat: "<ID>", FileFormat: "<ID>", RenameFile: true, OperationMode: operationmode.OperationModeOrganize, DefaultLinkMode: configured}, template.NewEngine(), nil)
	env.orch.organizer = env.org
	return env, pr260FencedCommand(&env.movie, env.match, env.dest, pr260FencedCounter(t, env.db), operationmode.OperationModeOrganize, false, false, organizer.LinkModeNone, false, false)
}

func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	ai, err := os.Stat(a)
	require.NoError(t, err)
	bi, err := os.Stat(b)
	require.NoError(t, err)
	return os.SameFile(ai, bi)
}

func TestFencedApply_LinkMode(t *testing.T) {
	for _, tc := range []struct {
		name       string
		configured organizer.LinkMode
		requested  organizer.LinkMode
		linked     bool
		operation  models.OperationTypeEnum
	}{
		{"default auto hard links", organizer.LinkModeAuto, organizer.LinkModeNone, true, models.OperationTypeHardlink},
		{"explicit copy overrides the default", organizer.LinkModeAuto, organizer.LinkModeCopy, false, models.OperationTypeCopy},
		{"configured copy copies", organizer.LinkModeCopy, organizer.LinkModeNone, false, models.OperationTypeCopy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, cmd := linkApplyEnv(t, "link-mode", tc.configured)
			cmd.Organize.LinkMode = tc.requested
			result, err := env.orch.Execute(t.Context(), cmd)
			require.NoError(t, err)
			assert.Equal(t, tc.linked, sameFile(t, env.source, result.OrganizeResult.NewPath))
			rows, err := env.repo.FindByBatchJobID(t.Context(), env.jobID)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			assert.Equal(t, tc.operation, rows[0].OperationType, "history must record what was actually done")
		})
	}
}

// The tagged-release replace and the hard-link default are used together.
func TestFencedApply_DefaultLinkReplaceAndUndo(t *testing.T) {
	env, cmd := linkApplyEnv(t, "link-replace", organizer.LinkModeAuto)
	cmd.Organize.ForceUpdate = false
	cmd.Organize.VideoCollisionPolicy = videocollision.Fail
	cmd.Organize.VideoCollisionScope = env.jobID
	plan, err := env.org.PlanOrganize(t.Context(), organizer.OrganizeCmd{Match: env.match, Movie: &env.movie, DestDir: env.dest, OperationMode: operationmode.OperationModeOrganize})
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(plan.TargetPath), 0o755))
	require.NoError(t, os.WriteFile(plan.TargetPath, []byte("older release"), 0o644))
	cmd.Organize.VideoCollisionDecisions = map[string]videocollision.Decision{env.source: issue277Decision(t, env, cmd, plan)}

	result, err := env.orch.Execute(t.Context(), cmd)
	require.NoError(t, err)
	assert.True(t, sameFile(t, env.source, result.OrganizeResult.NewPath))

	reverted, err := history.NewReverter(env.fs, env.repo).RevertBatch(t.Context(), env.jobID)
	require.NoError(t, err)
	require.Equal(t, 1, reverted.Succeeded)
	got, err := os.ReadFile(plan.TargetPath)
	require.NoError(t, err)
	assert.Equal(t, "older release", string(got), "Undo restores the replaced video")
	assert.FileExists(t, env.source)
}

// Without a fence the organizer resolves the link mode a second time; a resolved
// copy must not turn back into "unset" and pick up the configured default.
func TestUnfencedOrganize_ExplicitCopyIsNotLinked(t *testing.T) {
	env, cmd := linkApplyEnv(t, "unfenced-copy", organizer.LinkModeAuto)
	cmd.Organize.LinkMode = organizer.LinkModeCopy
	state := &applyPipelineState{movie: cmd.Movie}
	require.NoError(t, env.orch.stepOrganize(t.Context(), env.orch.resolveLinkMode(t.Context(), cmd), state, &stepCompletion{}))
	assert.False(t, sameFile(t, env.source, state.organizeResult.NewPath))
}
