package projectconfig

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestRequireKnownDefersUnknownUntilApply(t *testing.T) {
	t.Parallel()

	var plan diag.Diagnostics
	requireKnown(&plan, types.StringUnknown(), "repository", true)
	if plan.HasError() {
		t.Fatalf("plan rejected an unknown repository: %v", plan.Errors())
	}

	var apply diag.Diagnostics
	requireKnown(&apply, types.StringUnknown(), "repository", false)
	if !apply.HasError() || apply.Errors()[0].Summary() != "Missing git field" {
		t.Fatalf("apply = %v", apply.Errors())
	}
}
