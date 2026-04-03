package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/thunderkeys/project-board/internal/cache"
	"github.com/thunderkeys/project-board/internal/config"
	"github.com/thunderkeys/project-board/internal/display"
	gh "github.com/thunderkeys/project-board/internal/github"
)

var (
	flagSetTitle  string
	flagSetStatus string
	flagSetSprint string
	flagSetBody   string
	flagClose     bool
	flagReopen    bool
)

var taskCmd = &cobra.Command{
	Use:   "task <issue-number>",
	Short: "Show or update a task by issue number",
	Long: `Show full details for a task, or update its fields.

Examples:
  project-board task 42
  project-board task 42 --set-title "New title"
  project-board task 42 --set-status "In Progress"
  project-board task 42 --set-sprint next
  project-board task 42 --set-sprint current+2
  project-board task 42 --set-body "New description"
  project-board task 42 --close
  project-board task 42 --reopen`,
	Args: cobra.ExactArgs(1),
	RunE: runTask,
}

func init() {
	taskCmd.Flags().StringVar(&flagSetTitle, "set-title", "", "Update the issue title")
	taskCmd.Flags().StringVar(&flagSetStatus, "set-status", "", "Update the status field")
	taskCmd.Flags().StringVar(&flagSetSprint, "set-sprint", "", "Update the sprint (current, next, previous, current+N)")
	taskCmd.Flags().StringVar(&flagSetBody, "set-body", "", "Update the issue body")
	taskCmd.Flags().BoolVar(&flagClose, "close", false, "Close the issue")
	taskCmd.Flags().BoolVar(&flagReopen, "reopen", false, "Reopen the issue")
	rootCmd.AddCommand(taskCmd)
}

func runTask(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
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

	// Parse issue number.
	var issueNum int
	if _, err := fmt.Sscanf(args[0], "%d", &issueNum); err != nil {
		return fmt.Errorf("invalid issue number: %q", args[0])
	}

	// Check for any mutation flags.
	isMutation := flagSetTitle != "" || flagSetStatus != "" || flagSetSprint != "" ||
		flagSetBody != "" || flagClose || flagReopen

	if isMutation {
		return runTaskMutation(cfg, db, issueNum)
	}

	// Read-only display.
	display.WarnIfStale(db)
	return runTaskDisplay(db, issueNum)
}

func runTaskDisplay(db *cache.DB, issueNum int) error {
	it, err := db.ItemByNumber(issueNum)
	if err != nil {
		return fmt.Errorf("looking up item: %w", err)
	}
	if it == nil {
		return fmt.Errorf("issue #%d not found in cache; run 'project-board sync'", issueNum)
	}

	var sprint *cache.Sprint
	if it.SprintIterationID != "" {
		sprint, err = db.SprintByIterationID(it.SprintIterationID)
		if err != nil {
			return err
		}
	}

	display.PrintTask(*it, sprint)
	return nil
}

func runTaskMutation(cfg *config.Config, db *cache.DB, issueNum int) error {
	it, err := db.ItemByNumber(issueNum)
	if err != nil {
		return fmt.Errorf("looking up item: %w", err)
	}
	if it == nil {
		return fmt.Errorf("issue #%d not found in cache; run 'project-board sync'", issueNum)
	}

	projectNodeID, _, err := db.GetMeta("project_node_id")
	if err != nil || projectNodeID == "" {
		return fmt.Errorf("project node ID not found; run 'project-board sync' first")
	}

	client := gh.NewClient(cfg.GitHubToken)

	if flagSetTitle != "" {
		fmt.Printf("Updating title to %q...\n", flagSetTitle)
		if err := client.UpdateIssue(it.IssueNodeID, flagSetTitle, "", ""); err != nil {
			return fmt.Errorf("updating title: %w", err)
		}
		if err := db.UpdateItemTitle(it.ItemNodeID, flagSetTitle); err != nil {
			return err
		}
		fmt.Println("Title updated.")
	}

	if flagSetBody != "" {
		fmt.Println("Updating body...")
		if err := client.UpdateIssue(it.IssueNodeID, "", flagSetBody, ""); err != nil {
			return fmt.Errorf("updating body: %w", err)
		}
		if err := db.UpdateItemBody(it.ItemNodeID, flagSetBody); err != nil {
			return err
		}
		fmt.Println("Body updated.")
	}

	if flagSetStatus != "" {
		fmt.Printf("Updating status to %q...\n", flagSetStatus)
		statusField, err := db.FieldByName("Status")
		if err != nil || statusField == nil {
			return fmt.Errorf("status field not found in cache; run 'project-board sync'")
		}
		// Find the option ID for the desired status name.
		optionID := ""
		for _, opt := range statusField.Options {
			if strings.EqualFold(opt.Name, flagSetStatus) {
				optionID = opt.OptionID
				break
			}
		}
		if optionID == "" {
			names := make([]string, len(statusField.Options))
			for i, o := range statusField.Options {
				names[i] = o.Name
			}
			return fmt.Errorf("unknown status %q; available: %s", flagSetStatus, strings.Join(names, ", "))
		}
		if err := client.UpdateFieldSingleSelect(projectNodeID, it.ItemNodeID, statusField.NodeID, optionID); err != nil {
			return fmt.Errorf("updating status: %w", err)
		}
		if err := db.UpdateItemStatus(it.ItemNodeID, flagSetStatus, optionID); err != nil {
			return err
		}
		fmt.Println("Status updated.")
	}

	if flagSetSprint != "" {
		fmt.Printf("Updating sprint to %q...\n", flagSetSprint)
		offset, err := cache.ParseSprintArg(flagSetSprint)
		if err != nil {
			return err
		}
		sprint, err := db.ResolveSprintByOffset(time.Now(), offset)
		if err != nil {
			return err
		}

		// Find the sprint/iteration field.
		sprintFieldName, _, _ := db.GetMeta("sprint_field")
		if sprintFieldName == "" {
			sprintFieldName = cfg.SprintField
		}
		sprintField, err := db.FieldByName(sprintFieldName)
		if err != nil || sprintField == nil {
			return fmt.Errorf("sprint field %q not found in cache; run 'project-board sync'", sprintFieldName)
		}

		if err := client.UpdateFieldIteration(projectNodeID, it.ItemNodeID, sprintField.NodeID, sprint.IterationID); err != nil {
			return fmt.Errorf("updating sprint: %w", err)
		}
		if err := db.UpdateItemSprint(it.ItemNodeID, sprint.IterationID); err != nil {
			return err
		}
		fmt.Printf("Sprint updated to %s.\n", sprint.Title)
	}

	if flagClose {
		if it.State == "CLOSED" {
			fmt.Println("Issue is already closed.")
		} else {
			fmt.Println("Closing issue...")
			if err := client.UpdateIssue(it.IssueNodeID, "", "", "CLOSED"); err != nil {
				return fmt.Errorf("closing issue: %w", err)
			}
			if err := db.UpdateItemState(it.ItemNodeID, "CLOSED"); err != nil {
				return err
			}
			fmt.Println("Issue closed.")
		}
	}

	if flagReopen {
		if it.State == "OPEN" {
			fmt.Println("Issue is already open.")
		} else {
			fmt.Println("Reopening issue...")
			if err := client.UpdateIssue(it.IssueNodeID, "", "", "OPEN"); err != nil {
				return fmt.Errorf("reopening issue: %w", err)
			}
			if err := db.UpdateItemState(it.ItemNodeID, "OPEN"); err != nil {
				return err
			}
			fmt.Println("Issue reopened.")
		}
	}

	return nil
}
