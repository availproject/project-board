package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/thunderkeys/project-board/internal/cache"
	"github.com/thunderkeys/project-board/internal/config"
	"github.com/thunderkeys/project-board/internal/display"
)

var listAllSprints bool

var listCmd = &cobra.Command{
	Use:   "slices [team] [sprint]",
	Short: "List slices for a team's sprint",
	Long: `List slices for a team's current sprint (or another sprint).

Examples:
  project-board slices
  project-board slices 'Engineering'
  project-board slices 'Engineering' next
  project-board slices 'Engineering' current+2
  project-board slices 'Engineering' previous
  project-board slices 'Engineering' '<current'
  project-board slices 'Engineering' '<=current'
  project-board slices 'Engineering' '>=current'
  project-board slices --all`,
	Args:    cobra.MaximumNArgs(2),
	RunE:    runList,
	GroupID: "work",
}

func init() {
	listCmd.Flags().BoolVar(&listAllSprints, "all", false, "list all sprints")
	rootCmd.AddCommand(listCmd)
}

func runList(cmd *cobra.Command, args []string) error {
	cfg, err := config.Load()
	if err != nil {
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

	display.WarnIfStale(db)

	// Determine team.
	team := cfg.DefaultTeam
	if len(args) >= 1 {
		team = args[0]
	}
	if team == "" {
		return fmt.Errorf("set default_team in ~/.config/project-board/config.yaml or pass a team argument")
	}

	// Determine sprint query.
	sprintArg := "current"
	if listAllSprints {
		sprintArg = "all"
	} else if len(args) >= 2 {
		sprintArg = args[1]
	}

	q, err := cache.ParseSprintQuery(sprintArg)
	if err != nil {
		return err
	}

	sprints, err := db.ResolveSprintsByQuery(time.Now(), q)
	if err != nil {
		return err
	}

	if len(sprints) == 0 {
		fmt.Println("(no sprints matched)")
		return nil
	}

	first := true
	for _, sprint := range sprints {
		s := sprint // copy for pointer
		// Get all items for the team/sprint, then filter to Kind=Slice
		allItems, err := db.ItemsForTeamSprint(team, s.IterationID)
		if err != nil {
			return fmt.Errorf("querying items: %w", err)
		}
		var items []cache.Item
		for _, it := range allItems {
			if it.Kind == "" || it.Kind == "Slice" {
				items = append(items, it)
			}
		}
		if len(items) == 0 {
			continue
		}
		if !first {
			fmt.Println()
		}
		display.PrintListSection(items, &s)
		first = false
	}
	if first {
		fmt.Println("(no items)")
	}
	return nil
}
