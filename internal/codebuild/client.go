package codebuild

import (
	"context"
	"fmt"
	"sort"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscwl "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	cwltypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	awscb "github.com/aws/aws-sdk-go-v2/service/codebuild"
	"github.com/aws/aws-sdk-go-v2/service/codebuild/types"
)

type Client struct {
	client *awscb.Client
	logs   *awscwl.Client
}

func NewClient(cfg aws.Config) *Client {
	return &Client{
		client: awscb.NewFromConfig(cfg),
		logs:   awscwl.NewFromConfig(cfg),
	}
}

func (c *Client) ListProjects(ctx context.Context) ([]types.Project, error) {
	var names []string
	paginator := awscb.NewListProjectsPaginator(c.client, &awscb.ListProjectsInput{})
	for paginator.HasMorePages() {
		out, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		names = append(names, out.Projects...)
	}
	var projects []types.Project
	// BatchGetProjects accepts at most 100 names per call.
	for _, batch := range chunk(names, 100) {
		out, err := c.client.BatchGetProjects(ctx, &awscb.BatchGetProjectsInput{Names: batch})
		if err != nil {
			return nil, err
		}
		projects = append(projects, out.Projects...)
	}
	sort.Slice(projects, func(i, j int) bool {
		return aws.ToString(projects[i].Name) < aws.ToString(projects[j].Name)
	})
	return projects, nil
}

// ListBuilds returns the project's most recent builds (up to 100), newest
// first.
func (c *Client) ListBuilds(ctx context.Context, project string) ([]types.Build, error) {
	out, err := c.client.ListBuildsForProject(ctx, &awscb.ListBuildsForProjectInput{
		ProjectName: aws.String(project),
		SortOrder:   types.SortOrderTypeDescending,
	})
	if err != nil {
		return nil, err
	}
	return c.batchGetBuilds(ctx, out.Ids)
}

func (c *Client) GetBuild(ctx context.Context, id string) (types.Build, error) {
	builds, err := c.batchGetBuilds(ctx, []string{id})
	if err != nil {
		return types.Build{}, err
	}
	if len(builds) == 0 {
		return types.Build{}, fmt.Errorf("build %s not found", id)
	}
	return builds[0], nil
}

func (c *Client) batchGetBuilds(ctx context.Context, ids []string) ([]types.Build, error) {
	var builds []types.Build
	for _, batch := range chunk(ids, 100) {
		out, err := c.client.BatchGetBuilds(ctx, &awscb.BatchGetBuildsInput{Ids: batch})
		if err != nil {
			return nil, err
		}
		builds = append(builds, out.Builds...)
	}
	// BatchGetBuilds does not preserve the requested order.
	sort.SliceStable(builds, func(i, j int) bool {
		return aws.ToInt64(builds[i].BuildNumber) > aws.ToInt64(builds[j].BuildNumber)
	})
	return builds, nil
}

// GetLogTail returns the last log events of a build's CloudWatch Logs
// stream, oldest first.
func (c *Client) GetLogTail(ctx context.Context, group, stream string) ([]cwltypes.OutputLogEvent, error) {
	out, err := c.logs.GetLogEvents(ctx, &awscwl.GetLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		Limit:         aws.Int32(1000),
		StartFromHead: aws.Bool(false),
	})
	if err != nil {
		return nil, err
	}
	return out.Events, nil
}

func chunk(items []string, size int) [][]string {
	var chunks [][]string
	for len(items) > 0 {
		n := size
		if len(items) < n {
			n = len(items)
		}
		chunks = append(chunks, items[:n])
		items = items[n:]
	}
	return chunks
}
