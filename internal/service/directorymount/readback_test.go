package directorymount

import (
	"fmt"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
)

func TestReadBackUsesPlan(t *testing.T) {
	t.Parallel()
	err500 := fmt.Errorf("listing file storages: %w", &client.APIStatusError{Status: 500, Message: "list failed"})
	notFound := fmt.Errorf("listing file storages: %w", &client.NotFoundError{Message: "resource not found"})
	cases := []struct {
		name          string
		err           error
		missingParent bool
		found         bool
		want          bool
	}{
		{name: "500", err: err500, found: true, want: true},
		{name: "not found", err: notFound, found: true, want: true},
		{name: "missing parent", missingParent: true, found: true, want: true},
		{name: "missing row", want: true},
		{name: "row present", found: true, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := readBackUsesPlan(tc.err, tc.missingParent, tc.found)
			if got != tc.want {
				t.Fatalf("readBackUsesPlan() = %v, want %v", got, tc.want)
			}
		})
	}
}
