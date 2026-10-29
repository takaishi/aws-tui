package codebuild

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/codebuild/types"

	"github.com/takaishi/aws-tui/internal/ui"
)

func projectsScreen(c *Client, region string) *ui.Screen {
	return &ui.Screen{
		Title: fmt.Sprintf("AWS CodeBuild (%s)", region),
		Noun:  "projects",
		List: func(ctx context.Context) ([]ui.Item, error) {
			projects, err := c.ListProjects(ctx)
			if err != nil {
				return nil, err
			}
			items := make([]ui.Item, 0, len(projects))
			for _, p := range projects {
				name := aws.ToString(p.Name)
				meta := ""
				if p.Source != nil {
					meta = string(p.Source.Type)
				}
				if d := aws.ToString(p.Description); d != "" {
					meta = strings.TrimPrefix(meta+", "+truncateString(d, 50), ", ")
				}
				items = append(items, ui.Item{
					Name:      name,
					Meta:      meta,
					CopyValue: aws.ToString(p.Arn),
					Child: func() *ui.Screen {
						return projectScreen(c, name, name)
					},
				})
			}
			return items, nil
		},
	}
}

// projectScreen lists the project's recent builds, newest first.
func projectScreen(c *Client, title, project string) *ui.Screen {
	return &ui.Screen{
		Title: title,
		Noun:  "builds",
		List: func(ctx context.Context) ([]ui.Item, error) {
			builds, err := c.ListBuilds(ctx, project)
			if err != nil {
				return nil, err
			}
			items := make([]ui.Item, 0, len(builds))
			for _, b := range builds {
				id := aws.ToString(b.Id)
				name := fmt.Sprintf("#%d", aws.ToInt64(b.BuildNumber))
				items = append(items, ui.Item{
					Name:      name,
					Meta:      buildMeta(b),
					CopyValue: id,
					Child: func() *ui.Screen {
						return buildScreen(c, name, id)
					},
				})
			}
			return items, nil
		},
	}
}

func buildMeta(b types.Build) string {
	parts := []string{string(b.BuildStatus)}
	if b.BuildStatus == types.StatusTypeInProgress {
		if p := aws.ToString(b.CurrentPhase); p != "" {
			parts[0] += " (" + p + ")"
		}
	}
	if b.StartTime != nil {
		parts = append(parts, fmtTime(b.StartTime))
	}
	if d := buildDuration(b); d != "" {
		parts = append(parts, d)
	}
	if v := aws.ToString(b.SourceVersion); v != "" {
		parts = append(parts, truncateString(v, 40))
	}
	return strings.Join(parts, ", ")
}

// buildScreen shows one build: its detail and phases, its logs, and its
// environment variables. It refetches the build so a reload shows the
// progress of a running build.
func buildScreen(c *Client, title, id string) *ui.Screen {
	return &ui.Screen{
		Title: title,
		Noun:  "entries",
		List: func(ctx context.Context) ([]ui.Item, error) {
			b, err := c.GetBuild(ctx, id)
			if err != nil {
				return nil, err
			}
			items := []ui.Item{{
				Name:       "Detail & phases",
				Meta:       string(b.BuildStatus),
				CopyValue:  id,
				Fields:     buildFields(b),
				ValueLabel: "Phases",
				Value: func(ctx context.Context) (string, error) {
					return formatPhases(b.Phases), nil
				},
			}}
			if l := b.Logs; l != nil && aws.ToString(l.GroupName) != "" && aws.ToString(l.StreamName) != "" {
				group, stream := aws.ToString(l.GroupName), aws.ToString(l.StreamName)
				items = append(items, ui.Item{
					Name:      "Logs",
					Meta:      "last 1000 lines",
					CopyValue: aws.ToString(l.DeepLink),
					Fields: []ui.Field{
						{Label: "Log Group", Value: group},
						{Label: "Log Stream", Value: stream},
					},
					ValueLabel: "Logs",
					Value: func(ctx context.Context) (string, error) {
						events, err := c.GetLogTail(ctx, group, stream)
						if err != nil {
							return "", err
						}
						if len(events) == 0 {
							return "(no log events)", nil
						}
						var sb strings.Builder
						for _, e := range events {
							sb.WriteString(strings.TrimRight(aws.ToString(e.Message), "\n"))
							sb.WriteString("\n")
						}
						return strings.TrimRight(sb.String(), "\n"), nil
					},
				})
			}
			if env := b.Environment; env != nil && len(env.EnvironmentVariables) > 0 {
				items = append(items, ui.Item{
					Name:       "Environment variables",
					Meta:       fmt.Sprintf("%d", len(env.EnvironmentVariables)),
					ValueLabel: "Variables",
					Value: func(ctx context.Context) (string, error) {
						var sb strings.Builder
						for _, v := range env.EnvironmentVariables {
							fmt.Fprintf(&sb, "%s=%s", aws.ToString(v.Name), aws.ToString(v.Value))
							if v.Type != "" && v.Type != types.EnvironmentVariableTypePlaintext {
								fmt.Fprintf(&sb, "  (%s)", v.Type)
							}
							sb.WriteString("\n")
						}
						return strings.TrimRight(sb.String(), "\n"), nil
					},
				})
			}
			return items, nil
		},
	}
}

func buildFields(b types.Build) []ui.Field {
	fields := []ui.Field{
		{Label: "Build ID", Value: aws.ToString(b.Id)},
		{Label: "Status", Value: string(b.BuildStatus)},
	}
	if p := aws.ToString(b.CurrentPhase); p != "" {
		fields = append(fields, ui.Field{Label: "Current Phase", Value: p})
	}
	if v := aws.ToString(b.SourceVersion); v != "" {
		fields = append(fields, ui.Field{Label: "Source Version", Value: v})
	}
	if v := aws.ToString(b.ResolvedSourceVersion); v != "" {
		fields = append(fields, ui.Field{Label: "Resolved Version", Value: v})
	}
	if i := aws.ToString(b.Initiator); i != "" {
		fields = append(fields, ui.Field{Label: "Initiator", Value: i})
	}
	if b.StartTime != nil {
		fields = append(fields, ui.Field{Label: "Started", Value: fmtTime(b.StartTime)})
	}
	if b.EndTime != nil {
		fields = append(fields, ui.Field{Label: "Ended", Value: fmtTime(b.EndTime)})
	}
	if d := buildDuration(b); d != "" {
		fields = append(fields, ui.Field{Label: "Duration", Value: d})
	}
	if env := b.Environment; env != nil {
		fields = append(fields, ui.Field{Label: "Image", Value: fmt.Sprintf("%s (%s, %s)", aws.ToString(env.Image), env.Type, env.ComputeType)})
	}
	return fields
}

func formatPhases(phases []types.BuildPhase) string {
	if len(phases) == 0 {
		return "(no phases)"
	}
	var b strings.Builder
	for _, p := range phases {
		status := string(p.PhaseStatus)
		if status == "" {
			status = "IN_PROGRESS"
		}
		dur := ""
		if p.DurationInSeconds != nil {
			dur = (time.Duration(*p.DurationInSeconds) * time.Second).String()
		}
		fmt.Fprintf(&b, "%-22s %-12s %8s  %s\n", p.PhaseType, status, dur, fmtTime(p.StartTime))
		for _, ctx := range p.Contexts {
			if msg := aws.ToString(ctx.Message); msg != "" {
				fmt.Fprintf(&b, "  %s: %s\n", aws.ToString(ctx.StatusCode), msg)
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// buildDuration returns the build's run time, or the time so far for a
// running build.
func buildDuration(b types.Build) string {
	if b.StartTime == nil {
		return ""
	}
	end := time.Now()
	if b.EndTime != nil {
		end = *b.EndTime
	}
	return end.Sub(*b.StartTime).Round(time.Second).String()
}

func fmtTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func truncateString(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}
