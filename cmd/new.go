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

var newCmd = &cobra.Command{
	Use:     "new",
	Short:   "Create a new epic or slice on the project board",
	GroupID: "work",
}

func init() {
	newCmd.AddCommand(newEpicCmd())
	newCmd.AddCommand(newSliceCmd())
	rootCmd.AddCommand(newCmd)
}

func newEpicCmd() *cobra.Command {
	var (
		title      string
		team       string
		body       string
		repo       string
		epicStatus string
	)

	cmd := &cobra.Command{
		Use:   "epic",
		Short: "Create a new epic",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if err := cfg.Validate(); err != nil {
				return err
			}

			repoStr := cfg.DefaultRepo
			if repo != "" {
				repoStr = repo
			}
			if repoStr == "" {
				return fmt.Errorf("no repo specified; set default_repo in config or use --repo owner/name")
			}
			parts := strings.SplitN(repoStr, "/", 2)
			if len(parts) != 2 {
				return fmt.Errorf("repo must be in owner/name format, got %q", repoStr)
			}
			repoOwner, repoName := parts[0], parts[1]

			teamStr := cfg.DefaultTeam
			if team != "" {
				teamStr = team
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

			fmt.Printf("Resolving repository %s/%s...\n", repoOwner, repoName)
			repoID, err := client.ResolveRepoNodeID(repoOwner, repoName)
			if err != nil {
				return fmt.Errorf("resolving repo: %w", err)
			}

			if body == "" {
				if tmpl, _, _ := db.GetMeta("template_epic"); tmpl != "" {
					body = tmpl
				}
			}

			fmt.Printf("Creating epic %q...\n", title)
			issueNodeID, issueNum, issueURL, err := client.CreateIssue(repoID, title, body)
			if err != nil {
				return fmt.Errorf("creating issue: %w", err)
			}
			fmt.Printf("Created issue #%d: %s\n", issueNum, issueURL)

			fmt.Println("Adding to project board...")
			itemNodeID, err := client.AddToProject(projectNodeID, issueNodeID)
			if err != nil {
				return fmt.Errorf("adding to project: %w", err)
			}
			fmt.Printf("Added to project (item ID: %s)\n", itemNodeID)

			// Set Kind=Epic.
			if err := setFieldSingleSelect(client, db, projectNodeID, itemNodeID, "Kind", "Epic"); err != nil {
				fmt.Printf("Warning: could not set Kind: %v\n", err)
			}

			// Set EpicStatus.
			if epicStatus == "" {
				epicStatus = "Active"
			}
			if err := setFieldSingleSelect(client, db, projectNodeID, itemNodeID, "EpicStatus", epicStatus); err != nil {
				fmt.Printf("Warning: could not set EpicStatus: %v\n", err)
			}

			// Set team field.
			if teamStr != "" {
				if err := setTeamField(client, cfg, db, projectNodeID, itemNodeID, teamStr); err != nil {
					fmt.Printf("Warning: could not set team: %v\n", err)
				}
			}

			fmt.Printf("\nDone. Epic #%d: %s\n", issueNum, issueURL)
			return nil
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "Issue title (required)")
	cmd.Flags().StringVar(&team, "team", "", "Team/area to assign")
	cmd.Flags().StringVar(&body, "body", "", "Issue body / description")
	cmd.Flags().StringVar(&repo, "repo", "", "Repository owner/name (overrides config default_repo)")
	cmd.Flags().StringVar(&epicStatus, "epic-status", "Active", "Initial EpicStatus (Active, Paused, Shipped)")
	_ = cmd.MarkFlagRequired("title")
	return cmd
}

func newSliceCmd() *cobra.Command {
	var (
		title     string
		team      string
		sprintArg string
		status    string
		body      string
		repo      string
	)

	cmd := &cobra.Command{
		Use:   "slice",
		Short: "Create a new slice",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			if err := cfg.Validate(); err != nil {
				return err
			}

			repoStr := cfg.DefaultRepo
			if repo != "" {
				repoStr = repo
			}
			if repoStr == "" {
				return fmt.Errorf("no repo specified; set default_repo in config or use --repo owner/name")
			}
			parts := strings.SplitN(repoStr, "/", 2)
			if len(parts) != 2 {
				return fmt.Errorf("repo must be in owner/name format, got %q", repoStr)
			}
			repoOwner, repoName := parts[0], parts[1]

			teamStr := cfg.DefaultTeam
			if team != "" {
				teamStr = team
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

			fmt.Printf("Resolving repository %s/%s...\n", repoOwner, repoName)
			repoID, err := client.ResolveRepoNodeID(repoOwner, repoName)
			if err != nil {
				return fmt.Errorf("resolving repo: %w", err)
			}

			if body == "" {
				if tmpl, _, _ := db.GetMeta("template_slice"); tmpl != "" {
					body = tmpl
				}
			}

			fmt.Printf("Creating slice %q...\n", title)
			issueNodeID, issueNum, issueURL, err := client.CreateIssue(repoID, title, body)
			if err != nil {
				return fmt.Errorf("creating issue: %w", err)
			}
			fmt.Printf("Created issue #%d: %s\n", issueNum, issueURL)

			fmt.Println("Adding to project board...")
			itemNodeID, err := client.AddToProject(projectNodeID, issueNodeID)
			if err != nil {
				return fmt.Errorf("adding to project: %w", err)
			}
			fmt.Printf("Added to project (item ID: %s)\n", itemNodeID)

			// Set Kind=Slice.
			if err := setFieldSingleSelect(client, db, projectNodeID, itemNodeID, "Kind", "Slice"); err != nil {
				fmt.Printf("Warning: could not set Kind: %v\n", err)
			}

			// Set sprint field.
			sprintFieldName, _, _ := db.GetMeta("sprint_field")
			if sprintFieldName == "" {
				sprintFieldName = cfg.SprintField
			}
			sprintField, err := db.FieldByName(sprintFieldName)
			if err == nil && sprintField != nil {
				offset, err := cache.ParseSprintArg(sprintArg)
				if err != nil {
					return err
				}
				sprint, err := db.ResolveSprintByOffset(time.Now(), offset)
				if err != nil {
					fmt.Printf("Warning: could not resolve sprint %q: %v\n", sprintArg, err)
				} else {
					fmt.Printf("Setting sprint to %s...\n", sprint.Title)
					if err := client.UpdateFieldIteration(projectNodeID, itemNodeID, sprintField.NodeID, sprint.IterationID); err != nil {
						fmt.Printf("Warning: could not set sprint: %v\n", err)
					}
				}
			}

			// Set status field.
			if status != "" {
				if err := setFieldSingleSelect(client, db, projectNodeID, itemNodeID, "Status", status); err != nil {
					fmt.Printf("Warning: could not set status: %v\n", err)
				}
			}

			// Set team field.
			if teamStr != "" {
				if err := setTeamField(client, cfg, db, projectNodeID, itemNodeID, teamStr); err != nil {
					fmt.Printf("Warning: could not set team: %v\n", err)
				}
			}

			fmt.Printf("\nDone. Slice #%d: %s\n", issueNum, issueURL)
			return nil
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "Issue title (required)")
	cmd.Flags().StringVar(&team, "team", "", "Team/area to assign")
	cmd.Flags().StringVar(&sprintArg, "sprint", "current", "Sprint (current, next, previous, current+N)")
	cmd.Flags().StringVar(&status, "status", "", "Status field value")
	cmd.Flags().StringVar(&body, "body", "", "Issue body / description")
	cmd.Flags().StringVar(&repo, "repo", "", "Repository owner/name (overrides config default_repo)")
	_ = cmd.MarkFlagRequired("title")
	return cmd
}

// setFieldSingleSelect looks up a field by name and sets a single-select value.
func setFieldSingleSelect(client *gh.Client, db *cache.DB, projectNodeID, itemNodeID, fieldName, valueName string) error {
	field, err := db.FieldByName(fieldName)
	if err != nil || field == nil {
		return fmt.Errorf("field %q not found in cache", fieldName)
	}
	optionID := ""
	for _, opt := range field.Options {
		if strings.EqualFold(opt.Name, valueName) {
			optionID = opt.OptionID
			break
		}
	}
	if optionID == "" {
		return fmt.Errorf("unknown value %q for field %q", valueName, fieldName)
	}
	fmt.Printf("Setting %s to %q...\n", fieldName, valueName)
	return client.UpdateFieldSingleSelect(projectNodeID, itemNodeID, field.NodeID, optionID)
}

// setTeamField sets the team field on a project item (handles single_select and text).
func setTeamField(client *gh.Client, cfg *config.Config, db *cache.DB, projectNodeID, itemNodeID, team string) error {
	teamFieldName, _, _ := db.GetMeta("team_field")
	if teamFieldName == "" {
		teamFieldName = cfg.TeamField
	}
	teamField, err := db.FieldByName(teamFieldName)
	if err != nil || teamField == nil {
		return fmt.Errorf("team field %q not found", teamFieldName)
	}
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
			return fmt.Errorf("unknown team %q", team)
		}
		fmt.Printf("Setting team to %q...\n", team)
		return client.UpdateFieldSingleSelect(projectNodeID, itemNodeID, teamField.NodeID, optionID)
	case "text":
		fmt.Printf("Setting team to %q...\n", team)
		return client.UpdateFieldText(projectNodeID, itemNodeID, teamField.NodeID, team)
	}
	return nil
}
