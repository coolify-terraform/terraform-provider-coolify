package spectest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// resourceListPolicy is the #818 inventory: every Terraform List / ListNested
// attribute on a resource must have an explicit GET-order policy. Echoing the
// POST body on GET hid the service urls bug.
//
// If this test fails, add the new attribute here and add a flatten test that
// returns the API list in a different order than HCL (or document why GET
// cannot reorder it).
//
// Map attributes are keyed (including application domain_port_overrides).
// Terraform map state does not depend on GET key order, so they are not
// listed here.
var resourceListPolicy = map[string]string{
	"internal/service/service/resource.go:urls":                         "TestFlattenServiceURLs_PreservesConfigOrder",
	"internal/service/application/common_schema.go:noindex_domains":     "TestFlattenNoindexDomains_PreservesConfigOrder",
	"internal/service/hetzner/resource.go:hetzner_firewall_ids":         "create-only; GET omitted; flatten does not overwrite",
	"internal/service/hetzner/resource.go:hetzner_network_ids":          "create-only; GET omitted; flatten does not overwrite",
	"internal/service/hostinger/resource.go:public_key_ids":             "create-only; GET omitted; flatten does not overwrite",
	"internal/service/serviceapplication/resource.go:noindex_domains":   "TestFlattenNoindexDomains_PreservesConfigOrder",
	"internal/service/database/backup/resource.go:s3_storage_uuids":     "API order is primary first; flatten replaces the list when GET returns it",
	"internal/service/volumebackup/resource.go:s3_storage_uuids":        "upsert response order is primary first; there is no schedule GET",
	"internal/service/integrationtoken/resource.go:capabilities":        "TestFlattenIntegrationToken_PreservesCapabilityOrder",
	"internal/service/environmentvariable/resource.go:compose_services": "TestFlattenComposeServices_PreservesConfigOrder",
}

var listAttrDecl = regexp.MustCompile(`(?m)^\s+"([^"]+)": schema\.(ListAttribute|ListNestedAttribute)\{`)

// listAttrHelper matches a list built by s3StorageUUIDsAttribute so Schema
// stays under the funlen line limit without dropping the attribute from this inventory.
var listAttrHelper = regexp.MustCompile(`(?m)^\s+"([^"]+)": s3StorageUUIDsAttribute\(`)

func TestResourceListAttributes_HaveOrderPolicy(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "service")
	absRoot, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(absRoot))
	found := map[string]bool{}
	err = filepath.Walk(absRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		base := filepath.Base(path)
		if strings.HasPrefix(base, "data_source") {
			return nil
		}
		if base != "resource.go" && !strings.HasPrefix(base, "resource_") && base != "common_schema.go" && base != "common.go" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(repoRoot, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		for _, m := range listAttrDecl.FindAllSubmatch(data, -1) {
			key := rel + ":" + string(m[1])
			found[key] = true
			if _, ok := resourceListPolicy[key]; !ok {
				t.Errorf("resource list %s has no GET-order policy; add it to resourceListPolicy in list_flatten_policy_test.go", key)
			}
		}
		for _, m := range listAttrHelper.FindAllSubmatch(data, -1) {
			key := rel + ":" + string(m[1])
			found[key] = true
			if _, ok := resourceListPolicy[key]; !ok {
				t.Errorf("resource list %s has no GET-order policy; add it to resourceListPolicy in list_flatten_policy_test.go", key)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key := range resourceListPolicy {
		if !found[key] {
			t.Errorf("resourceListPolicy has stale key %s (attribute moved or renamed)", key)
		}
	}

	declared := collectTestFuncNames(absRoot)
	for key, policy := range resourceListPolicy {
		if !looksLikeTestFunc.MatchString(policy) {
			continue
		}
		if !declared[policy] {
			t.Errorf("resourceListPolicy[%s] names %s but that test function is missing from *_test.go", key, policy)
		}
	}
}

var looksLikeTestFunc = regexp.MustCompile(`^Test[A-Za-z0-9_]+$`)

var testFuncDecl = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)

func collectTestFuncNames(serviceRoot string) map[string]bool {
	names := map[string]bool{}
	_ = filepath.Walk(serviceRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range testFuncDecl.FindAllSubmatch(data, -1) {
			names[string(m[1])] = true
		}
		return nil
	})
	return names
}
