package oneshot

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// Read keeps the last apply. These calls have no GET.
func Read(context.Context, resource.ReadRequest, *resource.ReadResponse) {}

// Update reports that a change replaces the resource. Callers mark inputs
// with RequiresReplace, so the framework does not call Update.
func Update(typeName string, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"Unexpected update",
		fmt.Sprintf("%s does not support in-place updates. A change replaces the resource.", typeName),
	)
}

// Delete does not call the API. The action already ran.
func Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {}

// Import reports that the resource has no read API.
func Import(typeName string, resp *resource.ImportStateResponse) {
	resp.Diagnostics.AddError(
		"Import not supported",
		fmt.Sprintf("%s has no read API. Apply a new resource instead of importing one.", typeName),
	)
}
