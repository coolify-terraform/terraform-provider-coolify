package environmentvariable

import (
	"context"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestFlattenComposeServices_PreservesConfigOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	state := environmentVariableResourceModel{
		ComposeServices: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("zebra"),
			types.StringValue("alpha"),
		}),
	}
	flattenEnvToModel(ctx, "applications", client.EnvironmentVariable{
		ComposeServices: []string{"alpha", "zebra"},
	}, &state)
	got := composeServiceNames(ctx, state.ComposeServices)
	if len(got) != 2 || got[0] != "zebra" || got[1] != "alpha" {
		t.Fatalf("got %v, want configured order zebra then alpha", got)
	}
}

func TestFlattenComposeServices_UsesAPIWhenSetChanges(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	state := environmentVariableResourceModel{
		ComposeServices: types.ListValueMust(types.StringType, []attr.Value{
			types.StringValue("web"),
		}),
	}
	flattenEnvToModel(ctx, "applications", client.EnvironmentVariable{
		ComposeServices: []string{"worker", "web"},
	}, &state)
	got := composeServiceNames(ctx, state.ComposeServices)
	if len(got) != 2 || got[0] != "worker" || got[1] != "web" {
		t.Fatalf("got %v, want API order", got)
	}
}

func TestFlattenComposeServices_ImportUsesAPIOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	state := environmentVariableResourceModel{
		ComposeServices: types.ListNull(types.StringType),
	}
	flattenEnvToModel(ctx, "applications", client.EnvironmentVariable{
		ComposeServices: []string{"b", "a"},
	}, &state)
	got := composeServiceNames(ctx, state.ComposeServices)
	if len(got) != 2 || got[0] != "b" || got[1] != "a" {
		t.Fatalf("got %v, want API order on import", got)
	}
}

func composeServiceNames(ctx context.Context, list types.List) []string {
	var names []string
	if diags := list.ElementsAs(ctx, &names, false); diags.HasError() {
		return nil
	}
	return names
}
