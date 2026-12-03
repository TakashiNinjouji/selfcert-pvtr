// SPDX-License-Identifier: Apache-2.0

package selfcert

import (
	"strings"
	"time"
)

// DateQuestions are the two questions whose latest completed program
// conformance review must fall within the 18 calendar months before the
// evaluation date, the rule of ISO/IEC 18974 Q35 applied to both standards.
var DateQuestions = map[string]string{"OC-5230-34": "5230", "OC-18974-35": "18974"}

func parseDate(s string) (time.Time, error) {
	return time.Parse(time.DateOnly, s)
}

// shiftMonths moves a date by whole calendar months, clamping the day to
// the end of the resulting month.
func shiftMonths(t time.Time, months int) time.Time {
	total := t.Year()*12 + int(t.Month()) - 1 + months
	year, month := total/12, time.Month(total%12+1)
	last := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(year, month, min(t.Day(), last), 0, 0, 0, 0, time.UTC)
}

// CheckDates returns PASS, FAIL or UNKNOWN for the completed review history
// of a standard, with the reasons.
func CheckDates(standard string, records any, asOf time.Time) (string, string) {
	var issues []string
	list, ok := records.([]any)
	if !ok {
		issues = append(issues, "The completed review history is missing or malformed")
	}
	var latest time.Time
	found, invalid := false, false
	for _, r := range list {
		m, ok := r.(map[string]any)
		if !ok {
			issues = append(issues, "A review history entry is malformed")
			invalid = true
			continue
		}
		if pyString(m["standard"]) != standard || m["status"] != "completed" {
			continue
		}
		raw, _ := m["reviewedAt"].(string)
		at, err := parseDate(raw)
		if err != nil || at.After(asOf) {
			issues = append(issues, "A completed record has a missing, invalid or future completion date")
			invalid = true
			continue
		}
		if !found || at.After(latest) {
			latest, found = at, true
		}
	}
	if !ok {
		invalid = true
	}
	if !found {
		issues = append(issues, "No completed review date for this standard")
	}
	switch {
	case !found || invalid:
		return "UNKNOWN", strings.Join(issues, "; ")
	case latest.Before(shiftMonths(asOf, -18)):
		return "FAIL", "The latest completed review is older than 18 months"
	}
	return "PASS", "Latest completed review on " + latest.Format(time.DateOnly)
}
