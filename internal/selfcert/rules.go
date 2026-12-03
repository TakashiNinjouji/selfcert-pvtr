// SPDX-License-Identifier: Apache-2.0

package selfcert

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Result values of Gemara v1.6.0 used by the rules.
const (
	NotRun      = "Not Run"
	Passed      = "Passed"
	Failed      = "Failed"
	NeedsReview = "Needs Review"
	Unknown     = "Unknown"
)

// Rule names, in the order the steps run for every requirement.
var Rules = []string{
	"maintainer-answer",
	"technical-checks",
	"project-checks",
	"reviewer-authorized",
	"review-fresh",
	"evidence-reviewed",
	"records-complete",
	"conformance-review-date",
	"standard-complete",
}

// Outcome is the result of one rule for one item.
type Outcome struct {
	Result  string
	Message string
}

// Evaluation holds the outcome of every rule for every item.
type Evaluation map[string]map[string]Outcome

// Aggregate combines rule outcomes as the Privateer SDK does: the most
// severe result, stopping at the first Failed. It also returns the rules
// that ran and the outcome that decided the result.
func Aggregate(outcomes map[string]Outcome) (string, []string, Outcome) {
	result, ran, decided := NotRun, []string{}, Outcome{Result: NotRun}
	for _, rule := range Rules {
		o, ok := outcomes[rule]
		if !ok || o.Result == NotRun {
			continue
		}
		ran = append(ran, rule)
		if severity(o.Result) > severity(result) {
			result, decided = o.Result, o
		}
		if o.Result == Failed {
			break
		}
	}
	return result, ran, decided
}

func severity(r string) int {
	switch r {
	case Failed:
		return 4
	case Unknown:
		return 3
	case NeedsReview:
		return 2
	case Passed:
		return 1
	}
	return 0
}

// RequiredEvidence returns the files a review of item must cover.
func (p *Project) RequiredEvidence(item Item) []string {
	paths := slices.Clone(item.Mapping.CandidateEvidence)
	for condition, extra := range item.Mapping.ConditionalEvidence {
		if p.Checks.Conditions[condition] {
			for _, path := range extra {
				if !slices.Contains(paths, path) {
					paths = append(paths, path)
				}
			}
		}
	}
	return paths
}

// Evaluate applies every rule to every item.
func (p *Project) Evaluate() Evaluation {
	ev := Evaluation{}
	conformance := p.conformance()
	for _, item := range p.Items {
		ev[item.ID] = p.rules(item, conformance)
	}
	// An affirmation of completeness needs every other item of its standard.
	for standard, id := range Completeness {
		if p.Reviews[id].Answer != "yes" {
			continue
		}
		var open []string
		for _, item := range p.Items {
			if item.Standard == standard && item.ID != id {
				if r, _, _ := Aggregate(ev[item.ID]); r != Passed {
					open = append(open, item.ID)
				}
			}
		}
		o := Outcome{Passed, "All other items of ISO/IEC " + standard + " are Passed"}
		if len(open) > 0 {
			o = Outcome{NeedsReview, fmt.Sprintf("Other checklist items not satisfied: %d", len(open))}
		}
		ev[id]["standard-complete"] = o
	}
	return ev
}

func (p *Project) rules(item Item, conformance map[string]any) map[string]Outcome {
	out := map[string]Outcome{}
	review, answered := p.Reviews[item.ID]
	switch {
	case !answered:
		out["maintainer-answer"] = Outcome{NeedsReview, "Maintainer review pending"}
	case review.Answer == "no":
		out["maintainer-answer"] = Outcome{Failed, "Maintainer answered no"}
	default:
		out["maintainer-answer"] = Outcome{Passed, "Maintainer answered yes"}
	}

	if len(item.Checks) > 0 {
		out["technical-checks"] = p.technical(item.Checks)
	}
	if review.Answer != "yes" {
		return out
	}

	if issues := p.Checks.Items[item.ID]; len(issues) > 0 {
		out["project-checks"] = Outcome{Unknown, strings.Join(issues, "; ")}
	} else if _, ok := p.Checks.Items[item.ID]; ok {
		out["project-checks"] = Outcome{Passed, "Project-specific checks reported no issue"}
	}

	if !p.Reviewers[review.Reviewer] || strings.TrimSpace(review.Rationale) == "" {
		out["reviewer-authorized"] = Outcome{NeedsReview, "Missing authorized reviewer or rationale"}
	} else {
		out["reviewer-authorized"] = Outcome{Passed, "Reviewed by " + review.Reviewer}
	}

	out["review-fresh"] = p.fresh(review)
	required := p.RequiredEvidence(item)
	out["evidence-reviewed"] = p.evidence(review, required)
	if issues := p.recordIssues(item, required, conformance); len(issues) > 0 {
		out["records-complete"] = Outcome{NeedsReview, strings.Join(issues, "; ")}
	} else {
		out["records-complete"] = Outcome{Passed, "Cited records are complete"}
	}
	if standard, ok := DateQuestions[item.ID]; ok {
		status, msg := CheckDates(standard, conformance["reviews"], p.Today)
		if status == "PASS" {
			out["conformance-review-date"] = Outcome{Passed, msg}
		} else {
			out["conformance-review-date"] = Outcome{NeedsReview, "Completed conformance review date check: " + status + ": " + msg}
		}
	}
	return out
}

func (p *Project) technical(checks []string) Outcome {
	var failed, missing []string
	for _, name := range checks {
		code, ok := p.Technical[name]
		switch {
		case !ok || code == 127:
			missing = append(missing, name)
		case code != 0:
			failed = append(failed, fmt.Sprintf("%s exited %d", name, code))
		}
	}
	switch {
	case len(failed) > 0:
		return Outcome{Failed, "Technical check not successful: " + strings.Join(failed, ", ")}
	case len(missing) > 0:
		return Outcome{Unknown, "No technical result: " + strings.Join(missing, ", ")}
	}
	return Outcome{Passed, "Technical checks passed: " + strings.Join(checks, ", ")}
}

func (p *Project) fresh(r Review) Outcome {
	at, err := parseDate(r.ReviewedAt)
	if err != nil {
		return Outcome{NeedsReview, "Invalid review date"}
	}
	days := int(p.Today.Sub(at).Hours() / 24)
	if days < 0 || days > p.MaxAgeDays {
		return Outcome{NeedsReview, "Review future-dated or older than " + strconv.Itoa(p.MaxAgeDays) + " days"}
	}
	return Outcome{Passed, "Reviewed on " + r.ReviewedAt}
}

func (p *Project) evidence(r Review, required []string) Outcome {
	var issues []string
	if len(r.Evidence) == 0 {
		issues = append(issues, "Missing reviewed evidence")
	}
	out := filepath.Join(p.Root, filepath.FromSlash(p.Config.Output))
	excluded := filepath.Join(p.Root, filepath.FromSlash(p.Config.Reviews))
	reviewed := map[string]bool{}
	for _, e := range r.Evidence {
		path := filepath.Join(p.Root, filepath.FromSlash(e.Path))
		rel, err := filepath.Rel(p.Root, path)
		info, statErr := os.Stat(path)
		switch {
		case err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)),
			within(out, path), statErr != nil, statErr == nil && !info.Mode().IsRegular(), path == excluded:
			issues = append(issues, "Invalid evidence: Not a durable repository evidence file: "+e.Path)
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			issues = append(issues, "Invalid evidence: "+err.Error())
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != e.SHA256 {
			issues = append(issues, "Invalid evidence: Digest mismatch: "+e.Path)
			continue
		}
		reviewed[filepath.ToSlash(rel)] = true
	}
	for _, path := range required {
		if !reviewed[path] {
			issues = append(issues, "Required candidate evidence not reviewed")
			break
		}
	}
	for _, path := range required {
		issues = append(issues, p.Checks.Evidence[path]...)
	}
	if len(issues) > 0 {
		return Outcome{NeedsReview, strings.Join(issues, "; ")}
	}
	return Outcome{Passed, "Reviewed digests match the current files"}
}

func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (p *Project) conformance() map[string]any {
	if p.Config.Records.Conformance == "" {
		return map[string]any{}
	}
	v, err := p.Read(p.Config.Records.Conformance)
	m, ok := v.(map[string]any)
	if err != nil || !ok {
		return map[string]any{}
	}
	return m
}

func (p *Project) recordIssues(item Item, cited []string, conformance map[string]any) []string {
	var issues []string
	records := p.Config.Records
	if records.Participants != "" && slices.Contains(cited, records.Participants) {
		v, err := p.Read(records.Participants)
		list, _ := field(v, "participants").([]any)
		complete := err == nil && len(list) > 0
		for _, x := range list {
			for _, k := range []string{"competenceAssessment", "awarenessAcknowledgement", "resourceAssessment"} {
				if !truthy(field(x, k)) {
					complete = false
				}
			}
		}
		if !complete {
			issues = append(issues, "Participant records incomplete")
		}
	}
	for _, name := range records.Operational {
		if !slices.Contains(cited, name) {
			continue
		}
		v, err := p.Read(name)
		record, _ := v.(map[string]any)
		if fields, ok := item.Mapping.RecordRequirements[name]; ok {
			for _, f := range fields {
				if err != nil || !truthy(record[f]) {
					issues = append(issues, "Required record field is empty: "+filepath.Base(name)+"#"+f)
				}
			}
		} else if err != nil || !anyTruthy(record) {
			issues = append(issues, "Operational record is an empty template: "+filepath.Base(name))
		}
	}
	if records.Conformance != "" && slices.Contains(cited, records.Conformance) {
		if !hasStandard(conformance["reviews"], item.Standard) {
			issues = append(issues, "Standard-specific review missing")
		}
		if Completeness[item.Standard] == item.ID && !hasStandard(conformance["affirmations"], item.Standard) {
			issues = append(issues, "Explicit affirmation missing")
		}
	}
	return issues
}

func field(v any, key string) any {
	m, _ := v.(map[string]any)
	return m[key]
}

// truthy follows Python truthiness for decoded JSON values.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

func anyTruthy(m map[string]any) bool {
	for _, v := range m {
		if truthy(v) {
			return true
		}
	}
	return false
}

func pyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func hasStandard(records any, standard string) bool {
	list, ok := records.([]any)
	if !ok {
		return false
	}
	for _, r := range list {
		if m, ok := r.(map[string]any); ok && pyString(m["standard"]) == standard {
			return true
		}
	}
	return false
}
