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
	flagSetTitle      string
	flagSetStatus     string
	flagSetSprint     string
	flagSetBody       string
	flagClose         bool
	flagReopen        bool
	flagSetOutcome    string
	flagSetEpicStatus string
	flagSetEpic       int
	flagClearSprint   bool
	flagClearKind     bool
	flagClearOutcome  bool
	flagClearEpic     bool
)

var showCmd = &cobra.Command{
	Use:     "show <issue-number>",
	Short:   "Show or update an epic or slice",
	GroupID: "work",
	Long: `Show full details for an epic or slice, or update its fields.

Examples:
  project-board show 42
  project-board show 42 --set-title "New title"
  project-board show 42 --set-status "In Progress"
  project-board show 42 --set-sprint next
  project-board show 42 --set-outcome "Done"
  project-board show 42 --set-epic-status "Shipped"
  project-board show 42 --close`,
	Args: cobra.ExactArgs(1),
	RunE: runShow,
}

func init() {
	showCmd.Flags().StringVar(&flagSetTitle, "set-title", "", "Update the issue title")
	showCmd.Flags().StringVar(&flagSetStatus, "set-status", "", "Update the status field")
	showCmd.Flags().StringVar(&flagSetSprint, "set-sprint", "", "Update the sprint (current, next, previous, current+N)")
	showCmd.Flags().StringVar(&flagSetBody, "set-body", "", "Update the issue body")
	showCmd.Flags().BoolVar(&flagClose, "close", false, "Close the issue")
	showCmd.Flags().BoolVar(&flagReopen, "reopen", false, "Reopen the issue")
	showCmd.Flags().StringVar(&flagSetOutcome, "set-outcome", "", "Update the outcome field (slices)")
	showCmd.Flags().StringVar(&flagSetEpicStatus, "set-epic-status", "", "Update the epic status (epics)")
	showCmd.Flags().IntVar(&flagSetEpic, "set-epic", 0, "Set parent epic by issue number (slices only)")
	showCmd.Flags().BoolVar(&flagClearEpic, "clear-epic", false, "Remove the parent epic relationship")
	showCmd.Flags().BoolVar(&flagClearSprint, "clear-sprint", false, "Remove the sprint field value")
	showCmd.Flags().BoolVar(&flagClearKind, "clear-kind", false, "Remove the Kind field value")
	showCmd.Flags().BoolVar(&flagClearOutcome, "clear-outcome", false, "Remove the Outcome field value")
	rootCmd.AddCommand(showCmd)
}

func runShow(cmd *cobra.Command, args []string) error {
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

	var issueNum int
	if _, err := fmt.Sscanf(args[0], "%d", &issueNum); err != nil {
		return fmt.Errorf("invalid issue number: %q", args[0])
	}

	isMutation := flagSetTitle != "" || flagSetStatus != "" || flagSetSprint != "" ||
		flagSetBody != "" || flagClose || flagReopen || flagSetOutcome != "" || flagSetEpicStatus != "" ||
		flagSetEpic > 0 || flagClearSprint || flagClearKind || flagClearOutcome || flagClearEpic

	if isMutation {
		return runShowMutation(cfg, db, issueNum)
	}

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

	parentEpicNum := 0
	if it.ParentIssueNodeID != "" {
		parent, _ := db.ItemByIssueNodeID(it.ParentIssueNodeID)
		if parent != nil {
			parentEpicNum = parent.IssueNumber
		}
	}
	display.PrintTask(*it, sprint, parentEpicNum)

	if it.Kind == "Epic" {
		slices, err := db.SlicesByParent(it.IssueNodeID)
		if err != nil {
			return fmt.Errorf("querying slices: %w", err)
		}
		fmt.Println()
		display.PrintList(slices, nil)
	}

	return nil
}

func runShowMutation(cfg *config.Config, db *cache.DB, issueNum int) error {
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
		if it.Kind == "Epic" {
			fmt.Println("Warning: epics don't have sprints; skipping --set-sprint.")
		} else {
			fmt.Printf("Updating sprint to %q...\n", flagSetSprint)
			offset, err := cache.ParseSprintArg(flagSetSprint)
			if err != nil {
				return err
			}
			sprint, err := db.ResolveSprintByOffset(time.Now(), offset)
			if err != nil {
				return err
			}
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
	}

	if flagSetOutcome != "" {
		fmt.Printf("Updating outcome to %q...\n", flagSetOutcome)
		outcomeField, err := db.FieldByName("Outcome")
		if err != nil || outcomeField == nil {
			return fmt.Errorf("outcome field not found in cache; run 'project-board sync'")
		}
		optionID := ""
		for _, opt := range outcomeField.Options {
			if strings.EqualFold(opt.Name, flagSetOutcome) {
				optionID = opt.OptionID
				break
			}
		}
		if optionID == "" {
			names := make([]string, len(outcomeField.Options))
			for i, o := range outcomeField.Options {
				names[i] = o.Name
			}
			return fmt.Errorf("unknown outcome %q; available: %s", flagSetOutcome, strings.Join(names, ", "))
		}
		if err := client.UpdateFieldSingleSelect(projectNodeID, it.ItemNodeID, outcomeField.NodeID, optionID); err != nil {
			return fmt.Errorf("updating outcome: %w", err)
		}
		if err := db.UpdateItemOutcome(it.ItemNodeID, flagSetOutcome); err != nil {
			return err
		}
		fmt.Println("Outcome updated.")
	}

	if flagSetEpicStatus != "" {
		fmt.Printf("Updating epic status to %q...\n", flagSetEpicStatus)
		epicStatusField, err := db.FieldByName("EpicStatus")
		if err != nil || epicStatusField == nil {
			return fmt.Errorf("EpicStatus field not found in cache; run 'project-board sync'")
		}
		optionID := ""
		for _, opt := range epicStatusField.Options {
			if strings.EqualFold(opt.Name, flagSetEpicStatus) {
				optionID = opt.OptionID
				break
			}
		}
		if optionID == "" {
			names := make([]string, len(epicStatusField.Options))
			for i, o := range epicStatusField.Options {
				names[i] = o.Name
			}
			return fmt.Errorf("unknown epic status %q; available: %s", flagSetEpicStatus, strings.Join(names, ", "))
		}
		if err := client.UpdateFieldSingleSelect(projectNodeID, it.ItemNodeID, epicStatusField.NodeID, optionID); err != nil {
			return fmt.Errorf("updating epic status: %w", err)
		}
		if err := db.UpdateItemEpicStatus(it.ItemNodeID, flagSetEpicStatus); err != nil {
			return err
		}
		fmt.Println("Epic status updated.")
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

	if flagClearEpic {
		if it.ParentIssueNodeID == "" {
			fmt.Println("No parent epic set; nothing to clear.")
		} else {
			parent, err := db.ItemByIssueNodeID(it.ParentIssueNodeID)
			if err != nil {
				return fmt.Errorf("looking up parent: %w", err)
			}
			if parent == nil {
				return fmt.Errorf("parent issue not found in cache; run 'project-board sync'")
			}
			fmt.Printf("Removing from parent epic #%d...\n", parent.IssueNumber)
			if err := client.RemoveSubIssue(parent.IssueNodeID, it.IssueNodeID); err != nil {
				return fmt.Errorf("removing parent epic: %w", err)
			}
			if err := db.UpdateItemParent(it.ItemNodeID, ""); err != nil {
				return err
			}
			fmt.Println("Parent epic cleared.")
		}
	}

	if flagClearSprint {
		sprintFieldName, _, _ := db.GetMeta("sprint_field")
		if sprintFieldName == "" {
			sprintFieldName = cfg.SprintField
		}
		sprintField, err := db.FieldByName(sprintFieldName)
		if err != nil || sprintField == nil {
			return fmt.Errorf("sprint field not found in cache; run 'project-board sync'")
		}
		fmt.Println("Clearing sprint...")
		if err := client.ClearProjectField(projectNodeID, it.ItemNodeID, sprintField.NodeID); err != nil {
			return fmt.Errorf("clearing sprint: %w", err)
		}
		if err := db.UpdateItemSprint(it.ItemNodeID, ""); err != nil {
			return err
		}
		fmt.Println("Sprint cleared.")
	}

	if flagClearKind {
		kindField, err := db.FieldByName("Kind")
		if err != nil || kindField == nil {
			return fmt.Errorf("Kind field not found in cache; run 'project-board sync'")
		}
		fmt.Println("Clearing Kind...")
		if err := client.ClearProjectField(projectNodeID, it.ItemNodeID, kindField.NodeID); err != nil {
			return fmt.Errorf("clearing Kind: %w", err)
		}
		if err := db.UpdateItemKind(it.ItemNodeID, ""); err != nil {
			return err
		}
		fmt.Println("Kind cleared.")
	}

	if flagClearOutcome {
		outcomeField, err := db.FieldByName("Outcome")
		if err != nil || outcomeField == nil {
			return fmt.Errorf("Outcome field not found in cache; run 'project-board sync'")
		}
		fmt.Println("Clearing Outcome...")
		if err := client.ClearProjectField(projectNodeID, it.ItemNodeID, outcomeField.NodeID); err != nil {
			return fmt.Errorf("clearing Outcome: %w", err)
		}
		if err := db.UpdateItemOutcome(it.ItemNodeID, ""); err != nil {
			return err
		}
		fmt.Println("Outcome cleared.")
	}

	if flagSetEpic > 0 {
		if it.Kind == "Epic" {
			fmt.Println("Warning: cannot set parent epic on an epic; skipping.")
		} else {
			// Look up the epic to get its issue node ID for the cache.
			epic, err := db.ItemByNumber(flagSetEpic)
			if err != nil {
				return fmt.Errorf("looking up epic #%d: %w", flagSetEpic, err)
			}
			if epic == nil {
				return fmt.Errorf("epic #%d not found in cache; run 'project-board sync'", flagSetEpic)
			}

			fmt.Printf("Setting parent epic to #%d...\n", flagSetEpic)
			if err := client.AddSubIssue(epic.IssueNodeID, it.IssueNodeID, true); err != nil {
				return fmt.Errorf("setting parent epic: %w", err)
			}
			if err := db.UpdateItemParent(it.ItemNodeID, epic.IssueNodeID); err != nil {
				return err
			}
			fmt.Printf("Parent epic set to #%d.\n", flagSetEpic)
		}
	}

	return nil
}
