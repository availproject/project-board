package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
	"github.com/thunderkeys/project-board/internal/cache"
	"github.com/thunderkeys/project-board/internal/config"
	"github.com/thunderkeys/project-board/internal/display"
)

var listCmd = &cobra.Command{
	Use:   "list [team] [sprint]",
	Short: "List items for a team's sprint",
	Long: `List items for a team's current sprint (or another sprint).

Examples:
  project-board list
  project-board list 'Engineering'
  project-board list 'Engineering' next
  project-board list 'Engineering' current+2
  project-board list 'Engineering' previous`,
	Args: cobra.MaximumNArgs(2),
	RunE: runList,
}

func init() {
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

	// Determine sprint offset.
	sprintArg := "current"
	if len(args) >= 2 {
		sprintArg = args[1]
	}
	offset, err := cache.ParseSprintArg(sprintArg)
	if err != nil {
		return err
	}

	sprint, err := db.ResolveSprintByOffset(time.Now(), offset)
	if err != nil {
		return err
	}

	items, err := db.ItemsForTeamSprint(team, sprint.IterationID)
	if err != nil {
		return fmt.Errorf("querying items: %w", err)
	}

	display.PrintList(items, sprint)
	return nil
}
