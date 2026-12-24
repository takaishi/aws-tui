package codepipeline

import (
	"context"
	"fmt"
	"time"

	"github.com/alecthomas/kong"
)

var Version = "dev"
var Revision = "HEAD"

type CLI struct {
	Profiles []string      `name:"profile" help:"AWS profile to use; repeat or comma-separate to list pipelines of several accounts together" env:"AWS_PROFILE" sep:","`
	Region   string        `name:"region" help:"AWS region to use (for every profile)" env:"AWS_REGION"`
	Pipeline string        `name:"pipeline" help:"start from the stages of this pipeline (<profile>/<pipeline> with several profiles)"`
	Refresh  time.Duration `name:"refresh" default:"10s" help:"auto-refresh interval of pipeline/execution views (pipeline and history lists refresh at 3x); 0 disables"`
	Version  VersionFlag   `name:"version" help:"show version"`
	Query    QueryFlag     `name:"query" short:"q" placeholder:"QUERY" help:"pre-fill the pipeline list's filter with this search query"`
}

// QueryFlag is a search query. Unlike a plain string flag, it takes the
// next argument as its value even when it starts with "-" (e.g. "-q -tf"
// to search for "-tf"), which kong would otherwise reject as a flag.
type QueryFlag string

func (q *QueryFlag) Decode(ctx *kong.DecodeContext) error {
	t := ctx.Scan.Pop()
	if t.IsEOL() {
		return fmt.Errorf("--query: expected a search query")
	}
	*q = QueryFlag(fmt.Sprint(t.Value))
	return nil
}

type VersionFlag string

func (v VersionFlag) Decode(ctx *kong.DecodeContext) error { return nil }
func (v VersionFlag) IsBool() bool                         { return true }
func (v VersionFlag) BeforeApply(app *kong.Kong, vars kong.Vars) error {
	fmt.Printf("%s-%s\n", Version, Revision)
	app.Exit(0)
	return nil
}

func RunCLI(ctx context.Context, args []string) error {
	cli := CLI{}
	parser, err := kong.New(&cli,
		kong.Name("aws-codepipeline-tui"),
		kong.Description("TUI for browsing AWS CodePipeline pipelines and approving manual approvals"),
	)
	if err != nil {
		return fmt.Errorf("error creating CLI parser: %w", err)
	}
	_, err = parser.Parse(args)
	if err != nil {
		return fmt.Errorf("error parsing CLI: %w", err)
	}
	app := New(&cli)
	return app.Run(ctx)
}
