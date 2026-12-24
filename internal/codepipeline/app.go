package codepipeline

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/config"

	"github.com/takaishi/aws-tui/internal/ui"
)

type App struct {
	CLI *CLI
}

func New(cli *CLI) *App {
	return &App{
		CLI: cli,
	}
}

// account is one AWS account (profile) whose pipelines are shown.
type account struct {
	// profile is the shared config profile; "" uses the default
	// credential chain.
	profile string
	region  string
	client  *Client
}

func (app *App) Run(ctx context.Context) error {
	if app.CLI.Query != "" && app.CLI.Pipeline != "" {
		return fmt.Errorf("--query and --pipeline cannot be used together")
	}
	profiles := uniqueProfiles(app.CLI.Profiles)
	accounts := make([]*account, 0, len(profiles))
	for _, p := range profiles {
		var opts []func(*config.LoadOptions) error
		if p != "" {
			opts = append(opts, config.WithSharedConfigProfile(p))
		}
		if app.CLI.Region != "" {
			opts = append(opts, config.WithRegion(app.CLI.Region))
		}
		cfg, err := config.LoadDefaultConfig(ctx, opts...)
		if err != nil {
			if p == "" {
				return fmt.Errorf("failed to load AWS config: %w", err)
			}
			return fmt.Errorf("failed to load AWS config for profile %q: %w", p, err)
		}
		accounts = append(accounts, &account{
			profile: p,
			region:  cfg.Region,
			client:  NewClient(cfg, app.CLI.Refresh),
		})
	}

	root, err := rootScreen(accounts, app.CLI.Pipeline)
	if err != nil {
		return err
	}
	return ui.Run(ctx, root, ui.WithColumns(), ui.WithFilter(string(app.CLI.Query)))
}

// uniqueProfiles drops empty and repeated profile names, keeping order.
// No profile at all means the default credential chain ("").
func uniqueProfiles(profiles []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range profiles {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func rootScreen(accounts []*account, pipeline string) (*ui.Screen, error) {
	if len(accounts) == 1 {
		a := accounts[0]
		if pipeline != "" {
			title := fmt.Sprintf("AWS CodePipeline (%s) > %s", a.region, pipeline)
			return pipelineScreen(a.client, title, pipeline), nil
		}
		return pipelinesScreen(a.client, a.region), nil
	}
	if pipeline != "" {
		a, name, err := findPipelineAccount(accounts, pipeline)
		if err != nil {
			return nil, err
		}
		title := fmt.Sprintf("AWS CodePipeline (%s) > %s/%s", a.region, a.profile, name)
		return pipelineScreen(a.client, title, name), nil
	}
	return multiPipelinesScreen(accounts), nil
}

// findPipelineAccount resolves a --pipeline value of the form
// <profile>/<pipeline>, used when several profiles are given. Pipeline
// names cannot contain "/", so the split is unambiguous.
func findPipelineAccount(accounts []*account, pipeline string) (*account, string, error) {
	profile, name, ok := strings.Cut(pipeline, "/")
	if !ok || profile == "" || name == "" {
		return nil, "", fmt.Errorf("--pipeline must be <profile>/<pipeline> when several profiles are given, got %q", pipeline)
	}
	for _, a := range accounts {
		if a.profile == profile {
			return a, name, nil
		}
	}
	return nil, "", fmt.Errorf("--pipeline %q: profile %q is not one of the --profile values", pipeline, profile)
}
