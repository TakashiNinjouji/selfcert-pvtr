# selfcert-pvtr

A planned [Privateer](https://github.com/privateerproj/pvtr) plugin that
evaluates self-assessment records against the OpenChain ISO/IEC 5230 and
ISO/IEC 18974 self-certification checklists, expressed as
[Gemara](https://gemara.openssf.org) catalogs. It does not certify
anything or issue a declaration.

The plugin is meant to replace the Python evaluator of the
[selfcert kit](https://github.com/TakashiNinjouji/selfcert-example/tree/main/kit).
It reads the project's configuration and records as data, so that a
project adapts the evaluation by editing files rather than code.

## Status

Feasibility spike. Nothing here is usable yet. The spike checks three
questions:

1. Can the Privateer SDK read the checklist catalogs written for Gemara
   v1.6.0?
2. Can the plugin build its requirement-to-steps table from data read at
   start-up?
3. Can `pvtr generate-plugin` produce a scaffold from those catalogs?

All three were answered yes, with gaps in the SDK output.
[Spike findings](spike/FINDINGS.md) The evaluator therefore moves to this
plugin, with local supplements where the SDK falls short. Until it matches
the results, the kit's Python evaluator in
[selfcert-example](https://github.com/TakashiNinjouji/selfcert-example)
remains the reference.

## Build

```bash
go test ./...
go build ./cmd/selfcert-pvtr
```

## Maintenance

Maintained by one person, [@TakashiNinjouji](https://github.com/TakashiNinjouji).
Report vulnerabilities as described in [SECURITY.md](SECURITY.md).

OpenChain is a trademark of the Linux Foundation. This project is not
affiliated with or endorsed by the OpenChain Project, the Gemara project
or the Privateer project.

## License

Apache-2.0. See [LICENSE](LICENSE).
