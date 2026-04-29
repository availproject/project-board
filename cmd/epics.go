package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/thunderkeys/project-board/internal/cache"
	"github.com/thunderkeys/project-board/internal/config"
	"github.com/thunderkeys/project-board/internal/display"
)

var (
	epicsStatusFilter string
	epicsAll          bool
)

var epicsCmd = &cobra.Command{
	Use:     "epics [team]",
	Short:   "List epics for a team",
	GroupID: "work",
	Args:    cobra.MaximumNArgs(1),
	RunE:    runEpics,
}

func init() {
	epicsCmd.Flags().StringVar(&epicsStatusFilter, "status", "", "Filter by EpicStatus (Active, Paused, Shipped)")
	epicsCmd.Flags().BoolVar(&epicsAll, "all", false, "Show all epics regardless of status")
	rootCmd.AddCommand(epicsCmd)
}

func runEpics(cmd *cobra.Command, args []string) error {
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

	team := cfg.DefaultTeam
	if len(args) >= 1 {
		team = args[0]
	}

	items, err := db.ItemsForTeamKind(team, "Epic")
	if err != nil {
		return fmt.Errorf("querying epics: %w", err)
	}

	// Filter by EpicStatus.
	var filtered []cache.Item
	for _, it := range items {
		if epicsAll {
			filtered = append(filtered, it)
		} else if epicsStatusFilter != "" {
			if strings.EqualFold(it.EpicStatus, epicsStatusFilter) {
				filtered = append(filtered, it)
			}
		} else {
			// Default: show only Active.
			if strings.EqualFold(it.EpicStatus, "Active") || it.EpicStatus == "" {
				filtered = append(filtered, it)
			}
		}
	}

	if len(filtered) == 0 {
		fmt.Println("(no epics)")
		return nil
	}

	// Print table.
	header := fmt.Sprintf("%-6s %-42s %-12s %-12s", "#", "Title", "EpicStatus", "Assignee")
	fmt.Println(header)
	fmt.Println(strings.Repeat("─", len(header)))
	for _, it := range filtered {
		num := fmt.Sprintf("%d", it.IssueNumber)
		title := truncateStr(it.Title, 40)
		epicStatus := truncateStr(it.EpicStatus, 10)
		assignee := ""
		logins := display.ParseJSONStringArray(it.Assignees)
		if len(logins) > 0 {
			assignee = logins[0]
			if len(logins) > 1 {
				assignee += fmt.Sprintf("+%d", len(logins)-1)
			}
		}
		fmt.Printf("%-6s %-42s %-12s %-12s\n", num, title, epicStatus, assignee)
	}
	return nil
}

func truncateStr(s string, n int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}
