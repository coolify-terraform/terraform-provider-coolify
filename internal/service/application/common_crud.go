package application

import (
	"context"
	"fmt"
	"time"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/flex"
	"github.com/coolify-terraform/terraform-provider-coolify/internal/validate"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// setImportDefaults sets the default values for Computed+Default attributes
// during import. These must be set explicitly because Terraform does not apply
// schema defaults during import; the Read method relies on these initial values
// to avoid null-vs-default conflicts.
func setImportDefaults(ctx context.Context, resp *resource.ImportStateResponse) {
	set := func(attr string, v interface{}) {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attr), v)...)
	}
	set("health_check_enabled", false)
	set("health_check_path", "/")
	set("health_check_interval", int64(5))
	set("health_check_timeout", int64(5))
	set("health_check_retries", int64(10))
	set("health_check_start_period", int64(5))
	set("is_auto_deploy_enabled", true)
	set("redirect", defaultRedirect)
	set("health_check_type", defaultHealthCheckType)
	set("health_check_method", defaultHealthCheckMeth)
	set("health_check_scheme", defaultHealthCheckSchm)
	set("health_check_return_code", defaultHealthCheckCode)
	set("health_check_host", defaultHealthCheckHost)
	set("static_image", defaultStaticImage)
	set("connect_to_docker_network", false)
	set("is_http_basic_auth_enabled", false)
	set("is_static", false)
	set("is_spa", false)
	set("is_force_https_enabled", true)
	set("is_container_label_escape_enabled", true)
	set("is_preserve_repository_enabled", false)
	set("use_build_server", false)
	set("is_preview_deployments_enabled", false)
	set("use_build_secrets", false)
}

const deletePollingErrorSummary = "Error deleting resource"

// readBackAfterCreate reads the newly created application. If the immediate
// read-back fails, it leaves the partial state intact and records the failure.
// Summary uses title case "Application"; detail body keeps lowercase "application"
// to match historical diagnostics.
func readBackAfterCreate(ctx context.Context, c *client.Client, uuid string, resp *resource.CreateResponse) *client.Application {
	app, err := c.GetApplication(ctx, uuid)
	if err == nil {
		return app
	}
	if client.IsNotFound(err) {
		resp.Diagnostics.AddError(
			flex.CreateReadBackFailedSummary("Application"),
			flex.CreateReadBackNotFoundDetail("application", uuid),
		)
		return nil
	}
	resp.Diagnostics.AddError(
		flex.CreateReadBackFailedSummary("Application"),
		flex.CreateReadBackFailedDetail("application", uuid, err),
	)
	return nil
}

// updateAndReadBackArgs holds the per-resource inputs for updateAndReadBack.
type updateAndReadBackArgs struct {
	UUID                string
	Input               client.UpdateApplicationInput
	Flatten             func(*client.Application)
	RedeployOnUpdate    bool
	Plan, State         commonAppFields
	TypeSpecificChanged bool
	// ForceDomainOverride is force_domain_override as configured — see
	// forceDomainOverrideConfigured.
	ForceDomainOverride bool
}

// forceDomainOverrideConfigured reports whether the configuration sets
// force_domain_override = true.
//
// Coolify evaluates the flag per request and never stores or returns it, so a
// PATCH that writes domains must carry it every time, not only when the flag
// itself changes. It is read from the configuration rather than the plan:
// because Coolify never returns it, an imported application holds null in
// state, and `lifecycle { ignore_changes = [force_domain_override] }` — the
// usual way to keep that null from planning a change on every run — makes the
// plan copy the prior state. The configuration is the one place that still
// says the request must force the override.
func forceDomainOverrideConfigured(ctx context.Context, config tfsdk.Config, diags *diag.Diagnostics) bool {
	return flex.ConfigBoolTrue(ctx, config, path.Root("force_domain_override"), diags)
}

// withForceDomainOverride sets force_domain_override on a PATCH that writes
// domains or docker_compose_domains, when the configuration asks for it.
func withForceDomainOverride(input *client.UpdateApplicationInput, force bool) {
	if force && (input.Domains != nil || input.DockerComposeDomains != nil) {
		forced := true
		input.ForceDomainOverride = &forced
	}
}

const extendedPatchPendingKey = "extended_patch_pending"

// resourcePrivate is the framework private-state bag. The concrete type
// lives in an internal framework package, so callers pass resp.Private.
type resourcePrivate interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

func markExtendedPatchPending(ctx context.Context, private resourcePrivate) diag.Diagnostics {
	if private == nil {
		return diag.Diagnostics{diag.NewErrorDiagnostic(
			"Uninitialized private state",
			"The provider could not record that the application post-create update still needs to be sent.",
		)}
	}
	return private.SetKey(ctx, extendedPatchPendingKey, []byte("true"))
}

func extendedPatchPending(ctx context.Context, private resourcePrivate) bool {
	if private == nil {
		return false
	}
	value, diags := private.GetKey(ctx, extendedPatchPendingKey)
	return !diags.HasError() && string(value) == "true"
}

func clearExtendedPatchPending(ctx context.Context, private resourcePrivate) diag.Diagnostics {
	if private == nil {
		return nil
	}
	return private.SetKey(ctx, extendedPatchPendingKey, nil)
}

// updateAndReadBack performs the shared update-then-read pattern for all
// application resources. If RedeployOnUpdate is true and runtime-affecting
// fields changed (common or type-specific), it automatically restarts the
// application after the update. Set TypeSpecificChanged to true when the
// caller detects changes to type-specific runtime fields (e.g., docker_image
// for docker image apps).
func updateAndReadBack(ctx context.Context, c *client.Client, resp *resource.UpdateResponse, args updateAndReadBackArgs) {
	withForceDomainOverride(&args.Input, args.ForceDomainOverride)
	if _, err := c.UpdateApplication(ctx, args.UUID, args.Input); err != nil {
		resp.Diagnostics.AddError("Error updating application",
			fmt.Sprintf("application %s: %s%s", args.UUID, err, annotateDockerComposeDomainsError(err)))
		return
	}

	if args.RedeployOnUpdate && (runtimeFieldsChanged(args.Plan, args.State) || args.TypeSpecificChanged) {
		tflog.Info(ctx, "runtime fields changed, restarting application", map[string]interface{}{"uuid": args.UUID})
		if _, err := c.RestartApplication(ctx, args.UUID); err != nil {
			resp.Diagnostics.AddWarning("Application updated but restart failed",
				fmt.Sprintf("The configuration was saved but the restart failed: %s. You may need to restart manually.", err))
		}
	}

	app, err := readApplicationAfterUpdate(ctx, c, args.UUID)
	if err != nil {
		resp.Diagnostics.AddError("Error updating application", err.Error())
		return
	}
	args.Flatten(app)
	// The post-create update has now been sent. Later refreshes must keep
	// secrets that GET omits, instead of planning them again.
	resp.Diagnostics.Append(clearExtendedPatchPending(ctx, resp.Private)...)
}

func readApplicationAfterUpdate(ctx context.Context, c *client.Client, uuid string) (*client.Application, error) {
	app, err := c.GetApplication(ctx, uuid)
	if err != nil {
		return nil, fmt.Errorf("reading application %s after update: %w", uuid, err)
	}
	return app, nil
}

// readApplication reads an application by UUID and calls the flatten function.
// If the application is not found, it removes the resource from state.
func readApplication(
	ctx context.Context,
	c *client.Client,
	resourceType string,
	uuid string,
	resp *resource.ReadResponse,
	flatten func(*client.Application),
) {
	tflog.Debug(ctx, "reading resource", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
	app, err := c.GetApplication(ctx, uuid)
	if err != nil {
		if client.IsNotFound(err) {
			tflog.Debug(ctx, "resource not found, removing from state", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading application", fmt.Sprintf("application %s: %s", uuid, err))
		return
	}
	flatten(app)
}

func addDeletePollingError(resp *resource.DeleteResponse, resourceType, uuid string, err error) {
	detail := fmt.Sprintf(
		"Coolify accepted deletion of %s %s, but the resource was still returned by the API when the provider stopped polling. Terraform will keep it in state.",
		resourceType,
		uuid,
	)
	if err != nil {
		detail = fmt.Sprintf("%s Delete polling failed: %s", detail, err)
	}
	resp.Diagnostics.AddError(deletePollingErrorSummary, detail)
}

// deleteApplication deletes an application by UUID and polls until the
// resource is fully removed. Coolify processes application deletions
// asynchronously via DeleteResourceJob; without polling, downstream
// resources (e.g. project) fail to delete because the app still exists.
// A 404 is treated as already-deleted and does not produce an error.
// Poll errors and a still-present resource keep Terraform state.
func deleteApplication(
	ctx context.Context,
	c *client.Client,
	resourceType string,
	uuid string,
	deleteBackups bool,
	t timeouts.Value,
	resp *resource.DeleteResponse,
) {
	deleteTimeout, diags := t.Delete(ctx, 2*time.Minute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	tflog.Debug(ctx, "deleting resource", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
	if err := c.DeleteApplicationWithOptions(ctx, uuid, client.DeleteBackupsOptions{DeleteBackups: deleteBackups}); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting application", fmt.Sprintf("application %s: %s", uuid, err))
		return
	}
	gone, err := client.PollUntilDeleted(ctx, func(ctx context.Context) error { _, err := c.GetApplication(ctx, uuid); return err })
	if err != nil || !gone {
		addDeletePollingError(resp, resourceType, uuid, err)
		return
	}
	tflog.Debug(ctx, "deleted resource", map[string]interface{}{"resource_type": resourceType, "uuid": uuid})
}

// importApplicationState validates the import ID and sets the initial state
// attributes common to all application resource types. When a compound ID is
// used, server_uuid is verified against GET /servers/{uuid}/resources so a
// wrong server segment cannot silently survive until replace (#576).
func importApplicationState(ctx context.Context, c *client.Client, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parsed, compound, err := validate.ParseCompoundImportID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", err.Error())
		return
	}
	if compound {
		if err := validateApplicationOnServer(ctx, c, parsed.ServerUUID, parsed.UUID); err != nil {
			resp.Diagnostics.AddError("Invalid compound import ID", err.Error())
			return
		}
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_uuid"), parsed.ProjectUUID)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("server_uuid"), parsed.ServerUUID)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_name"), parsed.EnvironmentName)...)
	} else {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("environment_name"), "production")...)
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid"), parsed.UUID)...)
	setImportDefaults(ctx, resp)
	addApplicationImportSensitiveFieldsWarning(resp)
}

// validateApplicationOnServer confirms the application UUID is listed among
// resources on the given server. Coolify GET application does not return
// server_uuid, so compound import is the only chance to catch a wrong server.
func validateApplicationOnServer(ctx context.Context, c *client.Client, serverUUID, appUUID string) error {
	return c.ValidateResourceOnServer(ctx, serverUUID, appUUID, "application")
}

// addApplicationImportSensitiveFieldsWarning explains why imported application
// resources may show diffs for sensitive fields hidden by the API.
func addApplicationImportSensitiveFieldsWarning(resp *resource.ImportStateResponse) {
	resp.Diagnostics.AddWarning(
		"Sensitive fields require token permissions",
		"The Coolify API hides dockerfile, custom_labels, and docker_compose unless the API token has \"root\" or \"read:sensitive\" permission. "+
			"If you see unexpected diffs after import, check your token's permissions in the Coolify dashboard under Security > API Tokens.",
	)
}
