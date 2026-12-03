# P0 spike findings

Run on 2026-12-03 with Privateer SDK v1.35.0, go-gemara v0.13.0 (schema
v1.5.0), pvtr v0.24.3, Go 1.26.11, and the checklist catalog from
selfcert-example `22543d3` (Gemara v1.6.0). Validation used CUE v0.15.1
and Gemara v1.6.0 at `14a8b1c0`.
[Final run 47046635648](https://github.com/TakashiNinjouji/selfcert-pvtr/actions/runs/47046635648)

## Answers

1. **The SDK reads the v1.6.0 checklist catalog.** All 69 controls, their
   assessment requirements and the guideline mappings decode. No control
   key is lost in a round trip.
2. **The requirement-to-steps table can be built from data.** The SDK
   takes a plain map from requirement ID to steps, and steps are closures,
   so `BuildSteps` turns the evidence mapping into steps at start-up. On
   the fixture project, a fresh review with matching digests and passing
   checks gave `Passed`, a pending review and an edited file gave
   `Needs Review`.
3. **`pvtr generate-plugin` produces a scaffold** from the catalog: a Go
   module, the catalog as YAML, an evaluation-plan stub and CI workflows.

## Gaps found

- The `gemara` output is a YAML list of Evaluation Logs, one per suite, not
  a single document. Each log has to be split out before schema
  validation.
- The SDK stamps `gemara-version: v1.5.0`, its own schema version, on logs
  that evaluate a v1.6.0 catalog. The log still passed v1.6.0 validation.
- A requirement without steps is written with an empty `steps` list, which
  Gemara v1.6.0 rejects, and the SDK logs an error for it. Every
  requirement therefore needs at least one step.
- An assessment's `message` is that of the last step, while its `result`
  is the worst step result. A pending review that fails the first step is
  reported with the message of a later step, so the reason is lost. Gemara
  describes the result as that of the last step run, which the SDK does
  not follow here.
- The generator downloads its templates from GitHub at run time, so the
  scaffold is not pinned. It includes release and publishing workflows
  that this project would not use as they are.
- The SDK needs Go 1.26.2 or later.

## Consequences for the plan

The three questions that decide whether the evaluator can move to
Privateer have positive answers. The plugin has to give every requirement
at least one step, carry the failing step's reason itself, and split and
re-stamp the output before validation, or these points have to be fixed
upstream.
