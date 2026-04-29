# project-board

A CLI for managing a GitHub ProjectV2 board with an epic/slice workflow. Syncs the board to a local SQLite cache for fast queries, and writes changes back via the GitHub GraphQL API.

## Installation

```sh
make install
```

Requires Go 1.24+. The binary is installed to `$(go env GOPATH)/bin`.

## Configuration

Create `~/.config/project-board/config.yaml`:

```yaml
github_token: ghp_...
project_url: https://github.com/orgs/YOUR_ORG/projects/N
default_team: "Your Team"
default_repo: your-org/your-repo
template_repo: your-org/your-roadmap-repo  # optional, defaults to default_repo
team_field: "Team / Area"                  # optional, default shown
sprint_field: "Sprint"                     # optional, default shown
```

A GitHub token with `project` and `repo` scopes is required.

## Usage

```
project-board sync               # fetch all items, fields, sprints, and templates
project-board slices             # current sprint slices for default team
project-board slices 'Team'      # specific team
project-board slices 'Team' next # another sprint (next, previous, current+N, <current, >=current, …)
project-board slices --all       # all sprints
project-board epics              # active epics for default team
project-board epics --all        # all epics regardless of status
project-board epics --status Paused
project-board show 42            # full detail; shows child slices if it's an epic
project-board new epic  --title "..."
project-board new slice --title "..." --sprint next
```

### `show` flags

```
--set-title "..."
--set-status "In Progress"
--set-sprint next              # slices only
--set-outcome "Done"           # slices only
--set-epic-status "Shipped"    # epics only
--set-body "..."
--close / --reopen
```

### `new epic` flags

```
--title "..."       (required)
--team  "..."
--body  "..."       (defaults to stored issue template)
--repo  owner/name
--epic-status       (default: Active)
```

### `new slice` flags

```
--title "..."       (required)
--team  "..."
--sprint current    (default; accepts same args as slices command)
--status "Todo"
--body  "..."       (defaults to stored issue template)
--repo  owner/name
```

## Workflow

**Sprint planning** — review active epics (`epics`), create slices for the sprint (`new slice`), assign them.

**During sprint** — check current work (`slices`), update status (`show N --set-status "In Progress"`).

**Sprint review** — mark each slice with an outcome (`show N --set-outcome "Done"`). Slices are never reassigned; create new ones next sprint.

## License

> This Source Code Form is subject to the terms of the Mozilla Public
> License, v. 2.0. If a copy of the MPL was not distributed with this
> file, You can obtain one at https://mozilla.org/MPL/2.0/.
