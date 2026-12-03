// SPDX-License-Identifier: Apache-2.0

// Package data holds the Gemara v1.6.0 catalogs the plugin evaluates:
// the checklist Control Catalog (L2) and the Guidance Catalog (L1) it is
// generated from. Both are copies of the selfcert kit's files, pinned by
// the digests in catalogs_test.go.
package data

import "embed"

// Files contains catalogs/ (Control Catalogs read by the Privateer SDK) and
// guidance/ (the Guidance Catalog, read by the plugin for each item's standard).
//
//go:embed catalogs guidance
var Files embed.FS

const (
	// CatalogDir is the directory of Control Catalogs within Files.
	CatalogDir = "catalogs"
	// GuidancePath is the Guidance Catalog within Files.
	GuidancePath = "guidance/openchain-guidance-catalog.json"
	// ControlsPath is the checklist Control Catalog within Files.
	ControlsPath = "catalogs/openchain-checklist-controls.json"
)
