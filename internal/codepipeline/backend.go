package codepipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/codepipeline/types"
	"github.com/charmbracelet/lipgloss"

	"github.com/takaishi/aws-tui/internal/ui"
)

func pipelinesScreen(c *Client, region string) *ui.Screen {
	return &ui.Screen{
		Title:   fmt.Sprintf("AWS CodePipeline (%s)", region),
		Noun:    "pipelines",
		Refresh: c.listRefresh(),
		List: func(ctx context.Context) ([]ui.Item, error) {
			return pipelineItems(ctx, c, "")
		},
	}
}

// multiPipelinesScreen lists the pipelines of several accounts as one
// table. Rows are named <profile>/<pipeline>, so the filter matches the
// profile too and same-named pipelines of different accounts stay
// distinct. An account whose pipelines cannot be listed (e.g. expired SSO
// session) shows one error row instead of failing the whole list.
func multiPipelinesScreen(accounts []*account) *ui.Screen {
	labels := make([]string, len(accounts))
	for i, a := range accounts {
		labels[i] = a.profile
	}
	return &ui.Screen{
		Title:   fmt.Sprintf("AWS CodePipeline (%s)", strings.Join(labels, ", ")),
		Noun:    "pipelines",
		Refresh: accounts[0].client.listRefresh(),
		List: func(ctx context.Context) ([]ui.Item, error) {
			results := make([][]ui.Item, len(accounts))
			errs := make([]error, len(accounts))
			var wg sync.WaitGroup
			for i, a := range accounts {
				wg.Add(1)
				go func() {
					defer wg.Done()
					results[i], errs[i] = pipelineItems(ctx, a.client, a.profile+"/")
				}()
			}
			wg.Wait()
			return mergeAccountItems(accounts, results, errs)
		},
	}
}

// accountErrorSummary shortens an account's list error for the status
// line. The SDK wraps a failure to get credentials (an expired or missing
// SSO login, typically) in "get identity: ..."; that becomes "not logged
// in". Other errors keep their first line.
func accountErrorSummary(err error) string {
	if strings.Contains(err.Error(), "get identity:") {
		return "not logged in"
	}
	return firstLine(err.Error())
}

// mergeAccountItems joins the accounts' pipeline lists. Accounts that
// failed (e.g. not logged in to their SSO session) are left out and named
// in a ui.PartialError; if every account failed, that is a plain error.
func mergeAccountItems(accounts []*account, results [][]ui.Item, errs []error) ([]ui.Item, error) {
	var items []ui.Item
	var failed []string
	for i, a := range accounts {
		if errs[i] != nil {
			failed = append(failed, fmt.Sprintf("%s (%s)", a.profile, accountErrorSummary(errs[i])))
			continue
		}
		items = append(items, results[i]...)
	}
	if len(failed) == 0 {
		return items, nil
	}
	err := fmt.Errorf("skipped %s", strings.Join(failed, ", "))
	if len(failed) == len(accounts) {
		return nil, err
	}
	return items, &ui.PartialError{Err: err}
}

// pipelineItems lists one account's pipelines with their latest
// execution. Row names are prefix + pipeline name.
func pipelineItems(ctx context.Context, c *Client, prefix string) ([]ui.Item, error) {
	pipelines, err := c.ListPipelines(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(pipelines))
	for i, p := range pipelines {
		names[i] = aws.ToString(p.Name)
	}
	statuses := make(map[string]*pipelineStatus, len(names))
	for _, name := range names {
		statuses[name] = &pipelineStatus{}
	}
	// Each goroutine writes only its own pre-allocated status.
	forEachPipeline(names, func(name string) {
		statuses[name].load(ctx, c, name)
	})
	now := time.Now()
	items := make([]ui.Item, 0, len(pipelines))
	for _, name := range names {
		icon, cells := statuses[name].summary(now)
		label := prefix + name
		items = append(items, ui.Item{
			Name:   label,
			Prefix: icon + " ",
			Cells:  cells,
			// Opening a pipeline costs two API calls and auto-
			// refreshes; only do that on enter/→.
			NoPreview: true,
			Child: func() *ui.Screen {
				return pipelineScreen(c, label, name)
			},
		})
	}
	return items, nil
}

// pipelineStatus is what the pipeline list shows for one pipeline: its
// latest execution and, while that execution is unfinished or after it
// failed, the stage it is at.
type pipelineStatus struct {
	latest *types.PipelineExecutionSummary
	// stages is only fetched when the stage matters (see needsStage).
	stages []types.StageState
	err    error
}

func (p *pipelineStatus) load(ctx context.Context, c *Client, name string) {
	execs, err := c.ListPipelineExecutions(ctx, name, 1)
	if err != nil {
		p.err = err
		return
	}
	if len(execs) == 0 {
		return
	}
	p.latest = &execs[0]
	if needsStage(p.latest.Status) {
		// The stage is extra detail; show the row without it on error.
		p.stages, _ = c.GetPipelineState(ctx, name)
	}
}

// needsStage reports whether the current stage is worth fetching for an
// execution in this status. A succeeded execution ran every stage.
func needsStage(s types.PipelineExecutionStatus) bool {
	switch s {
	case types.PipelineExecutionStatusInProgress, types.PipelineExecutionStatusStopping,
		types.PipelineExecutionStatusStopped, types.PipelineExecutionStatusFailed:
		return true
	}
	return false
}

// summary returns the row's status icon and table cells: status (with
// the current stage and action while unfinished or after a failure, e.g.
// "InProgress at Plan › terraform-plan"), start time, and source
// revision. An execution waiting on a manual approval shows ⏳ and
// "Waiting for approval at <stage> › <action>".
func (p *pipelineStatus) summary(now time.Time) (icon string, cells []string) {
	switch {
	case p.err != nil:
		return statusIcon("unknown"), []string{"status unavailable: " + p.err.Error()}
	case p.latest == nil:
		return statusIcon("not run"), []string{"no executions"}
	}
	e := *p.latest
	icon = statusIcon(string(e.Status))
	status := string(e.Status)
	if pos := currentPosition(p.stages, aws.ToString(e.PipelineExecutionId)); pos.stage != "" {
		if pos.approval {
			icon, status = waitStyle.Render("⏳"), "Waiting for approval"
		}
		status += " at " + pos.stage
		if len(pos.actions) > 0 {
			status += " › " + strings.Join(pos.actions, ", ")
		}
	}
	return icon, executionCells(status, e, now)
}

// executionCells are the table cells of an execution row: status, start
// time, and source revision (empty cells keep the columns aligned).
func executionCells(status string, e types.PipelineExecutionSummary, now time.Time) []string {
	started := ""
	if e.StartTime != nil {
		started = relativeTime(*e.StartTime, now)
	}
	return []string{status, started, sourceRevision(e.SourceRevisions)}
}

// position is where an execution is in the pipeline.
type position struct {
	stage string
	// actions are the stage's actions that are running, failed, or
	// waiting for approval (parallel actions can be several).
	actions  []string
	approval bool
}

// currentPosition finds where the given execution is in the pipeline
// state: the stage it is running, waiting, failed, or stopped in, and the
// actions there that need attention.
func currentPosition(stages []types.StageState, executionID string) position {
	if executionID == "" {
		return position{}
	}
	for _, st := range stages {
		le := st.LatestExecution
		if le == nil || aws.ToString(le.PipelineExecutionId) != executionID {
			continue
		}
		if le.Status == types.StageExecutionStatusSucceeded || le.Status == types.StageExecutionStatusSkipped {
			continue
		}
		pos := position{stage: aws.ToString(st.StageName)}
		// Action states don't say which execution they belong to; actions
		// not yet reached in this run still show their previous result.
		// So only pick actions whose status matches the stage's: running
		// ones in a running stage, failed ones in a failed stage.
		want := types.ActionExecutionStatusInProgress
		if le.Status == types.StageExecutionStatusFailed {
			want = types.ActionExecutionStatusFailed
		}
		for _, as := range st.ActionStates {
			ae := as.LatestExecution
			if ae == nil || ae.Status != want {
				continue
			}
			pos.approval = pos.approval || isPendingApproval(as)
			pos.actions = append(pos.actions, aws.ToString(as.ActionName))
		}
		return pos
	}
	return position{}
}

func executionMeta(e types.PipelineExecutionSummary, now time.Time) string {
	parts := []string{string(e.Status)}
	if e.StartTime != nil {
		parts = append(parts, relativeTime(*e.StartTime, now))
	}
	if rev := sourceRevision(e.SourceRevisions); rev != "" {
		parts = append(parts, rev)
	}
	return strings.Join(parts, " · ")
}

// pipelineScreen shows the pipeline the way the console does: its latest
// execution, then every stage with its actions as a top-to-bottom flow.
// Pending approvals can be answered from the action's detail.
func pipelineScreen(c *Client, title, pipeline string) *ui.Screen {
	return &ui.Screen{
		Title:   title,
		Noun:    "rows",
		Refresh: c.refresh,
		List: func(ctx context.Context) ([]ui.Item, error) {
			stages, err := c.GetPipelineState(ctx, pipeline)
			if err != nil {
				return nil, err
			}
			latest, err := c.ListPipelineExecutions(ctx, pipeline, 1)
			if err != nil {
				return nil, err
			}
			now := time.Now()
			var items []ui.Item
			latestID := ""
			if len(latest) > 0 {
				e := latest[0]
				latestID = aws.ToString(e.PipelineExecutionId)
				items = append(items, executionSummaryItem(c, pipeline, e, "Latest execution", now))
			}
			items = append(items, ui.Item{
				Name:   "Execution history",
				Prefix: dimStyle.Render("☰") + " ",
				// Opening it lists 50 executions; only do that on request.
				NoPreview: true,
				Child: func() *ui.Screen {
					return executionsScreen(c, pipeline)
				},
			})
			for _, st := range stages {
				items = append(items, currentStageItems(c, pipeline, st, latestID, now)...)
			}
			return items, nil
		},
	}
}

func executionSummaryItem(c *Client, pipeline string, e types.PipelineExecutionSummary, name string, now time.Time) ui.Item {
	id := aws.ToString(e.PipelineExecutionId)
	return ui.Item{
		Name:       name,
		Prefix:     statusIcon(string(e.Status)) + " ",
		Meta:       executionMeta(e, now),
		CopyValue:  id,
		Fields:     executionFields(e),
		ValueLabel: "Revisions",
		Value: func(ctx context.Context) (string, error) {
			pe, err := c.GetPipelineExecution(ctx, pipeline, id)
			if err != nil {
				return "", err
			}
			return formatExecution(pe), nil
		},
	}
}

// currentStageItems renders one stage of the current pipeline state: a
// stage row followed by its actions as tree rows.
func currentStageItems(c *Client, pipeline string, st types.StageState, latestID string, now time.Time) []ui.Item {
	stage := aws.ToString(st.StageName)
	status := "not run"
	execID := ""
	if st.LatestExecution != nil {
		status = string(st.LatestExecution.Status)
		execID = aws.ToString(st.LatestExecution.PipelineExecutionId)
	}
	var notes []string
	if execID != "" && latestID != "" && execID != latestID {
		notes = append(notes, "previous execution "+shortID(execID))
	}
	pending := false
	for _, as := range st.ActionStates {
		pending = pending || isPendingApproval(as)
	}
	if pending {
		notes = append(notes, "⏳ approval pending")
	}
	fields := []ui.Field{
		{Label: "Stage", Value: stage},
		{Label: "Status", Value: status},
	}
	if execID != "" {
		fields = append(fields, ui.Field{Label: "Execution ID", Value: execID})
	}
	if t := st.InboundTransitionState; t != nil && !t.Enabled {
		notes = append(notes, "transition disabled")
		reason := aws.ToString(t.DisabledReason)
		if by := aws.ToString(t.LastChangedBy); by != "" {
			reason = strings.TrimSpace(reason + " (by " + by + ")")
		}
		fields = append(fields, ui.Field{Label: "Inbound Transition", Value: "disabled: " + reason})
	}

	actions := make([]ui.Item, 0, len(st.ActionStates))
	for _, as := range st.ActionStates {
		actions = append(actions, actionItem(c, pipeline, stage, as, now))
	}
	return stageWithActions(stage, status, notes, fields, actions)
}

// stageWithActions lays out a stage row and its action rows as a tree:
//
//	✓ Build        (Succeeded)
//	  ├ ✓ Plan     (Succeeded · 3 minutes ago)
//	  └ ⏳ Approve (waiting for approval)
//
// Action items carry their status icon in Prefix; the tree branch is
// prepended here.
func stageWithActions(stage, status string, notes []string, fields []ui.Field, actions []ui.Item) []ui.Item {
	meta := strings.Join(append([]string{status}, notes...), " · ")
	var summary strings.Builder
	for _, a := range actions {
		fmt.Fprintf(&summary, "%s  (%s)\n", a.Name, a.Meta)
	}
	stageItem := ui.Item{
		Name:       stage,
		Prefix:     statusIcon(status) + " ",
		Meta:       meta,
		Fields:     fields,
		ValueLabel: "Actions",
		Value: func(ctx context.Context) (string, error) {
			if summary.Len() == 0 {
				return "(no actions)", nil
			}
			return strings.TrimRight(summary.String(), "\n"), nil
		},
	}
	items := []ui.Item{stageItem}
	for i, a := range actions {
		branch := "├"
		if i == len(actions)-1 {
			branch = "└"
		}
		a.Prefix = dimStyle.Render("  "+branch+" ") + a.Prefix
		items = append(items, a)
	}
	return items
}

func actionItem(c *Client, pipeline, stage string, as types.ActionState, now time.Time) ui.Item {
	name := aws.ToString(as.ActionName)
	status := "not run"
	if e := as.LatestExecution; e != nil {
		status = string(e.Status)
	}
	icon := statusIcon(status)
	if isPendingApproval(as) {
		icon = waitStyle.Render("⏳")
	}
	item := ui.Item{
		Name:       name,
		Prefix:     icon + " ",
		Meta:       actionMeta(as, now),
		Fields:     actionFields(as),
		ValueLabel: "Details",
		Value: func(ctx context.Context) (string, error) {
			return formatAction(as), nil
		},
	}
	if e := as.LatestExecution; e != nil && e.ExternalExecutionUrl != nil {
		item.CopyValue = aws.ToString(e.ExternalExecutionUrl)
	}
	if isPendingApproval(as) {
		token := aws.ToString(as.LatestExecution.Token)
		respond := func(status types.ApprovalStatus, verb string) func(context.Context, string) (string, error) {
			return func(ctx context.Context, comment string) (string, error) {
				if comment == "" {
					comment = verb + " via aws-tui"
				}
				if err := c.PutApprovalResult(ctx, pipeline, stage, name, token, status, comment); err != nil {
					return "", err
				}
				return fmt.Sprintf("%s %s/%s", verb, stage, name), nil
			}
		}
		item.Actions = []ui.Action{
			{Key: "a", Label: "approve", Prompt: "comment (optional)", Run: respond(types.ApprovalStatusApproved, "Approved")},
			{Key: "x", Label: "reject", Prompt: "comment (optional)", Run: respond(types.ApprovalStatusRejected, "Rejected")},
		}
	}
	return item
}

// isPendingApproval reports whether the action is a manual approval waiting
// for a response. Only approval actions carry a token.
func isPendingApproval(as types.ActionState) bool {
	e := as.LatestExecution
	return e != nil && e.Status == types.ActionExecutionStatusInProgress && aws.ToString(e.Token) != ""
}

func actionMeta(as types.ActionState, now time.Time) string {
	e := as.LatestExecution
	if e == nil {
		return "not run"
	}
	parts := []string{string(e.Status)}
	if isPendingApproval(as) {
		parts[0] = "waiting for approval"
	}
	if e.LastStatusChange != nil {
		parts = append(parts, relativeTime(*e.LastStatusChange, now))
	}
	if r := as.CurrentRevision; r != nil && aws.ToString(r.RevisionId) != "" {
		parts = append(parts, shortID(aws.ToString(r.RevisionId)))
	}
	if s := firstLine(aws.ToString(e.Summary)); s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, " · ")
}

func actionFields(as types.ActionState) []ui.Field {
	fields := []ui.Field{{Label: "Action", Value: aws.ToString(as.ActionName)}}
	e := as.LatestExecution
	if e == nil {
		return append(fields, ui.Field{Label: "Status", Value: "not run"})
	}
	status := string(e.Status)
	if isPendingApproval(as) {
		status += " (waiting for approval)"
	}
	fields = append(fields, ui.Field{Label: "Status", Value: status})
	if e.LastStatusChange != nil {
		fields = append(fields, ui.Field{Label: "Last Change", Value: fmtTime(e.LastStatusChange)})
	}
	if by := aws.ToString(e.LastUpdatedBy); by != "" {
		fields = append(fields, ui.Field{Label: "Updated By", Value: by})
	}
	if e.PercentComplete != nil {
		fields = append(fields, ui.Field{Label: "Progress", Value: fmt.Sprintf("%d%%", *e.PercentComplete)})
	}
	if s := aws.ToString(e.Summary); s != "" {
		fields = append(fields, ui.Field{Label: "Summary", Value: s})
	}
	if u := aws.ToString(e.ExternalExecutionUrl); u != "" {
		fields = append(fields, ui.Field{Label: "URL", Value: u})
	}
	if ed := e.ErrorDetails; ed != nil {
		fields = append(fields, ui.Field{Label: "Error", Value: strings.TrimSpace(aws.ToString(ed.Code) + " " + aws.ToString(ed.Message))})
	}
	return fields
}

func formatAction(as types.ActionState) string {
	var b strings.Builder
	if e := as.LatestExecution; e != nil {
		if id := aws.ToString(e.ActionExecutionId); id != "" {
			fmt.Fprintf(&b, "Action Execution ID:   %s\n", id)
		}
		if id := aws.ToString(e.ExternalExecutionId); id != "" {
			fmt.Fprintf(&b, "External Execution ID: %s\n", id)
		}
		if arn := aws.ToString(e.LogStreamARN); arn != "" {
			fmt.Fprintf(&b, "Log Stream:            %s\n", arn)
		}
	}
	if r := as.CurrentRevision; r != nil {
		fmt.Fprintf(&b, "Current Revision:      %s\n", aws.ToString(r.RevisionId))
		if r.Created != nil {
			fmt.Fprintf(&b, "Revision Created:      %s\n", fmtTime(r.Created))
		}
	}
	if u := aws.ToString(as.EntityUrl); u != "" {
		fmt.Fprintf(&b, "Entity URL:            %s\n", u)
	}
	if u := aws.ToString(as.RevisionUrl); u != "" {
		fmt.Fprintf(&b, "Revision URL:          %s\n", u)
	}
	if b.Len() == 0 {
		return "(no details)"
	}
	return strings.TrimRight(b.String(), "\n")
}

func executionsScreen(c *Client, pipeline string) *ui.Screen {
	return &ui.Screen{
		Title:   "Executions",
		Noun:    "executions",
		Refresh: c.listRefresh(),
		List: func(ctx context.Context) ([]ui.Item, error) {
			execs, err := c.ListPipelineExecutions(ctx, pipeline, 50)
			if err != nil {
				return nil, err
			}
			now := time.Now()
			items := make([]ui.Item, 0, len(execs))
			for _, e := range execs {
				id := aws.ToString(e.PipelineExecutionId)
				trigger := ""
				if t := e.Trigger; t != nil {
					trigger = string(t.TriggerType)
				}
				cells := executionCells(string(e.Status), e, now)
				cells = append(cells[:2], trigger, cells[2])
				items = append(items, ui.Item{
					Name:      id,
					Prefix:    statusIcon(string(e.Status)) + " ",
					Cells:     cells,
					CopyValue: id,
					Child: func() *ui.Screen {
						return executionScreen(c, pipeline, e)
					},
				})
			}
			return items, nil
		},
	}
}

// executionScreen shows one past execution as the same stage/action flow
// as the pipeline screen, built from that execution's action executions.
// Stage and action order come from the pipeline's current structure.
func executionScreen(c *Client, pipeline string, e types.PipelineExecutionSummary) *ui.Screen {
	id := aws.ToString(e.PipelineExecutionId)
	// Finished executions don't change; only follow running ones.
	var refresh time.Duration
	if e.Status == types.PipelineExecutionStatusInProgress || e.Status == types.PipelineExecutionStatusStopping {
		refresh = c.refresh
	}
	return &ui.Screen{
		Title:   "Execution " + shortID(id),
		Noun:    "rows",
		Refresh: refresh,
		List: func(ctx context.Context) ([]ui.Item, error) {
			stages, err := c.GetPipelineState(ctx, pipeline)
			if err != nil {
				return nil, err
			}
			details, err := c.ListActionExecutions(ctx, pipeline, id)
			if err != nil {
				return nil, err
			}
			now := time.Now()
			items := []ui.Item{executionSummaryItem(c, pipeline, e, "Execution "+shortID(id), now)}
			for _, fs := range buildExecutionFlow(stages, details) {
				actions := make([]ui.Item, 0, len(fs.actions))
				for _, fa := range fs.actions {
					actions = append(actions, actionExecutionItem(fa.name, fa.detail, now))
				}
				fields := []ui.Field{
					{Label: "Stage", Value: fs.name},
					{Label: "Status", Value: fs.status},
				}
				items = append(items, stageWithActions(fs.name, fs.status, nil, fields, actions)...)
			}
			return items, nil
		},
	}
}

type flowAction struct {
	name   string
	detail *types.ActionExecutionDetail // nil when the action did not run
}

type flowStage struct {
	name    string
	status  string
	actions []flowAction
}

// buildExecutionFlow arranges one execution's action executions into
// stages, in pipeline order. Retried actions keep their latest attempt.
// Stages/actions no longer in the pipeline are appended at the end.
func buildExecutionFlow(stages []types.StageState, details []types.ActionExecutionDetail) []flowStage {
	type key struct{ stage, action string }
	latest := map[key]*types.ActionExecutionDetail{}
	var extra []key
	for i := range details {
		d := &details[i]
		k := key{aws.ToString(d.StageName), aws.ToString(d.ActionName)}
		prev, ok := latest[k]
		if !ok {
			extra = append(extra, k)
		}
		if !ok || aws.ToTime(d.StartTime).After(aws.ToTime(prev.StartTime)) {
			latest[k] = d
		}
	}

	var flow []flowStage
	index := map[string]int{}
	seen := map[key]bool{}
	for _, st := range stages {
		name := aws.ToString(st.StageName)
		fs := flowStage{name: name}
		for _, as := range st.ActionStates {
			k := key{name, aws.ToString(as.ActionName)}
			seen[k] = true
			fs.actions = append(fs.actions, flowAction{name: k.action, detail: latest[k]})
		}
		index[name] = len(flow)
		flow = append(flow, fs)
	}
	sort.SliceStable(extra, func(i, j int) bool {
		return aws.ToTime(latest[extra[i]].StartTime).Before(aws.ToTime(latest[extra[j]].StartTime))
	})
	for _, k := range extra {
		if seen[k] {
			continue
		}
		i, ok := index[k.stage]
		if !ok {
			i = len(flow)
			index[k.stage] = i
			flow = append(flow, flowStage{name: k.stage})
		}
		flow[i].actions = append(flow[i].actions, flowAction{name: k.action, detail: latest[k]})
	}
	for i := range flow {
		flow[i].status = stageStatus(flow[i].actions)
	}
	return flow
}

// stageStatus derives a stage's result in one execution from its actions.
func stageStatus(actions []flowAction) string {
	ran, failed, running, abandoned, succeeded := false, false, false, false, true
	for _, a := range actions {
		if a.detail == nil {
			succeeded = false
			continue
		}
		ran = true
		switch a.detail.Status {
		case types.ActionExecutionStatusFailed:
			failed = true
		case types.ActionExecutionStatusInProgress:
			running = true
		case types.ActionExecutionStatusAbandoned:
			abandoned = true
		}
		if a.detail.Status != types.ActionExecutionStatusSucceeded {
			succeeded = false
		}
	}
	switch {
	case !ran:
		return "not run"
	case failed:
		return "Failed"
	case running:
		return "InProgress"
	case abandoned:
		return "Abandoned"
	case succeeded:
		return "Succeeded"
	default:
		return "InProgress"
	}
}

func actionExecutionItem(name string, d *types.ActionExecutionDetail, now time.Time) ui.Item {
	if d == nil {
		return ui.Item{
			Name:   name,
			Prefix: statusIcon("not run") + " ",
			Meta:   "not run",
			Fields: []ui.Field{{Label: "Action", Value: name}, {Label: "Status", Value: "not run"}},
		}
	}
	parts := []string{string(d.Status)}
	if dur := duration(d.StartTime, d.LastUpdateTime); dur != "" {
		parts = append(parts, dur)
	}
	if d.StartTime != nil {
		parts = append(parts, relativeTime(*d.StartTime, now))
	}
	var result *types.ActionExecutionResult
	if d.Output != nil {
		result = d.Output.ExecutionResult
	}
	if result != nil {
		if s := firstLine(aws.ToString(result.ExternalExecutionSummary)); s != "" {
			parts = append(parts, s)
		}
	}

	fields := []ui.Field{
		{Label: "Action", Value: name},
		{Label: "Status", Value: string(d.Status)},
	}
	if in := d.Input; in != nil && in.ActionTypeId != nil {
		t := in.ActionTypeId
		fields = append(fields, ui.Field{Label: "Type", Value: fmt.Sprintf("%s / %s", t.Category, aws.ToString(t.Provider))})
	}
	if d.StartTime != nil {
		fields = append(fields, ui.Field{Label: "Started", Value: fmtTime(d.StartTime)})
	}
	if dur := duration(d.StartTime, d.LastUpdateTime); dur != "" {
		fields = append(fields, ui.Field{Label: "Duration", Value: dur})
	}
	if by := aws.ToString(d.UpdatedBy); by != "" {
		fields = append(fields, ui.Field{Label: "Updated By", Value: by})
	}
	item := ui.Item{
		Name:       name,
		Prefix:     statusIcon(string(d.Status)) + " ",
		Meta:       strings.Join(parts, " · "),
		ValueLabel: "Details",
		Value: func(ctx context.Context) (string, error) {
			return formatActionExecution(d), nil
		},
	}
	if result != nil {
		if s := aws.ToString(result.ExternalExecutionSummary); s != "" {
			fields = append(fields, ui.Field{Label: "Summary", Value: firstLine(s)})
		}
		if u := aws.ToString(result.ExternalExecutionUrl); u != "" {
			fields = append(fields, ui.Field{Label: "URL", Value: u})
			item.CopyValue = u
		}
		if ed := result.ErrorDetails; ed != nil {
			fields = append(fields, ui.Field{Label: "Error", Value: strings.TrimSpace(aws.ToString(ed.Code) + " " + aws.ToString(ed.Message))})
		}
	}
	item.Fields = fields
	return item
}

func formatActionExecution(d *types.ActionExecutionDetail) string {
	var b strings.Builder
	if out := d.Output; out != nil {
		if r := out.ExecutionResult; r != nil {
			if s := strings.TrimSpace(aws.ToString(r.ExternalExecutionSummary)); s != "" {
				fmt.Fprintf(&b, "Summary:\n  %s\n", strings.ReplaceAll(s, "\n", "\n  "))
			}
			if id := aws.ToString(r.ExternalExecutionId); id != "" {
				fmt.Fprintf(&b, "External Execution ID: %s\n", id)
			}
			if arn := aws.ToString(r.LogStreamARN); arn != "" {
				fmt.Fprintf(&b, "Log Stream: %s\n", arn)
			}
		}
		writeMap(&b, "Output Variables", out.OutputVariables)
	}
	if in := d.Input; in != nil {
		cfg := in.ResolvedConfiguration
		if len(cfg) == 0 {
			cfg = in.Configuration
		}
		writeMap(&b, "Configuration", cfg)
	}
	if b.Len() == 0 {
		return "(no details)"
	}
	return strings.TrimRight(b.String(), "\n")
}

func writeMap(b *strings.Builder, title string, m map[string]string) {
	if len(m) == 0 {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprintf(b, "%s:\n", title)
	for _, k := range keys {
		fmt.Fprintf(b, "  %s=%s\n", k, m[k])
	}
}

func executionFields(e types.PipelineExecutionSummary) []ui.Field {
	fields := []ui.Field{
		{Label: "Execution ID", Value: aws.ToString(e.PipelineExecutionId)},
		{Label: "Status", Value: string(e.Status)},
		{Label: "Started", Value: fmtTime(e.StartTime)},
		{Label: "Last Update", Value: fmtTime(e.LastUpdateTime)},
	}
	if dur := duration(e.StartTime, e.LastUpdateTime); dur != "" {
		fields = append(fields, ui.Field{Label: "Duration", Value: dur})
	}
	if t := e.Trigger; t != nil {
		trig := string(t.TriggerType)
		if d := aws.ToString(t.TriggerDetail); d != "" {
			trig += " (" + d + ")"
		}
		fields = append(fields, ui.Field{Label: "Trigger", Value: trig})
	}
	if s := aws.ToString(e.StatusSummary); s != "" {
		fields = append(fields, ui.Field{Label: "Status Summary", Value: s})
	}
	return fields
}

func formatExecution(pe *types.PipelineExecution) string {
	var b strings.Builder
	for _, r := range pe.ArtifactRevisions {
		fmt.Fprintf(&b, "[%s]\n", aws.ToString(r.Name))
		fmt.Fprintf(&b, "  Revision: %s\n", aws.ToString(r.RevisionId))
		if s := revisionMessage(aws.ToString(r.RevisionSummary)); s != "" {
			fmt.Fprintf(&b, "  Summary:  %s\n", s)
		}
		if u := aws.ToString(r.RevisionUrl); u != "" {
			fmt.Fprintf(&b, "  URL:      %s\n", u)
		}
	}
	if len(pe.Variables) > 0 {
		b.WriteString("\nVariables:\n")
		for _, v := range pe.Variables {
			fmt.Fprintf(&b, "  %s=%s\n", aws.ToString(v.Name), aws.ToString(v.ResolvedValue))
		}
	}
	if b.Len() == 0 {
		return "(no revisions)"
	}
	return strings.TrimRight(b.String(), "\n")
}

var (
	okStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	failStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	runStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	waitStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	dimStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
)

// statusGlyph maps a pipeline, stage or action status to an icon and its
// color.
func statusGlyph(status string) (string, lipgloss.Style) {
	switch status {
	case "Succeeded":
		return "✓", okStyle
	case "Failed":
		return "✗", failStyle
	case "InProgress", "Stopping":
		return "⋯", runStyle
	case "Stopped":
		return "■", dimStyle
	case "Superseded", "Cancelled", "Abandoned", "Skipped":
		return "⊝", dimStyle
	case "not run":
		return "·", dimStyle
	default:
		return "?", dimStyle
	}
}

func statusIcon(status string) string {
	g, st := statusGlyph(status)
	return st.Render(g)
}

// sourceRevision renders the first source revision as
// "<action> <short id>: <commit message first line>".
func sourceRevision(revs []types.SourceRevision) string {
	if len(revs) == 0 {
		return ""
	}
	r := revs[0]
	s := aws.ToString(r.ActionName)
	if id := aws.ToString(r.RevisionId); id != "" {
		s += " " + shortID(id)
	}
	if msg := revisionMessage(aws.ToString(r.RevisionSummary)); msg != "" {
		s += ": " + msg
	}
	return strings.TrimSpace(s)
}

// revisionMessage extracts a one-line commit message from a revision
// summary. CodeStar connections (GitHub etc.) report it as JSON with a
// CommitMessage field; other sources use the plain message.
func revisionMessage(summary string) string {
	summary = strings.TrimSpace(summary)
	var v struct{ CommitMessage string }
	if strings.HasPrefix(summary, "{") && json.Unmarshal([]byte(summary), &v) == nil && v.CommitMessage != "" {
		summary = strings.TrimSpace(v.CommitMessage)
	}
	return firstLine(summary)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func duration(start, end *time.Time) string {
	if start == nil || end == nil {
		return ""
	}
	return end.Sub(*start).Round(time.Second).String()
}

func relativeTime(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	default:
		return plural(int(d/(24*time.Hour)), "day") + " ago"
	}
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

func fmtTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04:05")
}
