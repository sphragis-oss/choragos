// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/sphragis-oss/choragos/internal/config"
	"github.com/sphragis-oss/choragos/internal/wire"
)

func TestParityFieldMappings(t *testing.T) {
	r := toRoles([]wire.Role{{Role: config.Role{Name: "coder"}, OverBudget: true}})
	if len(r) != 1 || !r[0].OverBudget {
		t.Fatalf("roles = %+v, want OverBudget", r)
	}
	tk := toTasks([]wire.Task{{Kind: "delegate", TimedOut: true, Lost: true}})
	if len(tk) != 1 || !tk[0].TimedOut || !tk[0].Lost {
		t.Fatalf("tasks = %+v, want TimedOut and Lost", tk)
	}
	g := toGates([]wire.Gate{{To: "coder", Reason: "merge choragos/coder: 1 file changed", Report: ".choragos/merge-coder.diff", MergeID: "T1"}})
	if len(g) != 1 || g[0].MergeID != "T1" || g[0].Report == "" {
		t.Fatalf("gates = %+v, want MergeID", g)
	}
}
