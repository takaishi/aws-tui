package codepipeline

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
)

func TestUniqueProfiles(t *testing.T) {
	tests := []struct {
		in   []string
		want []string
	}{
		{nil, []string{""}},
		{[]string{""}, []string{""}},
		{[]string{"dev"}, []string{"dev"}},
		{[]string{"dev", " prod ", "dev", ""}, []string{"dev", "prod"}},
	}
	for _, tt := range tests {
		if got := uniqueProfiles(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("uniqueProfiles(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestFindPipelineAccount(t *testing.T) {
	accounts := []*account{{profile: "dev"}, {profile: "prod"}}

	a, name, err := findPipelineAccount(accounts, "prod/deploy")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.profile != "prod" || name != "deploy" {
		t.Errorf("got (%q, %q), want (prod, deploy)", a.profile, name)
	}

	for in, wantErr := range map[string]string{
		"deploy":       "must be <profile>/<pipeline>",
		"/deploy":      "must be <profile>/<pipeline>",
		"prod/":        "must be <profile>/<pipeline>",
		"stage/deploy": "not one of the --profile values",
	} {
		if _, _, err := findPipelineAccount(accounts, in); err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("findPipelineAccount(%q) error = %v, want containing %q", in, err, wantErr)
		}
	}
}

func TestCLIProfiles(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  string
		want []string
	}{
		{"none", nil, "", nil},
		{"single", []string{"--profile", "dev"}, "", []string{"dev"}},
		{"comma", []string{"--profile", "dev,prod"}, "", []string{"dev", "prod"}},
		{"repeated", []string{"--profile", "dev", "--profile", "prod"}, "", []string{"dev", "prod"}},
		{"env", nil, "dev,prod", []string{"dev", "prod"}},
		{"flag over env", []string{"--profile", "stg"}, "dev", []string{"stg"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("AWS_PROFILE", tt.env)
			cli := CLI{}
			parser, err := kong.New(&cli)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parser.Parse(tt.args); err != nil {
				t.Fatal(err)
			}
			if got := uniqueProfiles(cli.Profiles); !reflect.DeepEqual(got, uniqueProfiles(tt.want)) {
				t.Errorf("profiles = %q, want %q", got, uniqueProfiles(tt.want))
			}
		})
	}
}

func TestCLIQuery(t *testing.T) {
	cli := CLI{}
	parser, err := kong.New(&cli)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--query", "-tf"},
		{"--query=-tf"},
		{"-q", "-tf"},
		{"-q", "--pipeline"},
		{"-q-tf"},
	} {
		want := QueryFlag(args[len(args)-1])
		if args[0] == "-q-tf" || args[0] == "--query=-tf" {
			want = "-tf"
		}
		cli.Query = ""
		if _, err := parser.Parse(args); err != nil {
			t.Fatalf("parse %q: %v", args, err)
		}
		if cli.Query != want {
			t.Errorf("parse %q: query = %q, want %q", args, cli.Query, want)
		}
	}

	if _, err := parser.Parse([]string{"-q"}); err == nil {
		t.Error("parse -q without a value: want error")
	}

	err = New(&CLI{Query: "prod", Pipeline: "deploy"}).Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "cannot be used together") {
		t.Errorf("Run error = %v, want query/--pipeline conflict", err)
	}
}
