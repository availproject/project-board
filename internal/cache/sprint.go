package cache

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ParseSprintArg parses a sprint argument like "current", "next", "previous",
// "current+2", "current-1" and returns an integer offset from "current".
func ParseSprintArg(arg string) (int, error) {
	arg = strings.TrimSpace(arg)
	switch arg {
	case "", "current":
		return 0, nil
	case "next":
		return 1, nil
	case "previous":
		return -1, nil
	}
	if strings.HasPrefix(arg, "current+") {
		n, err := strconv.Atoi(arg[8:])
		if err != nil {
			return 0, fmt.Errorf("invalid sprint argument %q", arg)
		}
		return n, nil
	}
	if strings.HasPrefix(arg, "current-") {
		n, err := strconv.Atoi(arg[8:])
		if err != nil {
			return 0, fmt.Errorf("invalid sprint argument %q", arg)
		}
		return -n, nil
	}
	return 0, fmt.Errorf("invalid sprint argument %q (use: current, next, previous, current+N, current-N)", arg)
}

// ResolveSprintByOffset finds the sprint at the given offset relative to the
// current sprint. Offset 0 = current, +1 = next, -1 = previous, etc.
// Returns an error if today falls in no sprint for offset 0 or if the offset
// is out of bounds.
func (d *DB) ResolveSprintByOffset(today time.Time, offset int) (*Sprint, error) {
	sprints, err := d.AllSprints()
	if err != nil {
		return nil, err
	}
	if len(sprints) == 0 {
		return nil, fmt.Errorf("no sprints found in cache; run 'project-board sync' first")
	}

	// Find the current sprint index: today >= start_date AND today < start_date + duration_days
	currentIdx := -1
	for i, s := range sprints {
		start, err := time.Parse("2006-01-02", s.StartDate)
		if err != nil {
			continue
		}
		end := start.AddDate(0, 0, s.DurationDays)
		if !today.Before(start) && today.Before(end) {
			currentIdx = i
			break
		}
	}

	if currentIdx == -1 {
		// No sprint contains today. For offset 0, find the nearest upcoming sprint.
		for i, s := range sprints {
			start, err := time.Parse("2006-01-02", s.StartDate)
			if err != nil {
				continue
			}
			if start.After(today) {
				currentIdx = i
				break
			}
		}
		// If still not found, use the last sprint.
		if currentIdx == -1 {
			currentIdx = len(sprints) - 1
		}
	}

	targetIdx := currentIdx + offset
	if targetIdx < 0 || targetIdx >= len(sprints) {
		return nil, fmt.Errorf("sprint not found (offset out of range)")
	}
	result := sprints[targetIdx]
	return &result, nil
}

// SprintDateRange returns a human-readable date range string like "Mar 23 – Apr 6".
func SprintDateRange(s *Sprint) string {
	start, err := time.Parse("2006-01-02", s.StartDate)
	if err != nil {
		return ""
	}
	end := start.AddDate(0, 0, s.DurationDays-1)
	startStr := start.Format("Jan 2")
	endStr := end.Format("Jan 2")
	return startStr + " \u2013 " + endStr
}
