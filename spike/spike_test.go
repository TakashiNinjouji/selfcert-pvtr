// SPDX-License-Identifier: Apache-2.0

package spike

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/goccy/go-yaml"
	"github.com/privateerproj/privateer-sdk/config"
	"github.com/privateerproj/privateer-sdk/pluginkit"
	"github.com/spf13/viper"
)

//go:embed catalogs
var catalogs embed.FS

const catalogID = "OPENCHAIN-SELFCERT"

// Question 1: can the SDK decode the Gemara v1.6.0 checklist catalog?
func TestSDKReadsChecklistCatalog(t *testing.T) {
	data, err := catalogs.ReadFile("catalogs/openchain-checklist-controls.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := pluginkit.ParseCatalog(data)
	if err != nil {
		t.Fatalf("ParseCatalog: %v", err)
	}
	if catalog.Metadata.Id != catalogID {
		t.Errorf("metadata.id = %q", catalog.Metadata.Id)
	}
	t.Logf("gemara-version in file %q, go-gemara schema %q", catalog.Metadata.GemaraVersion, gemara.SchemaVersion)
	if len(catalog.Controls) != 69 {
		t.Fatalf("controls = %d, want 69", len(catalog.Controls))
	}
	for _, c := range catalog.Controls {
		if len(c.AssessmentRequirements) != 1 || c.AssessmentRequirements[0].Id != c.Id+"-01" {
			t.Errorf("%s: unexpected assessment requirements", c.Id)
		}
		if len(c.Guidelines) != 1 || len(c.Guidelines[0].Entries) != 1 {
			t.Errorf("%s: guideline mapping not decoded", c.Id)
		}
	}
	// Report which top-level and control keys survive a round trip.
	out, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	var original, decoded map[string]any
	_ = json.Unmarshal(data, &original)
	_ = json.Unmarshal(out, &decoded)
	firstKeys := func(doc map[string]any) []string {
		var keys []string
		for k := range doc["controls"].([]any)[0].(map[string]any) {
			keys = append(keys, k)
		}
		return keys
	}
	t.Logf("control keys in file: %v", firstKeys(original))
	t.Logf("control keys after decode: %v", firstKeys(decoded))
}

// Question 2: can the requirement-to-steps table be built from data and run by the SDK?
func TestDataDrivenSuiteRuns(t *testing.T) {
	project, err := LoadProject("testdata/project")
	if err != nil {
		t.Fatal(err)
	}
	steps := BuildSteps(project.Plan)
	if len(steps) != len(project.Plan.Items) {
		t.Fatalf("steps for %d requirements, want %d", len(steps), len(project.Plan.Items))
	}
	// Every requirement needs at least one step, or the written log breaks the
	// Gemara schema. Items without a mapping entry still need a maintainer review.
	data, err := catalogs.ReadFile("catalogs/openchain-checklist-controls.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := pluginkit.ParseCatalog(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range catalog.Controls {
		for _, r := range c.AssessmentRequirements {
			if _, ok := steps[r.Id]; !ok {
				steps[r.Id] = []gemara.AssessmentStep{ReviewAnswered(c.Id), ReviewFresh(c.Id, project.Plan.MaxReviewAgeDays)}
			}
		}
	}

	out := t.TempDir()
	viper.Reset()
	viper.Set("service", "selfcert")
	viper.Set("write", true)
	viper.Set("write-directory", out)
	viper.Set("output", "gemara")
	viper.Set("loglevel", "error")
	viper.Set("policy.catalogs", []string{catalogID})
	viper.Set("policy.applicability", []string{"project"})

	o := &pluginkit.EvaluationOrchestrator{
		PluginName: "selfcert", PluginVersion: "spike",
		PluginUri: "https://github.com/TakashiNinjouji/selfcert-pvtr",
		Publisher: "TakashiNinjouji", License: "Apache-2.0",
	}
	if err := o.AddReferenceCatalogs("catalogs", catalogs); err != nil {
		t.Fatalf("AddReferenceCatalogs: %v", err)
	}
	o.AddLoader(func(*config.Config) (any, error) { return project, nil })
	o.AddTargetBuilder(func(*config.Config) gemara.Resource {
		return gemara.Resource{Id: "fixture-project", Name: "fixture-project", Type: gemara.Software}
	})
	if err := o.AddEvaluationSuite(catalogID, nil, steps); err != nil {
		t.Fatalf("AddEvaluationSuite: %v", err)
	}
	if err := o.Mobilize(); err != nil {
		t.Fatalf("Mobilize: %v", err)
	}

	want := map[string]gemara.Result{
		"OC-5230-01":  gemara.Passed,
		"OC-18974-20": gemara.Passed,
		"OC-5230-02":  gemara.NeedsReview,
		"OC-18974-01": gemara.NeedsReview,
	}
	got := map[string]gemara.Result{}
	for _, suite := range o.Evaluation_Suites {
		for _, e := range suite.EvaluationLog.Evaluations {
			got[e.Control.EntryId] = e.Result
			if _, ok := want[e.Control.EntryId]; ok {
				for _, a := range e.AssessmentLogs {
					t.Logf("%s %s: %s", e.Control.EntryId, a.Result, singleLine(a.Message))
				}
			}
		}
		t.Logf("suite %s result %s, %d control evaluations", suite.CatalogId, suite.Result, len(suite.EvaluationLog.Evaluations))
	}
	for id, result := range want {
		if got[id] != result {
			t.Errorf("%s = %s, want %s", id, got[id], result)
		}
	}

	// The gemara output is a YAML list of Evaluation Logs, one per suite.
	// Write each log as its own JSON file for schema validation in CI.
	written, _ := filepath.Glob(filepath.Join(out, "*", "*.yaml"))
	if len(written) != 1 {
		t.Fatalf("written YAML files: %v", written)
	}
	data, err = os.ReadFile(written[0])
	if err != nil {
		t.Fatal(err)
	}
	var logs []map[string]any
	if err := yaml.Unmarshal(data, &logs); err != nil {
		t.Fatalf("output is not a list of logs: %v", err)
	}
	t.Logf("output holds %d log(s); gemara-version %v", len(logs), logs[0]["metadata"].(map[string]any)["gemara-version"])
	if dir := os.Getenv("SPIKE_OUT"); dir != "" {
		for i, doc := range logs {
			j, _ := json.MarshalIndent(doc, "", "  ")
			_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("log-%d.json", i)), j, 0o644)
		}
	}
}

func singleLine(s string) string { return strings.ReplaceAll(s, "\n", " ") }
