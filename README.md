# aws-tui

A collection of TUI tools for AWS services. Each tool is distributed as its own binary from this repository, and all of them are also reachable through the `aws-tui` wrapper command as subcommands.

| Tool | Description |
| --- | --- |
| [aws-parameter-store-tui](#aws-parameter-store-tui) | Browse AWS Systems Manager Parameter Store |
| [aws-secrets-manager-tui](#aws-secrets-manager-tui) | Browse AWS Secrets Manager |
| [aws-ecs-tui](#aws-ecs-tui) | Browse Amazon ECS clusters, services, and tasks |
| [aws-security-group-tui](#aws-security-group-tui) | Browse Amazon EC2 security groups |
| [aws-ec2-tui](#aws-ec2-tui) | Browse Amazon EC2 instances |
| [aws-route53-tui](#aws-route53-tui) | Browse Amazon Route 53 hosted zones and records |
| [aws-cloudwatch-logs-tui](#aws-cloudwatch-logs-tui) | Browse Amazon CloudWatch Logs groups and streams |
| [aws-codepipeline-tui](#aws-codepipeline-tui) | Browse AWS CodePipeline pipelines and respond to manual approvals |
| [aws-codebuild-tui](#aws-codebuild-tui) | Browse AWS CodeBuild projects, builds, and logs |

In every tool, typing filters the list fzf-style: the text fuzzy-matches names, best match first. Start it with `'` to match a substring exactly instead (case-insensitive), e.g. `'-tf` lists only names that contain `-tf`.

## aws-tui

A wrapper command that dispatches to each of the tools above as a subcommand, so a single binary can be installed instead of one per service.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-tui <command> [--profile <profile>] [--region <region>]
```

| Command | Equivalent to |
| --- | --- |
| `aws-tui parameter-store` | `aws-parameter-store-tui` |
| `aws-tui secrets-manager` | `aws-secrets-manager-tui` |
| `aws-tui ecs [--cluster <cluster>]` | `aws-ecs-tui` |
| `aws-tui security-group` | `aws-security-group-tui` |
| `aws-tui ec2` | `aws-ec2-tui` |
| `aws-tui route53` | `aws-route53-tui` |
| `aws-tui cloudwatch-logs` | `aws-cloudwatch-logs-tui` |
| `aws-tui codepipeline [--profile <profile>[,<profile>...]] [--pipeline [<profile>/]<pipeline>] [--refresh <interval>] [--query <query>]` | `aws-codepipeline-tui` |
| `aws-tui codebuild [--project <project>]` | `aws-codebuild-tui` |

Run `aws-tui <command> --help` for a command's flags.

Run `aws-tui` with no arguments to pick a command from an fzf-style fuzzy-filterable list instead.

## aws-parameter-store-tui

A TUI for browsing AWS Systems Manager Parameter Store: search parameters, view values, and copy secrets to the clipboard.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-parameter-store-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-parameter-store-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-parameter-store-tui [--profile <profile>] [--region <region>]
```

AWS credentials are resolved via the standard AWS SDK chain (`AWS_PROFILE`, shared config, SSO, etc.).

#### Key bindings

List view:

| Key | Action |
| --- | --- |
| type | fuzzy-filter parameters (fzf-style, ranked by match score) |
| `↑` / `↓` (`ctrl+p` / `ctrl+n`) | move cursor |
| `enter` | view parameter detail |
| `ctrl+y` | copy the selected parameter's value to clipboard |
| `ctrl+r` | reload parameters |
| `esc` / `ctrl+c` | quit |

Detail view:

| Key | Action |
| --- | --- |
| `y` / `c` | copy value to clipboard |
| `s` | reveal / mask value (SecureString) |
| `t` | toggle key/value view ↔ raw view (values that are a JSON object) |
| `↑` / `↓` | scroll value |
| `esc` / `q` | back to list |

SecureString values are decrypted via `GetParameter` with `WithDecryption` and shown masked by default.

Values that are a JSON object (e.g. `{"username":"...","password":"..."}`) are shown as a key/value list by default; press `t` to switch to the raw JSON. Copy always copies the raw value.

### Required IAM permissions

- `ssm:DescribeParameters`
- `ssm:GetParameter`
- `kms:Decrypt` (for SecureString parameters)

## aws-secrets-manager-tui

A TUI for browsing AWS Secrets Manager: search secrets, view values, and copy them to the clipboard.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-secrets-manager-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-secrets-manager-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-secrets-manager-tui [--profile <profile>] [--region <region>]
```

Key bindings are the same as aws-parameter-store-tui. Secret values are always shown masked by default; press `s` in the detail view to reveal. Binary secrets are displayed base64-encoded.

### Required IAM permissions

- `secretsmanager:ListSecrets`
- `secretsmanager:GetSecretValue`
- `kms:Decrypt` (for secrets encrypted with a customer managed key)

## aws-ecs-tui

A read-only TUI for browsing Amazon ECS: drill down from clusters to services to tasks, check deployment rollout state and service events, inspect why tasks stopped, and view task definitions including environment variables.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-ecs-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-ecs-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-ecs-tui [--profile <profile>] [--region <region>] [--cluster <cluster>]
```

With `--cluster`, the TUI starts directly at that cluster's service list.

The UI is a three-pane column layout:

```
┌ clusters ──────┬ services ──────┬ service ────────────────────────────┐
│ > prod         │ > web          │   Detail & events                   │
│   staging      │   worker       │   Task definition (my-app:42)      │
│                │                │ > 1a2b3c… (RUNNING (HEALTHY))       │
│                │                │   4d5e6f… (STOPPED — Essential …)   │
└────────────────┴────────────────┴─────────────────────────────────────┘
```

The rightmost pane lists the service's running and recently stopped tasks (stopped reason inline), preceded by entries for the service's detail & events and its task definition (images, env vars, secrets, log config). `enter` on a task (or on Detail & events / Task definition) opens its detail — containers, exit codes, private IP, stop code — in the rightmost pane, keeping the column layout; ancestor panes stay visible on the left.

Key bindings: type to fuzzy-filter the focused pane, `↑`/`↓` to move, `←`/`→` (or `tab`/`shift+tab`) to switch panes, `enter` to open, `ctrl+y` to copy the selected item's ARN, `ctrl+r` to reload the focused pane, `esc` to focus the previous pane (quit at the leftmost). The pane to the right of the focused one previews the current selection automatically, debounced so that holding `↓` doesn't fire an API call per row.

### Required IAM permissions

- `ecs:ListClusters` / `ecs:DescribeClusters`
- `ecs:ListServices` / `ecs:DescribeServices`
- `ecs:ListTasks` / `ecs:DescribeTasks`
- `ecs:DescribeTaskDefinition`

## aws-security-group-tui

A read-only TUI for browsing Amazon EC2 security groups: search groups, and view inbound/outbound rules including CIDR blocks, referenced security groups, and prefix lists.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-security-group-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-security-group-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-security-group-tui [--profile <profile>] [--region <region>]
```

Key bindings are the same as aws-parameter-store-tui. `enter` on a security group shows its inbound and outbound rules; `ctrl+y` copies the group ID.

### Required IAM permissions

- `ec2:DescribeSecurityGroups`

## aws-ec2-tui

A read-only TUI for browsing Amazon EC2 instances: search instances, and view instance type, state, IPs, security groups, and tags.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-ec2-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-ec2-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-ec2-tui [--profile <profile>] [--region <region>]
```

Key bindings are the same as aws-parameter-store-tui. `enter` on an instance shows its tags; `ctrl+y` copies the instance ID.

### Required IAM permissions

- `ec2:DescribeInstances`

## aws-route53-tui

A read-only TUI for browsing Amazon Route 53: drill down from hosted zones to their record sets, and view record values (including alias targets).

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-route53-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-route53-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-route53-tui [--profile <profile>] [--region <region>]
```

The UI is a two-pane column layout: hosted zones on the left, that zone's record sets on the right. `enter` on a record shows its type, TTL, routing policy fields, and values (or alias target). Key bindings: type to fuzzy-filter the focused pane, `↑`/`↓` to move, `←`/`→` (or `tab`/`shift+tab`) to switch panes, `ctrl+y` to copy the selected hosted zone ID, `ctrl+r` to reload the focused pane, `esc` to focus the previous pane (quit at the leftmost).

### Required IAM permissions

- `route53:ListHostedZones`
- `route53:ListResourceRecordSets`

## aws-cloudwatch-logs-tui

A read-only TUI for browsing Amazon CloudWatch Logs: drill down from log groups to their log streams, and tail the most recent events in a stream.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-cloudwatch-logs-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-cloudwatch-logs-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-cloudwatch-logs-tui [--profile <profile>] [--region <region>]
```

The UI is a two-pane column layout: log groups on the left, that group's log streams (most recently active first) on the right. `enter` on a stream shows its most recent events (up to 200). Key bindings: type to fuzzy-filter the focused pane, `↑`/`↓` to move, `←`/`→` (or `tab`/`shift+tab`) to switch panes, `ctrl+y` to copy the selected item's ARN, `ctrl+r` to reload the focused pane, `esc` to focus the previous pane (quit at the leftmost).

### Required IAM permissions

- `logs:DescribeLogGroups`
- `logs:DescribeLogStreams`
- `logs:GetLogEvents`

## aws-codepipeline-tui

A TUI for AWS CodePipeline: drill down from pipelines to stages to actions, check the latest status of each stage and action, browse execution history with source revisions, and approve or reject manual approval actions.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-codepipeline-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-codepipeline-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-codepipeline-tui [--profile <profile>[,<profile>...]] [--region <region>] [--pipeline [<profile>/]<pipeline>] [--refresh <interval>] [--query <query>]
```

With `--pipeline`, the TUI starts directly at that pipeline's stages.

With `--query` (`-q`), the pipeline list starts with its filter pre-filled, so only the pipelines that fuzzy-match it are shown (`aws-codepipeline-tui -q production`; `aws-codepipeline-tui -q "'-tf"` for an exact substring). The filter can be edited or cleared as usual. It cannot be combined with `--pipeline`.

To see the pipelines of several AWS accounts at once, give several profiles, comma-separated or by repeating the flag (`AWS_PROFILE=dev,prod` works too):

```bash
aws-codepipeline-tui --profile dev,prod
aws-codepipeline-tui --profile dev --profile prod
```

Their pipelines are listed together in one table, each named `<profile>/<pipeline>`, so typing a profile name filters to that account. Each profile uses its own region from `~/.aws/config` unless `--region` is given, which then applies to all of them. If an account's pipelines cannot be listed (for example, you are not logged in to its SSO session), that account is left out and the others are listed as usual; the status line at the bottom names the skipped profiles (`⚠ skipped prod (not logged in)`). Once you log in, the next refresh (or `ctrl+r`) brings its pipelines back. With several profiles, `--pipeline` takes `<profile>/<pipeline>`.

Views refresh automatically in the background, keeping the cursor and filter: the pipeline view and running executions every `--refresh` (default `10s`), and the pipeline list and execution history every three times that (the pipeline list makes one API call per pipeline). Panes that auto-refresh show `⟳` in their title. `--refresh 0` turns it off.

The UI is a column layout. The pipeline list is a table: the latest execution's status as a colored icon (`✓` succeeded, `✗` failed, `⋯` in progress, `⊝` superseded/cancelled, `■` stopped, `·` never run, `⏳` waiting for approval), the pipeline name, the status, when it started, and the latest source revision with its commit message:

```
> ✓  api-production     Succeeded                               8 days ago      Source a1b2c3d4: Fix login redirect (#128)
  ⏳ web-production     Waiting for approval at Plan › Approve  11 minutes ago  Source 5e6f7a8b: Add health check endpoint (#131)
  ⋯  worker-production  InProgress at Apply › terraform-apply   11 minutes ago  Source 5e6f7a8b: Add health check endpoint (#131)
  ✗  batch-production   Failed at Apply › terraform-apply       7 days ago      Source 9c0d1e2f: Update dependencies (#129)
```

For an execution that is in progress, failed, or stopped, the status also names the stage and action it is at. (This costs one extra API call per such pipeline; succeeded pipelines need none.)

Opening a pipeline (`enter`/`→`; moving the cursor over the list doesn't open it) shows it the way the console does: the latest execution, then every stage with its actions as a top-to-bottom flow. A stage still showing an older run is marked `previous execution <id>`, and one with an approval waiting for a response is marked `⏳ approval pending`.

```
  ⋯ Latest execution (InProgress · 11 minutes ago · Source 5e6f7a8b: Add health check endpoint (#131))
  ☰ Execution history
  ✓ Source (Succeeded)
    └ ✓ Source (Succeeded · 11 minutes ago · 5e6f7a8b · Add health check endpoint (#131))
  ⋯ Plan (InProgress · ⏳ approval pending)
    ├ ✓ terraform-plan (Succeeded · 11 minutes ago)
    └ ⏳ Approval (waiting for approval · 11 minutes ago)
  · Apply (not run)
    └ · terraform-apply (not run)
```

`Execution history` lists past executions (it opens on `enter`/`→` only, not as an automatic preview); opening one shows the same flow for that execution (each action's result, duration, summary, output variables, and configuration).

To respond to a manual approval, open the waiting approval action with `enter`, then press `a` to approve or `x` to reject. While such an action is selected, the help line at the bottom shows these keys highlighted. A comment prompt appears in the status line; type an optional comment and press `enter` to submit, or `esc` to cancel. After the response is sent, the action list is reloaded.

Key bindings: type to fuzzy-filter the focused pane, `↑`/`↓` to move, `←`/`→` (or `tab`/`shift+tab`) to switch panes, `enter` to open, `ctrl+r` to reload the focused pane, `esc` to focus the previous pane (quit at the leftmost). `ctrl+y` copies an action's external execution URL or an execution ID.

### Required IAM permissions

- `codepipeline:ListPipelines`
- `codepipeline:GetPipelineState`
- `codepipeline:ListPipelineExecutions` / `codepipeline:GetPipelineExecution`
- `codepipeline:ListActionExecutions`
- `codepipeline:PutApprovalResult` (only for approving/rejecting)

## aws-codebuild-tui

A read-only TUI for browsing AWS CodeBuild: drill down from projects to their recent builds, check build phases and status, and read the tail of a build's logs.

### Install

Homebrew:

```bash
brew install --cask takaishi/tap/aws-codebuild-tui
```

Go:

```bash
go install github.com/takaishi/aws-tui/cmd/aws-codebuild-tui@latest
```

Prebuilt binaries are also available on the [releases page](https://github.com/takaishi/aws-tui/releases).

### Usage

```bash
aws-codebuild-tui [--profile <profile>] [--region <region>] [--project <project>]
```

With `--project`, the TUI starts directly at that project's builds.

The UI is a three-pane column layout: projects → builds (newest first, up to 100) → the selected build's `Detail & phases`, `Logs` (last 1000 lines from CloudWatch Logs), and `Environment variables`. `ctrl+r` on the build pane refreshes a running build.

Key bindings: type to fuzzy-filter the focused pane, `↑`/`↓` to move, `←`/`→` (or `tab`/`shift+tab`) to switch panes, `enter` to open, `ctrl+r` to reload the focused pane, `esc` to focus the previous pane (quit at the leftmost). `ctrl+y` copies a project ARN or build ID.

### Required IAM permissions

- `codebuild:ListProjects` / `codebuild:BatchGetProjects`
- `codebuild:ListBuildsForProject` / `codebuild:BatchGetBuilds`
- `logs:GetLogEvents` (for build logs)

## License

[MIT](./LICENSE). Licenses of all dependencies are bundled in [CREDITS](./CREDITS); regenerate it with `make credits`, and verify dependency licenses with `make license-check`.
