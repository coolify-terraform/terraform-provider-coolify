package oneshot_test

import (
	"context"
	"strings"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/service/oneshot"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func TestUpdateRejectsInPlaceChange(t *testing.T) {
	t.Parallel()
	resp := &resource.UpdateResponse{}
	oneshot.Update("coolify_application_exec", resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostic")
	}
	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 {
		t.Fatalf("expected 1 error, got %d", len(errs))
	}
	if got := errs[0].Summary(); got != "Unexpected update" {
		t.Fatalf("summary: got %q", got)
	}
	detail := errs[0].Detail()
	for _, want := range []string{
		"coolify_application_exec",
		"does not support in-place updates",
		"A change replaces the resource.",
	} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail missing %q:\n%s", want, detail)
		}
	}
}

func TestImportRejectsMissingReadAPI(t *testing.T) {
	t.Parallel()
	resp := &resource.ImportStateResponse{}
	oneshot.Import("coolify_server_exec", resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostic")
	}
	errs := resp.Diagnostics.Errors()
	if len(errs) != 1 {
		t.Fatalf("expected 1 error, got %d", len(errs))
	}
	if got := errs[0].Summary(); got != "Import not supported" {
		t.Fatalf("summary: got %q", got)
	}
	detail := errs[0].Detail()
	for _, want := range []string{
		"coolify_server_exec",
		"has no read API",
		"Apply a new resource instead of importing one.",
	} {
		if !strings.Contains(detail, want) {
			t.Fatalf("detail missing %q:\n%s", want, detail)
		}
	}
}

func TestReadAndDeleteLeaveDiagnosticsEmpty(t *testing.T) {
	t.Parallel()
	var readResp resource.ReadResponse
	oneshot.Read(context.Background(), resource.ReadRequest{}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("read: %v", readResp.Diagnostics.Errors())
	}
	var deleteResp resource.DeleteResponse
	oneshot.Delete(context.Background(), resource.DeleteRequest{}, &deleteResp)
	if deleteResp.Diagnostics.HasError() {
		t.Fatalf("delete: %v", deleteResp.Diagnostics.Errors())
	}
}
