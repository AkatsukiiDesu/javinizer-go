package batch

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/javinizer/javinizer-go/internal/api/contracts"
	"github.com/javinizer/javinizer-go/internal/api/testkit"
	"github.com/javinizer/javinizer-go/internal/config"
	"github.com/javinizer/javinizer-go/internal/models"
	"github.com/javinizer/javinizer-go/internal/videocollision"
	"github.com/javinizer/javinizer-go/internal/worker"
	"github.com/javinizer/javinizer-go/internal/worker/resultstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type replaceTagHarness struct {
	router *gin.Engine
	job    *worker.BatchJob
	base   string
	source string
	target string
	output string
}

// newReplaceTagHarness builds a completed job whose single file is already
// destined for an occupied destination (an earlier copy of the same title sits
// there), with output.replace_existing_tags set to tags.
func newReplaceTagHarness(t *testing.T, tags []string, sourceName string) *replaceTagHarness {
	t.Helper()
	cfg := config.DefaultConfig(nil, nil)
	root := t.TempDir()
	input := filepath.Join(root, "input")
	output := filepath.Join(root, "output")
	require.NoError(t, os.MkdirAll(input, 0o755))
	require.NoError(t, os.MkdirAll(output, 0o755))
	cfg.API.Security.AllowedDirectories = []string{root}
	cfg.Output.Template.FolderFormat = "<ID>"
	cfg.Output.Template.FileFormat = "<ID>"
	cfg.Output.Template.SubfolderFormat = nil
	cfg.Output.Operation.RenameFile = true
	cfg.Output.Operation.AllowRevert = false
	cfg.Output.Operation.ReplaceExistingTags = tags
	deps := createTestDeps(t, cfg, "")
	rt := testkit.GetTestRuntime(deps)

	movie := models.Movie{ID: "IPX-277", ContentID: "ipx00277", Title: "Synthetic"}
	_, err := deps.Repos.MovieRepo.Upsert(t.Context(), &movie)
	require.NoError(t, err)
	stored, err := deps.Repos.MovieRepo.FindByContentID(t.Context(), movie.ContentID)
	require.NoError(t, err)

	source := filepath.Join(input, sourceName)
	require.NoError(t, os.WriteFile(source, []byte("incoming video"), 0o644))
	job := deps.JobStore.CreateJobBatch([]string{source})
	setJobResult(job, source, &resultstore.MovieResult{ResultID: "tag277", Status: models.JobStatusCompleted, Movie: stored, PersistedMovie: true,
		FileMatchInfo: models.FileMatchInfo{Path: source, Name: filepath.Base(source), Extension: ".mp4", MovieID: movie.ID}})
	setJobStatus(job, models.JobStatusCompleted)

	router := gin.New()
	router.POST("/batch/:id/video-collisions", videoCollisionReview(rt))
	router.POST("/batch/:id/organize", organizeJob(rt))
	h := &replaceTagHarness{router: router, job: job, base: "/batch/" + job.GetID(), source: source, output: output}

	// Learn where the file will land, then occupy it with the "existing" release.
	var review videoCollisionReport
	response := doJSON(t, router, http.MethodPost, h.base+"/video-collisions", h.request())
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &review))
	require.Len(t, review.Items, 1)
	h.target = review.Items[0].Destination
	require.NoError(t, os.MkdirAll(filepath.Dir(h.target), 0o755))
	require.NoError(t, os.WriteFile(h.target, []byte("existing video"), 0o644))
	return h
}

func (h *replaceTagHarness) request() contracts.OrganizeRequest {
	return contracts.OrganizeRequest{Destination: h.output, CopyOnly: true, SkipNFO: true, SkipDownload: true}
}

func (h *replaceTagHarness) review(t *testing.T) videoCollisionReport {
	t.Helper()
	var report videoCollisionReport
	response := doJSON(t, h.router, http.MethodPost, h.base+"/video-collisions", h.request())
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &report))
	return report
}

func (h *replaceTagHarness) targetBody(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(h.target)
	require.NoError(t, err)
	return string(body)
}

func TestReplaceTags_TaggedFileReplacesExistingThroughReviewedPath(t *testing.T) {
	h := newReplaceTagHarness(t, []string{"LTX"}, "IPX-277-LTX.mp4")

	report := h.review(t)
	require.Len(t, report.Items, 1)
	assert.Equal(t, 0, report.Unresolved, "a tagged collision needs no manual decision")
	assert.Equal(t, 1, report.Replaced)
	assert.Equal(t, "file", report.Items[0].Kind)
	assert.Equal(t, videocollision.Replace, report.Items[0].AutoPolicy, "the review shows it as automatically resolved")
	assert.NotEmpty(t, report.Items[0].ReviewToken, "resolved with a real signed receipt, not by skipping verification")

	// Apply with NO decision supplied by the client.
	response := doJSON(t, h.router, http.MethodPost, h.base+"/organize", h.request())
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.NoError(t, h.job.Controller().Wait())

	status := h.job.GetStatus()
	require.Equal(t, 0, status.Failed, "%+v", status.Results[h.source])
	assert.Equal(t, "incoming video", h.targetBody(t), "the tagged release took the old file's place")
	assert.Equal(t, "replaced", status.Results[h.source].VideoOutcome)
	require.FileExists(t, h.source, "copy mode leaves the source in place")
}

func TestReplaceTags_UntaggedFileStillNeedsADecision(t *testing.T) {
	h := newReplaceTagHarness(t, []string{"LTX"}, "IPX-277-original.mp4")

	report := h.review(t)
	assert.Equal(t, 1, report.Unresolved)
	assert.Empty(t, report.Items[0].AutoPolicy)

	response := doJSON(t, h.router, http.MethodPost, h.base+"/organize", h.request())
	require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
	assert.Equal(t, "existing video", h.targetBody(t), "nothing was replaced")
}

func TestReplaceTags_FeatureOffLeavesTaggedFileUnresolved(t *testing.T) {
	h := newReplaceTagHarness(t, nil, "IPX-277-LTX.mp4")

	report := h.review(t)
	assert.Equal(t, 1, report.Unresolved, "the setting is opt-in: with no tags configured every collision needs a decision")
	assert.Empty(t, report.Items[0].AutoPolicy)

	response := doJSON(t, h.router, http.MethodPost, h.base+"/organize", h.request())
	require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
	assert.Equal(t, "existing video", h.targetBody(t))
}

func TestReplaceTags_ExplicitSkipDecisionStillWins(t *testing.T) {
	h := newReplaceTagHarness(t, []string{"LTX"}, "IPX-277-LTX.mp4")
	item := h.review(t).Items[0]

	req := h.request()
	req.VideoCollisionDecisions = map[string]videocollision.Decision{
		h.source: {Source: h.source, Destination: item.Destination, Policy: videocollision.Skip, ReviewToken: item.ReviewToken},
	}
	response := doJSON(t, h.router, http.MethodPost, h.base+"/organize", req)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.NoError(t, h.job.Controller().Wait())

	assert.Equal(t, "existing video", h.targetBody(t), "a person's explicit Skip is never overridden by the tag")
	assert.Equal(t, "skipped", h.job.GetStatus().Results[h.source].VideoOutcome)
}
