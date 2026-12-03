// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestDefaultVersion(t *testing.T) {
	if version != "dev" {
		t.Fatalf("version = %q, want dev", version)
	}
}
