// SPDX-License-Identifier: Apache-2.0

// Package spike checks whether a Privateer plugin can evaluate
// self-assessment records against the Gemara v1.6.0 checklist catalog,
// with its requirement-to-steps table built from data at start-up.
package spike

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gemaraproj/go-gemara"
)

// Item is one entry of the evidence mapping.
type Item struct {
	ID              string   `json:"id"`
	Evidence        []string `json:"evidence"`
	TechnicalChecks []string `json:"technicalChecks"`
}

// Plan is the project data that decides which steps run.
type Plan struct {
	Reviewers        []string `json:"reviewers"`
	MaxReviewAgeDays int      `json:"maxReviewAgeDays"`
	Today            string   `json:"today"`
	Items            []Item   `json:"items"`
}

// Evidence names a reviewed file and the digest the maintainer recorded.
type Evidence struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Review is one maintainer answer.
type Review struct {
	ID         string     `json:"id"`
	Answer     string     `json:"answer"`
	Reviewer   string     `json:"reviewer"`
	ReviewedAt string     `json:"reviewedAt"`
	Rationale  string     `json:"rationale"`
	Evidence   []Evidence `json:"evidence"`
}

// Technical is one technical check result.
type Technical struct {
	ID   string `json:"id"`
	Exit int    `json:"exit"`
}

// Project is the payload the steps inspect.
type Project struct {
	Root      string
	Plan      Plan
	Reviews   map[string]Review
	Technical map[string]int
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// LoadProject reads the plan, the reviews and the technical results under root.
func LoadProject(root string) (*Project, error) {
	p := &Project{Root: root, Reviews: map[string]Review{}, Technical: map[string]int{}}
	if err := readJSON(filepath.Join(root, "plan.json"), &p.Plan); err != nil {
		return nil, fmt.Errorf("plan: %w", err)
	}
	var reviews []Review
	if err := readJSON(filepath.Join(root, "assessments.json"), &reviews); err != nil {
		return nil, fmt.Errorf("reviews: %w", err)
	}
	for _, r := range reviews {
		p.Reviews[r.ID] = r
	}
	var technical []Technical
	if err := readJSON(filepath.Join(root, "technical-results.json"), &technical); err != nil {
		return nil, fmt.Errorf("technical results: %w", err)
	}
	for _, t := range technical {
		p.Technical[t.ID] = t.Exit
	}
	return p, nil
}

func project(payload interface{}) (*Project, bool) {
	p, ok := payload.(*Project)
	return p, ok && p != nil
}

// ReviewAnswered requires an authorized yes with a rationale.
func ReviewAnswered(id string) gemara.AssessmentStep {
	return func(payload interface{}) (gemara.Result, string, gemara.ConfidenceLevel) {
		p, ok := project(payload)
		if !ok {
			return gemara.Unknown, "No project data", gemara.Undetermined
		}
		r, found := p.Reviews[id]
		switch {
		case !found || r.Answer == "" || r.Answer == "pending":
			return gemara.NeedsReview, "No maintainer answer", gemara.High
		case r.Answer == "no":
			return gemara.Failed, "Maintainer answered no", gemara.High
		case r.Answer != "yes":
			return gemara.NeedsReview, "Unrecognized answer " + r.Answer, gemara.High
		case !slices.Contains(p.Plan.Reviewers, r.Reviewer):
			return gemara.NeedsReview, "Reviewer is not authorized: " + r.Reviewer, gemara.High
		case strings.TrimSpace(r.Rationale) == "":
			return gemara.NeedsReview, "Rationale is empty", gemara.High
		}
		return gemara.Passed, "Authorized yes by " + r.Reviewer, gemara.High
	}
}

// ReviewFresh requires a review date that is not in the future and not older than maxAgeDays.
func ReviewFresh(id string, maxAgeDays int) gemara.AssessmentStep {
	return func(payload interface{}) (gemara.Result, string, gemara.ConfidenceLevel) {
		p, ok := project(payload)
		if !ok {
			return gemara.Unknown, "No project data", gemara.Undetermined
		}
		today, err := time.Parse(time.DateOnly, p.Plan.Today)
		if err != nil {
			return gemara.Unknown, "No evaluation date", gemara.Undetermined
		}
		at, err := time.Parse(time.DateOnly, p.Reviews[id].ReviewedAt)
		switch {
		case err != nil:
			return gemara.NeedsReview, "No review date", gemara.High
		case at.After(today):
			return gemara.NeedsReview, "Review date is in the future", gemara.High
		case today.Sub(at) > time.Duration(maxAgeDays)*24*time.Hour:
			return gemara.NeedsReview, fmt.Sprintf("Review is older than %d days", maxAgeDays), gemara.High
		}
		return gemara.Passed, "Reviewed on " + at.Format(time.DateOnly), gemara.High
	}
}

// EvidenceDigestsMatch requires every listed file to be reviewed with its current SHA-256.
func EvidenceDigestsMatch(id string, paths []string) gemara.AssessmentStep {
	return func(payload interface{}) (gemara.Result, string, gemara.ConfidenceLevel) {
		p, ok := project(payload)
		if !ok {
			return gemara.Unknown, "No project data", gemara.Undetermined
		}
		recorded := map[string]string{}
		for _, e := range p.Reviews[id].Evidence {
			recorded[e.Path] = e.SHA256
		}
		var issues []string
		for _, path := range paths {
			data, err := os.ReadFile(filepath.Join(p.Root, path))
			if err != nil {
				issues = append(issues, "missing "+path)
				continue
			}
			sum := sha256.Sum256(data)
			if recorded[path] != hex.EncodeToString(sum[:]) {
				issues = append(issues, "not reviewed in its current form: "+path)
			}
		}
		if len(issues) > 0 {
			return gemara.NeedsReview, strings.Join(issues, "; "), gemara.High
		}
		return gemara.Passed, "Reviewed digests match " + strings.Join(paths, ", "), gemara.High
	}
}

// TechnicalResultPassed requires the named technical check to have exited 0.
func TechnicalResultPassed(check string) gemara.AssessmentStep {
	return func(payload interface{}) (gemara.Result, string, gemara.ConfidenceLevel) {
		p, ok := project(payload)
		if !ok {
			return gemara.Unknown, "No project data", gemara.Undetermined
		}
		code, found := p.Technical[check]
		switch {
		case !found || code == 127:
			return gemara.Unknown, "No result for check " + check, gemara.Undetermined
		case code != 0:
			return gemara.Failed, fmt.Sprintf("Check %s exited %d", check, code), gemara.High
		}
		return gemara.Passed, "Check " + check + " passed", gemara.High
	}
}

// BuildSteps turns the plan into the requirement-to-steps table the SDK expects.
func BuildSteps(plan Plan) map[string][]gemara.AssessmentStep {
	steps := map[string][]gemara.AssessmentStep{}
	for _, item := range plan.Items {
		list := []gemara.AssessmentStep{
			ReviewAnswered(item.ID),
			ReviewFresh(item.ID, plan.MaxReviewAgeDays),
			EvidenceDigestsMatch(item.ID, item.Evidence),
		}
		for _, check := range item.TechnicalChecks {
			list = append(list, TechnicalResultPassed(check))
		}
		steps[item.ID+"-01"] = list
	}
	return steps
}
