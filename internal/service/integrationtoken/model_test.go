package integrationtoken

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestValidateIntegrationToken_InfisicalClientID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		clientID types.String
		wantErr  bool
	}{
		{
			name:     "unknown is deferred",
			clientID: types.StringUnknown(),
		},
		{
			name:     "null is rejected",
			clientID: types.StringNull(),
			wantErr:  true,
		},
		{
			name:     "empty is rejected",
			clientID: types.StringValue(""),
			wantErr:  true,
		},
		{
			name:     "configured value is accepted",
			clientID: types.StringValue("client-id"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := integrationTokenModel{
				Provider:         types.StringValue("infisical"),
				MetadataBaseURL:  types.StringValue("https://infisical.example"),
				MetadataClientID: tt.clientID,
			}
			var diags diag.Diagnostics
			validateIntegrationToken(cfg, &diags)

			if diags.HasError() != tt.wantErr {
				t.Fatalf("diagnostics = %v, want error %t", diags.Errors(), tt.wantErr)
			}
			if tt.wantErr && diags.Errors()[0].Summary() != "Missing Infisical client id" {
				t.Fatalf("diagnostic summary = %q, want missing Infisical client id", diags.Errors()[0].Summary())
			}
		})
	}
}
