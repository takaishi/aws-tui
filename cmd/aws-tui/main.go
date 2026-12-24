package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/alecthomas/kong"

	"github.com/takaishi/aws-tui/internal/cloudwatchlogs"
	"github.com/takaishi/aws-tui/internal/codebuild"
	"github.com/takaishi/aws-tui/internal/codepipeline"
	"github.com/takaishi/aws-tui/internal/ec2"
	"github.com/takaishi/aws-tui/internal/ecs"
	"github.com/takaishi/aws-tui/internal/parameterstore"
	"github.com/takaishi/aws-tui/internal/route53"
	"github.com/takaishi/aws-tui/internal/secretsmanager"
	"github.com/takaishi/aws-tui/internal/securitygroup"
	"github.com/takaishi/aws-tui/internal/ui"
)

// commandChoices mirrors the cmd names/help text in CLI below, for the
// picker shown when aws-tui is run with no arguments.
var commandChoices = []ui.Choice{
	{Name: "parameter-store", Desc: "Browse AWS Systems Manager Parameter Store"},
	{Name: "secrets-manager", Desc: "Browse AWS Secrets Manager"},
	{Name: "ecs", Desc: "Browse Amazon ECS clusters, services, and tasks"},
	{Name: "security-group", Desc: "Browse Amazon EC2 security groups"},
	{Name: "ec2", Desc: "Browse Amazon EC2 instances"},
	{Name: "route53", Desc: "Browse Amazon Route 53 hosted zones and records"},
	{Name: "cloudwatch-logs", Desc: "Browse Amazon CloudWatch Logs groups and streams"},
	{Name: "codepipeline", Desc: "Browse AWS CodePipeline pipelines and respond to manual approvals"},
	{Name: "codebuild", Desc: "Browse AWS CodeBuild projects, builds, and logs"},
}

var Version = "dev"
var Revision = "HEAD"

// awsFlags are the AWS profile/region flags shared by every subcommand.
type awsFlags struct {
	Profile string `name:"profile" help:"AWS profile to use" env:"AWS_PROFILE"`
	Region  string `name:"region" help:"AWS region to use" env:"AWS_REGION"`
}

type parameterStoreCmd struct {
	awsFlags
}

func (c *parameterStoreCmd) Run(ctx context.Context) error {
	return parameterstore.New(&parameterstore.CLI{Profile: c.Profile, Region: c.Region}).Run(ctx)
}

type secretsManagerCmd struct {
	awsFlags
}

func (c *secretsManagerCmd) Run(ctx context.Context) error {
	return secretsmanager.New(&secretsmanager.CLI{Profile: c.Profile, Region: c.Region}).Run(ctx)
}

type ecsCmd struct {
	awsFlags
	Cluster string `name:"cluster" help:"start from the services of this cluster"`
}

func (c *ecsCmd) Run(ctx context.Context) error {
	return ecs.New(&ecs.CLI{Profile: c.Profile, Region: c.Region, Cluster: c.Cluster}).Run(ctx)
}

type securityGroupCmd struct {
	awsFlags
}

func (c *securityGroupCmd) Run(ctx context.Context) error {
	return securitygroup.New(&securitygroup.CLI{Profile: c.Profile, Region: c.Region}).Run(ctx)
}

type ec2Cmd struct {
	awsFlags
}

func (c *ec2Cmd) Run(ctx context.Context) error {
	return ec2.New(&ec2.CLI{Profile: c.Profile, Region: c.Region}).Run(ctx)
}

type route53Cmd struct {
	awsFlags
}

func (c *route53Cmd) Run(ctx context.Context) error {
	return route53.New(&route53.CLI{Profile: c.Profile, Region: c.Region}).Run(ctx)
}

type cloudwatchLogsCmd struct {
	awsFlags
}

func (c *cloudwatchLogsCmd) Run(ctx context.Context) error {
	return cloudwatchlogs.New(&cloudwatchlogs.CLI{Profile: c.Profile, Region: c.Region}).Run(ctx)
}

type codePipelineCmd struct {
	// Profiles replaces awsFlags.Profile: codepipeline takes several.
	Profiles []string               `name:"profile" help:"AWS profile to use; repeat or comma-separate to list pipelines of several accounts together" env:"AWS_PROFILE" sep:","`
	Region   string                 `name:"region" help:"AWS region to use (for every profile)" env:"AWS_REGION"`
	Pipeline string                 `name:"pipeline" help:"start from the stages of this pipeline (<profile>/<pipeline> with several profiles)"`
	Refresh  time.Duration          `name:"refresh" default:"10s" help:"auto-refresh interval of pipeline/execution views (pipeline and history lists refresh at 3x); 0 disables"`
	Query    codepipeline.QueryFlag `name:"query" short:"q" placeholder:"QUERY" help:"pre-fill the pipeline list's filter with this search query"`
}

func (c *codePipelineCmd) Run(ctx context.Context) error {
	return codepipeline.New(&codepipeline.CLI{Profiles: c.Profiles, Region: c.Region, Pipeline: c.Pipeline, Refresh: c.Refresh, Query: c.Query}).Run(ctx)
}

type codeBuildCmd struct {
	awsFlags
	Project string `name:"project" help:"start from the builds of this project"`
}

func (c *codeBuildCmd) Run(ctx context.Context) error {
	return codebuild.New(&codebuild.CLI{Profile: c.Profile, Region: c.Region, Project: c.Project}).Run(ctx)
}

type VersionFlag string

func (v VersionFlag) Decode(ctx *kong.DecodeContext) error { return nil }
func (v VersionFlag) IsBool() bool                         { return true }
func (v VersionFlag) BeforeApply(app *kong.Kong, vars kong.Vars) error {
	fmt.Printf("%s-%s\n", Version, Revision)
	app.Exit(0)
	return nil
}

type CLI struct {
	ParameterStore parameterStoreCmd `cmd:"" name:"parameter-store" help:"Browse AWS Systems Manager Parameter Store"`
	SecretsManager secretsManagerCmd `cmd:"" name:"secrets-manager" help:"Browse AWS Secrets Manager"`
	ECS            ecsCmd            `cmd:"" name:"ecs" help:"Browse Amazon ECS clusters, services, and tasks"`
	SecurityGroup  securityGroupCmd  `cmd:"" name:"security-group" help:"Browse Amazon EC2 security groups"`
	EC2            ec2Cmd            `cmd:"" name:"ec2" help:"Browse Amazon EC2 instances"`
	Route53        route53Cmd        `cmd:"" name:"route53" help:"Browse Amazon Route 53 hosted zones and records"`
	CloudWatchLogs cloudwatchLogsCmd `cmd:"" name:"cloudwatch-logs" help:"Browse Amazon CloudWatch Logs groups and streams"`
	CodePipeline   codePipelineCmd   `cmd:"" name:"codepipeline" help:"Browse AWS CodePipeline pipelines and respond to manual approvals"`
	CodeBuild      codeBuildCmd      `cmd:"" name:"codebuild" help:"Browse AWS CodeBuild projects, builds, and logs"`
	Version        VersionFlag       `name:"version" help:"show version"`
}

func main() {
	ctx := context.Background()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	args := os.Args[1:]
	if len(args) == 0 {
		choice, err := ui.Select(ctx, "aws-tui", commandChoices)
		if err != nil {
			log.Printf("error: %v", err)
			os.Exit(1)
		}
		if choice == "" {
			return
		}
		args = []string{choice}
	}

	cli := CLI{}
	parser, err := kong.New(&cli,
		kong.Name("aws-tui"),
		kong.Description("Wrapper CLI for the aws-tui collection of TUI tools"),
	)
	if err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}
	kctx, err := parser.Parse(args)
	if err != nil {
		parser.FatalIfErrorf(err)
	}
	kctx.BindTo(ctx, (*context.Context)(nil))
	if err := kctx.Run(); err != nil {
		log.Printf("error: %v", err)
		os.Exit(1)
	}
}
