package display

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/thunderkeys/project-board/internal/cache"
)

const staleThreshold = time.Hour

// WarnIfStale checks last_synced_at and prints a warning if the cache is older than 1 hour.
func WarnIfStale(db *cache.DB) {
	t, ok, err := db.LastSyncedAt()
	if err != nil || !ok {
		fmt.Println("⚠  Cache has never been synced. Run 'project-board sync' first.")
		return
	}
	age := time.Since(t)
	if age > staleThreshold {
		fmt.Printf("⚠  Cache is %s old. Run 'project-board sync' to refresh.\n", formatAge(age))
	}
}

// PrintListSection renders a sprint header followed by its items. It is meant
// for use when listing multiple sprints; the caller decides whether to print a
// blank line between sections.
func PrintListSection(items []cache.Item, sprint *cache.Sprint) {
	PrintList(items, sprint)
}

// PrintList renders the list table for a set of items and a sprint.
func PrintList(items []cache.Item, sprint *cache.Sprint) {
	if sprint != nil {
		fmt.Printf("Sprint: %s  (%s)\n\n", sprint.Title, cache.SprintDateRange(sprint))
	}

	header := fmt.Sprintf("%-6s %-38s %-12s %-12s %-12s %-12s",
		"#", "Title", "Status", "Outcome", "Sprint", "Assignee")
	fmt.Println(header)
	fmt.Println(strings.Repeat("─", len(header)))

	for _, it := range items {
		num := fmt.Sprintf("%d", it.IssueNumber)
		title := truncate(it.Title, 36)
		status := truncate(it.Status, 10)
		outcome := truncate(it.Outcome, 10)
		sprintLabel := ""
		if sprint != nil {
			sprintLabel = truncate(sprint.Title, 10)
		}
		assignee := ""
		logins := parseJSONStringArray(it.Assignees)
		if len(logins) > 0 {
			assignee = logins[0]
			if len(logins) > 1 {
				assignee += fmt.Sprintf("+%d", len(logins)-1)
			}
		}
		fmt.Printf("%-6s %-38s %-12s %-12s %-12s %-12s\n",
			num, title, status, outcome, sprintLabel, assignee)
	}

	if len(items) == 0 {
		fmt.Println("(no items)")
	}
}

// PrintTask renders full detail for a single task.
// parentEpicNum is the parent epic's issue number (0 if none).
func PrintTask(it cache.Item, sprint *cache.Sprint, parentEpicNum int) {
	fmt.Printf("#%d  %s\n", it.IssueNumber, it.Title)
	fmt.Println(strings.Repeat("─", 44))

	printField("Kind", it.Kind)
	printField("Status", it.Status)
	printField("EpicStatus", it.EpicStatus)
	printField("Outcome", it.Outcome)
	if parentEpicNum > 0 {
		printField("Epic", fmt.Sprintf("#%d", parentEpicNum))
	}
	if sprint != nil {
		printField("Sprint", fmt.Sprintf("%s  (%s)", sprint.Title, cache.SprintDateRange(sprint)))
	} else if it.SprintIterationID != "" {
		printField("Sprint", it.SprintIterationID)
	}
	printField("Team", it.TeamArea)
	printField("Priority", it.Priority)

	assignees := parseJSONStringArray(it.Assignees)
	if len(assignees) > 0 {
		printField("Assignees", strings.Join(assignees, ", "))
	}

	labels := parseJSONStringArray(it.Labels)
	if len(labels) > 0 {
		printField("Labels", strings.Join(labels, ", "))
	}

	printField("State", it.State)
	printField("URL", it.IssueURL)

	if it.Body != "" {
		fmt.Println()
		fmt.Println(it.Body)
	}
}

func printField(label, value string) {
	if value == "" {
		return
	}
	fmt.Printf("%-10s %s\n", label+":", value)
}

// formatAge returns a human-friendly age like "3h", "25m", "2h30m".
func formatAge(d time.Duration) string {
	d = d.Truncate(time.Minute)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 && m > 0 {
		return fmt.Sprintf("%dh%dm", h, m)
	}
	if h > 0 {
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dm", m)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}

// ParseJSONStringArray is exported for use in commands.
func ParseJSONStringArray(s string) []string {
	return parseJSONStringArray(s)
}

func parseJSONStringArray(s string) []string {
	if s == "" || s == "null" {
		return nil
	}
	var arr []string
	if err := json.Unmarshal([]byte(s), &arr); err != nil {
		return nil
	}
	return arr
}
