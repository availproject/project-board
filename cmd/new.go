package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/thunderkeys/project-board/internal/cache"
	"github.com/thunderkeys/project-board/internal/config"
	gh "github.com/thunderkeys/project-board/internal/github"
)

var (
	newTitle  string
	newTeam   string
	newSprint string
	newStatus string
	newBody   string
	newRepo   string
)

var newCmd = &cobra.Command{
	Use:   "new",
	Short: "Create a new issue and add it to the project board",
	Long: `Create a new GitHub issue, add it to the project board,
and set any specified field values.

Examples:
  project-board new --title "Fix login bug"
  project-board new --title "Feature X" --team Engineering --sprint next --status "Todo"
  project-board new --title "Backend task" --repo myorg/backend --body "Details here"`,
	RunE: runNew,
}

func init() {
	newCmd.Flags().StringVar(&newTitle, "title", "", "Issue title (required)")
	newCmd.Flags().StringVar(&newTeam, "team", "", "Team/area to assign (uses config default_team if unset)")
	newCmd.Flags().StringVar(&newSprint, "sprint", "current", "Sprint (current, next, previous, current+N)")
	newCmd.Flags().StringVar(&newStatus, "status", "", "Status field value")
	newCmd.Flags().StringVar(&newBody, "body", "", "Issue body / description")
	newCmd.Flags().StringVar(&newRepo, "repo", "", "Repository owner/name (overrides config default_repo)")
	_ = newCmd.MarkFlagRequired("title")
	rootCmd.AddCommand(newCmd)
}

func runNew(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	// Determine repo.
	repo := cfg.DefaultRepo
	if newRepo != "" {
		repo = newRepo
	}
	if repo == "" {
		return fmt.Errorf("no repo specified; set default_repo in config or use --repo owner/name")
	}
	parts := strings.SplitN(repo, "/", 2)
	if len(parts) != 2 {
		return fmt.Errorf("repo must be in owner/name format, got %q", repo)
	}
	repoOwner, repoName := parts[0], parts[1]

	// Determine team.
	team := cfg.DefaultTeam
	if newTeam != "" {
		team = newTeam
	}

	if err := config.EnsureConfigDir(); err != nil {
		return fmt.Errorf("cannot create config dir: %w", err)
	}

	dbPath, err := config.DBPath()
	if err != nil {
		return err
	}
	db, err := cache.Open(dbPath)
	if err != nil {
		return fmt.Errorf("opening cache: %w", err)
	}
	defer db.Close()

	projectNodeID, _, err := db.GetMeta("project_node_id")
	if err != nil || projectNodeID == "" {
		return fmt.Errorf("project node ID not found; run 'project-board sync' first")
	}

	client := gh.NewClient(cfg.GitHubToken)

	// Resolve repo node ID.
	fmt.Printf("Resolving repository %s/%s...\n", repoOwner, repoName)
	repoID, err := client.ResolveRepoNodeID(repoOwner, repoName)
	if err != nil {
		return fmt.Errorf("resolving repo: %w", err)
	}

	// Create the issue.
	fmt.Printf("Creating issue %q...\n", newTitle)
	issueNodeID, issueNum, issueURL, err := client.CreateIssue(repoID, newTitle, newBody)
	if err != nil {
		return fmt.Errorf("creating issue: %w", err)
	}
	fmt.Printf("Created issue #%d: %s\n", issueNum, issueURL)

	// Add to project.
	fmt.Println("Adding to project board...")
	itemNodeID, err := client.AddToProject(projectNodeID, issueNodeID)
	if err != nil {
		return fmt.Errorf("adding to project: %w", err)
	}
	fmt.Printf("Added to project (item ID: %s)\n", itemNodeID)

	// Set sprint field.
	sprintFieldName, _, _ := db.GetMeta("sprint_field")
	if sprintFieldName == "" {
		sprintFieldName = cfg.SprintField
	}
	sprintField, err := db.FieldByName(sprintFieldName)
	if err == nil && sprintField != nil {
		offset, err := cache.ParseSprintArg(newSprint)
		if err != nil {
			return err
		}
		sprint, err := db.ResolveSprintByOffset(time.Now(), offset)
		if err != nil {
			fmt.Printf("Warning: could not resolve sprint %q: %v\n", newSprint, err)
		} else {
			fmt.Printf("Setting sprint to %s...\n", sprint.Title)
			if err := client.UpdateFieldIteration(projectNodeID, itemNodeID, sprintField.NodeID, sprint.IterationID); err != nil {
				fmt.Printf("Warning: could not set sprint: %v\n", err)
			}
		}
	}

	// Set status field.
	if newStatus != "" {
		statusField, err := db.FieldByName("Status")
		if err == nil && statusField != nil {
			optionID := ""
			for _, opt := range statusField.Options {
				if strings.EqualFold(opt.Name, newStatus) {
					optionID = opt.OptionID
					break
				}
			}
			if optionID == "" {
				fmt.Printf("Warning: unknown status %q; skipping.\n", newStatus)
			} else {
				fmt.Printf("Setting status to %q...\n", newStatus)
				if err := client.UpdateFieldSingleSelect(projectNodeID, itemNodeID, statusField.NodeID, optionID); err != nil {
					fmt.Printf("Warning: could not set status: %v\n", err)
				}
			}
		}
	}

	// Set team field.
	if team != "" {
		teamFieldName, _, _ := db.GetMeta("team_field")
		if teamFieldName == "" {
			teamFieldName = cfg.TeamField
		}
		teamField, err := db.FieldByName(teamFieldName)
		if err == nil && teamField != nil {
			switch teamField.FieldType {
			case "single_select":
				optionID := ""
				for _, opt := range teamField.Options {
					if strings.EqualFold(opt.Name, team) {
						optionID = opt.OptionID
						break
					}
				}
				if optionID == "" {
					fmt.Printf("Warning: unknown team %q; skipping.\n", team)
				} else {
					fmt.Printf("Setting team to %q...\n", team)
					if err := client.UpdateFieldSingleSelect(projectNodeID, itemNodeID, teamField.NodeID, optionID); err != nil {
						fmt.Printf("Warning: could not set team: %v\n", err)
					}
				}
			case "text":
				fmt.Printf("Setting team to %q...\n", team)
				if err := client.UpdateFieldText(projectNodeID, itemNodeID, teamField.NodeID, team); err != nil {
					fmt.Printf("Warning: could not set team: %v\n", err)
				}
			}
		}
	}

	fmt.Printf("\nDone. Issue #%d: %s\n", issueNum, issueURL)
	return nil
}
