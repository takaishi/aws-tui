package codepipeline

import (
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/codepipeline/types"
)

var testNow = time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)

func TestActionItemApproval(t *testing.T) {
	pending := types.ActionState{
		ActionName: aws.String("Approve"),
		LatestExecution: &types.ActionExecution{
			Status: types.ActionExecutionStatusInProgress,
			Token:  aws.String("token"),
		},
	}
	item := actionItem(nil, "p", "s", pending, testNow)
	if len(item.Actions) != 2 || item.Actions[0].Key != "a" || item.Actions[1].Key != "x" {
		t.Fatalf("pending approval actions = %+v, want approve/reject", item.Actions)
	}
	if !strings.Contains(item.Prefix, "⏳") || item.Meta != "waiting for approval" {
		t.Errorf("pending approval prefix/meta = %q / %q", item.Prefix, item.Meta)
	}

	// A finished approval, or a non-approval action, offers no actions.
	for _, as := range []types.ActionState{
		{ActionName: aws.String("Approve"), LatestExecution: &types.ActionExecution{Status: types.ActionExecutionStatusSucceeded, Token: aws.String("token")}},
		{ActionName: aws.String("Build"), LatestExecution: &types.ActionExecution{Status: types.ActionExecutionStatusInProgress}},
		{ActionName: aws.String("Deploy")},
	} {
		if item := actionItem(nil, "p", "s", as, testNow); len(item.Actions) != 0 {
			t.Errorf("%s: unexpected actions %+v", aws.ToString(as.ActionName), item.Actions)
		}
	}
}

func TestCurrentStageItems(t *testing.T) {
	st := types.StageState{
		StageName:       aws.String("Build"),
		LatestExecution: &types.StageExecution{Status: types.StageExecutionStatusInProgress, PipelineExecutionId: aws.String("old-execution-id")},
		ActionStates: []types.ActionState{
			{ActionName: aws.String("Plan"), LatestExecution: &types.ActionExecution{Status: types.ActionExecutionStatusSucceeded}},
			{ActionName: aws.String("Approve"), LatestExecution: &types.ActionExecution{Status: types.ActionExecutionStatusInProgress, Token: aws.String("t")}},
		},
		InboundTransitionState: &types.TransitionState{Enabled: false, DisabledReason: aws.String("freeze")},
	}
	items := currentStageItems(nil, "p", st, "new-execution-id", testNow)
	if len(items) != 3 {
		t.Fatalf("got %d rows, want stage + 2 actions", len(items))
	}
	want := "InProgress · previous execution old-exec · ⏳ approval pending · transition disabled"
	if items[0].Name != "Build" || items[0].Meta != want {
		t.Errorf("stage row = %q (%q), want Build (%q)", items[0].Name, items[0].Meta, want)
	}
	if !strings.Contains(items[1].Prefix, "├") || !strings.Contains(items[2].Prefix, "└") {
		t.Errorf("action tree prefixes = %q, %q", items[1].Prefix, items[2].Prefix)
	}
	if len(items[2].Actions) != 2 {
		t.Error("approval row in the flow should keep approve/reject")
	}
}

func TestPipelineMeta(t *testing.T) {
	started := testNow.Add(-8 * 24 * time.Hour)
	execs := []types.PipelineExecutionSummary{
		{
			Status:    types.PipelineExecutionStatusSucceeded,
			StartTime: &started,
			SourceRevisions: []types.SourceRevision{{
				ActionName:      aws.String("Source"),
				RevisionId:      aws.String("a1b2c3d4e5f60718"),
				RevisionSummary: aws.String(`{"ProviderType":"GitHub","CommitMessage":"Fix login redirect (#128)\n\nbody"}`),
			}},
		},
		{Status: types.PipelineExecutionStatusSuperseded},
		{Status: types.PipelineExecutionStatusFailed},
	}
	want := "Succeeded · 8 days ago · Source a1b2c3d4: Fix login redirect (#128)"
	if got := pipelineMeta(execs, testNow); got != want {
		t.Errorf("pipelineMeta =\n  %q\nwant\n  %q", got, want)
	}
	if got := pipelineMeta(nil, testNow); got != "no executions" {
		t.Errorf("pipelineMeta(nil) = %q", got)
	}
	if icon := latestIcon(execs); !strings.Contains(icon, "✓") || strings.ContainsAny(icon, "⊝✗") {
		t.Errorf("latestIcon = %q, want only the latest (✓)", icon)
	}
	if icon := latestIcon(nil); !strings.Contains(icon, "·") {
		t.Errorf("latestIcon(nil) = %q, want ·", icon)
	}
	if got := revisionMessage("plain message\nmore"); got != "plain message" {
		t.Errorf("revisionMessage plain = %q", got)
	}
}

func TestBuildExecutionFlow(t *testing.T) {
	at := func(m int) *time.Time { t := testNow.Add(time.Duration(m) * time.Minute); return &t }
	stages := []types.StageState{
		{StageName: aws.String("Source"), ActionStates: []types.ActionState{{ActionName: aws.String("Source")}}},
		{StageName: aws.String("Build"), ActionStates: []types.ActionState{{ActionName: aws.String("Plan")}, {ActionName: aws.String("Apply")}}},
		{StageName: aws.String("Deploy"), ActionStates: []types.ActionState{{ActionName: aws.String("Deploy")}}},
	}
	details := []types.ActionExecutionDetail{
		// Retried: the later attempt wins.
		{StageName: aws.String("Build"), ActionName: aws.String("Plan"), Status: types.ActionExecutionStatusSucceeded, StartTime: at(5)},
		{StageName: aws.String("Build"), ActionName: aws.String("Plan"), Status: types.ActionExecutionStatusFailed, StartTime: at(2)},
		{StageName: aws.String("Build"), ActionName: aws.String("Apply"), Status: types.ActionExecutionStatusFailed, StartTime: at(6)},
		{StageName: aws.String("Source"), ActionName: aws.String("Source"), Status: types.ActionExecutionStatusSucceeded, StartTime: at(0)},
		// An action since removed from the pipeline.
		{StageName: aws.String("Old"), ActionName: aws.String("Gone"), Status: types.ActionExecutionStatusSucceeded, StartTime: at(1)},
	}
	flow := buildExecutionFlow(stages, details)

	var got []string
	for _, fs := range flow {
		got = append(got, fs.name+"="+fs.status)
	}
	want := "Source=Succeeded Build=Failed Deploy=not run Old=Succeeded"
	if strings.Join(got, " ") != want {
		t.Errorf("flow = %v, want %s", got, want)
	}
	if plan := flow[1].actions[0]; plan.name != "Plan" || plan.detail.Status != types.ActionExecutionStatusSucceeded {
		t.Errorf("Plan should keep its latest attempt, got %+v", plan.detail)
	}
	if flow[2].actions[0].detail != nil {
		t.Error("Deploy did not run in this execution")
	}
}
