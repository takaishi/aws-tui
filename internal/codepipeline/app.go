package codepipeline

import (
	"context"
	"fmt"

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

func (app *App) Run(ctx context.Context) error {
	var opts []func(*config.LoadOptions) error
	if app.CLI.Profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(app.CLI.Profile))
	}
	if app.CLI.Region != "" {
		opts = append(opts, config.WithRegion(app.CLI.Region))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return fmt.Errorf("failed to load AWS config: %w", err)
	}

	client := NewClient(cfg, app.CLI.Refresh)
	var root *ui.Screen
	if app.CLI.Pipeline != "" {
		title := fmt.Sprintf("AWS CodePipeline (%s) > %s", cfg.Region, app.CLI.Pipeline)
		root = pipelineScreen(client, title, app.CLI.Pipeline)
	} else {
		root = pipelinesScreen(client, cfg.Region)
	}
	return ui.Run(ctx, root, ui.WithColumns())
}
