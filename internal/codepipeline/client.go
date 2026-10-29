package codepipeline

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscp "github.com/aws/aws-sdk-go-v2/service/codepipeline"
	"github.com/aws/aws-sdk-go-v2/service/codepipeline/types"
)

type Client struct {
	client *awscp.Client
	// refresh is the auto-refresh interval of the pipeline and execution
	// flow screens; 0 disables auto-refresh.
	refresh time.Duration
}

func NewClient(cfg aws.Config, refresh time.Duration) *Client {
	return &Client{client: awscp.NewFromConfig(cfg), refresh: refresh}
}

// listRefresh is the auto-refresh interval of list screens (pipelines,
// execution history). They are refreshed less often than flow screens:
// the pipeline list costs one API call per pipeline.
func (c *Client) listRefresh() time.Duration {
	return 3 * c.refresh
}

func (c *Client) ListPipelines(ctx context.Context) ([]types.PipelineSummary, error) {
	var pipelines []types.PipelineSummary
	paginator := awscp.NewListPipelinesPaginator(c.client, &awscp.ListPipelinesInput{})
	for paginator.HasMorePages() {
		out, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		pipelines = append(pipelines, out.Pipelines...)
	}
	sort.Slice(pipelines, func(i, j int) bool {
		return aws.ToString(pipelines[i].Name) < aws.ToString(pipelines[j].Name)
	})
	return pipelines, nil
}

// GetPipelineState returns the current state of each stage, in pipeline
// order.
func (c *Client) GetPipelineState(ctx context.Context, pipeline string) ([]types.StageState, error) {
	out, err := c.client.GetPipelineState(ctx, &awscp.GetPipelineStateInput{
		Name: aws.String(pipeline),
	})
	if err != nil {
		return nil, err
	}
	return out.StageStates, nil
}

// ListPipelineExecutions returns up to max of the most recent executions,
// newest first.
func (c *Client) ListPipelineExecutions(ctx context.Context, pipeline string, max int32) ([]types.PipelineExecutionSummary, error) {
	out, err := c.client.ListPipelineExecutions(ctx, &awscp.ListPipelineExecutionsInput{
		PipelineName: aws.String(pipeline),
		MaxResults:   aws.Int32(max),
	})
	if err != nil {
		return nil, err
	}
	return out.PipelineExecutionSummaries, nil
}

func (c *Client) GetPipelineExecution(ctx context.Context, pipeline, executionID string) (*types.PipelineExecution, error) {
	out, err := c.client.GetPipelineExecution(ctx, &awscp.GetPipelineExecutionInput{
		PipelineName:        aws.String(pipeline),
		PipelineExecutionId: aws.String(executionID),
	})
	if err != nil {
		return nil, err
	}
	return out.PipelineExecution, nil
}

// ListActionExecutions returns every action execution of one pipeline
// execution, retries included.
func (c *Client) ListActionExecutions(ctx context.Context, pipeline, executionID string) ([]types.ActionExecutionDetail, error) {
	var details []types.ActionExecutionDetail
	paginator := awscp.NewListActionExecutionsPaginator(c.client, &awscp.ListActionExecutionsInput{
		PipelineName: aws.String(pipeline),
		Filter: &types.ActionExecutionFilter{
			PipelineExecutionId: aws.String(executionID),
		},
	})
	for paginator.HasMorePages() {
		out, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		details = append(details, out.ActionExecutionDetails...)
	}
	return details, nil
}

// PutApprovalResult responds to a pending manual approval action.
func (c *Client) PutApprovalResult(ctx context.Context, pipeline, stage, action, token string, status types.ApprovalStatus, summary string) error {
	_, err := c.client.PutApprovalResult(ctx, &awscp.PutApprovalResultInput{
		PipelineName: aws.String(pipeline),
		StageName:    aws.String(stage),
		ActionName:   aws.String(action),
		Token:        aws.String(token),
		Result: &types.ApprovalResult{
			Status:  status,
			Summary: aws.String(summary),
		},
	})
	return err
}

// recentExecutionsConcurrency bounds parallel ListPipelineExecutions calls
// when summarizing every pipeline, to stay clear of API throttling.
const recentExecutionsConcurrency = 8

// RecentExecutions fetches the latest n executions of each pipeline in
// parallel. A pipeline whose lookup failed maps to its error instead.
func (c *Client) RecentExecutions(ctx context.Context, pipelines []string, n int32) (map[string][]types.PipelineExecutionSummary, map[string]error) {
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		sem  = make(chan struct{}, recentExecutionsConcurrency)
		res  = make(map[string][]types.PipelineExecutionSummary, len(pipelines))
		errs = make(map[string]error)
	)
	for _, name := range pipelines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			execs, err := c.ListPipelineExecutions(ctx, name, n)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs[name] = err
				return
			}
			res[name] = execs
		}()
	}
	wg.Wait()
	return res, errs
}
