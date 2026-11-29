package projectconfig

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func flattenLink(ctx context.Context, link *client.ProjectConfigLink, model *linkModel, diags *diag.Diagnostics) {
	model.UUID = types.StringValue(link.UUID)
	model.Project = types.StringValue(link.Project)
	model.Environment = types.StringValue(link.Environment)
	model.Mode = types.StringValue(link.Mode)
	model.AutoApply = types.BoolValue(link.AutoApply)
	model.EnvironmentUUID = types.StringValue(link.EnvironmentUUID)
	model.CreatedAt = types.StringValue(link.CreatedAt)
	model.Suspended = types.BoolValue(link.SuspendedAt != nil && *link.SuspendedAt != "")
	model.Repository = stringOrNull(link.Repository)
	model.Branch = stringOrNull(link.Branch)
	model.FilePath = stringOrNull(link.FilePath)
	model.ServerUUID = stringOrNull(link.ServerUUID)
	model.DestinationUUID = stringOrNull(link.DestinationUUID)
	model.SuspendedAt = stringPtrOrEmpty(link.SuspendedAt)
	model.LastAppliedRevisionUUID = stringPtrOrEmpty(link.LastAppliedRevisionUUID)
	if link.WebhookSecret != "" {
		model.WebhookSecret = types.StringValue(link.WebhookSecret)
	} else if model.WebhookSecret.IsNull() || model.WebhookSecret.IsUnknown() {
		model.WebhookSecret = types.StringNull()
	}
	urls, urlDiags := webhookMap(ctx, model.WebhookURLs, link.WebhookURLs)
	diags.Append(urlDiags...)
	model.WebhookURLs = urls
}

func webhookMap(ctx context.Context, prior types.Map, urls map[string]string) (types.Map, diag.Diagnostics) {
	if len(urls) == 0 {
		if prior.IsNull() || prior.IsUnknown() {
			return types.MapNull(types.StringType), nil
		}
		return prior, nil
	}
	return types.MapValueFrom(ctx, types.StringType, urls)
}

func stringOrNull(v string) types.String {
	if v == "" {
		return types.StringNull()
	}
	return types.StringValue(v)
}

func stringPtrOrEmpty(v *string) types.String {
	if v == nil {
		return types.StringValue("")
	}
	return types.StringValue(*v)
}

func compactRaw(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		return string(trimmed)
	}
	return buf.String()
}
