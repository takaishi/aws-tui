package codepipeline

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/codepipeline/types"

	"github.com/takaishi/aws-tui/internal/ui"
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

func TestPipelineStatusSummary(t *testing.T) {
	started := testNow.Add(-8 * 24 * time.Hour)
	succeeded := types.PipelineExecutionSummary{
		PipelineExecutionId: aws.String("e1"),
		Status:              types.PipelineExecutionStatusSucceeded,
		StartTime:           &started,
		SourceRevisions: []types.SourceRevision{{
			ActionName:      aws.String("Source"),
			RevisionId:      aws.String("a1b2c3d4e5f60718"),
			RevisionSummary: aws.String(`{"ProviderType":"GitHub","CommitMessage":"Fix login redirect (#128)\n\nbody"}`),
		}},
	}
	icon, cells := (&pipelineStatus{latest: &succeeded}).summary(testNow)
	if want := []string{"Succeeded", "8 days ago", "Source a1b2c3d4: Fix login redirect (#128)"}; !reflect.DeepEqual(cells, want) {
		t.Errorf("succeeded cells = %q, want %q", cells, want)
	}
	if !strings.Contains(icon, "✓") {
		t.Errorf("succeeded icon = %q", icon)
	}
	if needsStage(types.PipelineExecutionStatusSucceeded) || !needsStage(types.PipelineExecutionStatusInProgress) {
		t.Error("only unfinished/failed executions need the stage")
	}

	// Stages: Source done for e2, Plan waiting on approval for e2 (its
	// plan action done), Apply still showing an older execution.
	stage := func(name, exec string, status types.StageExecutionStatus, actions ...types.ActionState) types.StageState {
		return types.StageState{
			StageName:       aws.String(name),
			LatestExecution: &types.StageExecution{PipelineExecutionId: aws.String(exec), Status: status},
			ActionStates:    actions,
		}
	}
	action := func(name string, status types.ActionExecutionStatus, token string) types.ActionState {
		e := &types.ActionExecution{Status: status}
		if token != "" {
			e.Token = aws.String(token)
		}
		return types.ActionState{ActionName: aws.String(name), LatestExecution: e}
	}
	plan := action("terraform-plan", types.ActionExecutionStatusSucceeded, "")
	stages := []types.StageState{
		stage("Source", "e2", types.StageExecutionStatusSucceeded),
		stage("Plan", "e2", types.StageExecutionStatusInProgress, plan, action("Approve", types.ActionExecutionStatusInProgress, "t")),
		stage("Apply", "e1", types.StageExecutionStatusFailed, action("terraform-apply", types.ActionExecutionStatusFailed, "")),
	}
	running := types.PipelineExecutionSummary{PipelineExecutionId: aws.String("e2"), Status: types.PipelineExecutionStatusInProgress}
	status := func(p *pipelineStatus) string {
		_, cells := p.summary(testNow)
		return cells[0]
	}
	icon, _ = (&pipelineStatus{latest: &running, stages: stages}).summary(testNow)
	if got := status(&pipelineStatus{latest: &running, stages: stages}); got != "Waiting for approval at Plan › Approve" || !strings.Contains(icon, "⏳") {
		t.Errorf("approval summary = %q %q", icon, got)
	}

	// A running action: "<status> at <stage> › <action>". An action left
	// Failed by an older run isn't reported in a running stage.
	stages[1] = stage("Plan", "e2", types.StageExecutionStatusInProgress,
		action("terraform-plan", types.ActionExecutionStatusInProgress, ""),
		action("Approve", types.ActionExecutionStatusFailed, ""))
	if got := status(&pipelineStatus{latest: &running, stages: stages}); got != "InProgress at Plan › terraform-plan" {
		t.Errorf("running status = %q", got)
	}
	// An older execution's failed stage is not mistaken for the current one.
	failed := types.PipelineExecutionSummary{PipelineExecutionId: aws.String("e1"), Status: types.PipelineExecutionStatusFailed}
	if got := status(&pipelineStatus{latest: &failed, stages: stages}); got != "Failed at Apply › terraform-apply" {
		t.Errorf("failed status = %q", got)
	}

	if got := status(&pipelineStatus{}); got != "no executions" {
		t.Errorf("no executions status = %q", got)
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

func TestMergeAccountItems(t *testing.T) {
	accounts := []*account{{profile: "dev"}, {profile: "stg"}, {profile: "prod"}}
	results := [][]ui.Item{{{Name: "dev/a"}, {Name: "dev/b"}}, nil, nil}
	loginErr := errors.New("operation error CodePipeline: ListPipelines, get identity: get credentials: failed to refresh cached credentials")
	otherErr := errors.New("AccessDeniedException: not authorized\nmore detail")

	items, err := mergeAccountItems(accounts, results, []error{nil, loginErr, otherErr})
	if len(items) != 2 || items[0].Name != "dev/a" {
		t.Errorf("items = %v, want dev's two pipelines", items)
	}
	var pe *ui.PartialError
	if !errors.As(err, &pe) {
		t.Fatalf("err = %v, want *ui.PartialError", err)
	}
	if want := "skipped stg (not logged in), prod (AccessDeniedException: not authorized)"; err.Error() != want {
		t.Errorf("err = %q, want %q", err.Error(), want)
	}

	if _, err := mergeAccountItems(accounts, results, []error{nil, nil, nil}); err != nil {
		t.Errorf("all ok: err = %v", err)
	}

	_, err = mergeAccountItems(accounts, make([][]ui.Item, 3), []error{loginErr, loginErr, loginErr})
	if err == nil || errors.As(err, &pe) {
		t.Errorf("all failed: err = %v, want a plain error", err)
	}
}
