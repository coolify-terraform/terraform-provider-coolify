package application

import (
	"encoding/base64"
	"testing"

	"github.com/coolify-terraform/terraform-provider-coolify/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ---------------------------------------------------------------------------
// #358: runtimeFieldsChanged
// ---------------------------------------------------------------------------

func TestRuntimeFieldsChanged_Identical(t *testing.T) {
	t.Parallel()
	name := types.StringValue("app")
	desc := types.StringValue("desc")
	dom := types.StringValue("https://example.com")
	plan := commonAppFields{Name: &name, Description: &desc, Domains: &dom}
	state := commonAppFields{Name: &name, Description: &desc, Domains: &dom}
	if runtimeFieldsChanged(plan, state) {
		t.Error("expected false for identical plan and state")
	}
}

func TestRuntimeFieldsChanged_StringChange(t *testing.T) {
	t.Parallel()
	planName := types.StringValue("new-app")
	stateName := types.StringValue("old-app")
	plan := commonAppFields{Name: &planName}
	state := commonAppFields{Name: &stateName}
	if !runtimeFieldsChanged(plan, state) {
		t.Error("expected true when Name differs")
	}
}

func TestRuntimeFieldsChanged_BoolChange(t *testing.T) {
	t.Parallel()
	planBool := types.BoolValue(true)
	stateBool := types.BoolValue(false)
	plan := commonAppFields{IsForceHTTPSEnabled: &planBool}
	state := commonAppFields{IsForceHTTPSEnabled: &stateBool}
	if !runtimeFieldsChanged(plan, state) {
		t.Error("expected true when IsForceHTTPSEnabled differs")
	}
}

func TestRuntimeFieldsChanged_Int64Change(t *testing.T) {
	t.Parallel()
	planInt := types.Int64Value(30)
	stateInt := types.Int64Value(5)
	plan := commonAppFields{HealthCheckInterval: &planInt}
	state := commonAppFields{HealthCheckInterval: &stateInt}
	if !runtimeFieldsChanged(plan, state) {
		t.Error("expected true when HealthCheckInterval differs")
	}
}

func TestRuntimeFieldsChanged_BothNil(t *testing.T) {
	t.Parallel()
	// All pointer fields are nil in both plan and state.
	plan := commonAppFields{}
	state := commonAppFields{}
	if runtimeFieldsChanged(plan, state) {
		t.Error("expected false when both plan and state have all nil fields")
	}
}

func TestRuntimeFieldsChanged_OneNilOneSet(t *testing.T) {
	t.Parallel()
	// One side nil, other side set: stringFieldChanged returns false for nil pairs.
	v := types.StringValue("x")
	plan := commonAppFields{Name: &v}
	state := commonAppFields{Name: nil}
	if runtimeFieldsChanged(plan, state) {
		t.Error("expected false when one side is nil (nil-safe guard)")
	}
}

func TestRuntimeFieldsChanged_NullValues(t *testing.T) {
	t.Parallel()
	null := types.StringNull()
	plan := commonAppFields{Domains: &null}
	state := commonAppFields{Domains: &null}
	if runtimeFieldsChanged(plan, state) {
		t.Error("expected false when both sides are null")
	}
}

// ---------------------------------------------------------------------------
// #359: buildUpdateInput
// ---------------------------------------------------------------------------

func TestBuildUpdateInput_Identical(t *testing.T) {
	t.Parallel()
	v := types.StringValue("app")
	d := types.StringValue("desc")
	dom := types.StringValue("https://app.example.com")
	mem := types.StringValue("0")
	memSwap := types.StringValue("0")
	memRes := types.StringValue("0")
	cpus := types.StringValue("0")
	cpuSet := types.StringValue("")
	hcPath := types.StringValue("/")
	hcPort := types.StringValue("")
	swap := types.Int64Value(60)
	shares := types.Int64Value(1024)
	hcInt := types.Int64Value(5)
	hcTO := types.Int64Value(5)
	hcRet := types.Int64Value(10)
	hcSP := types.Int64Value(5)
	hcRC := types.Int64Value(200)
	hcEnabled := types.BoolValue(false)
	autoD := types.BoolValue(true)
	hcCmd := types.StringValue("")
	hcHost := types.StringValue("localhost")
	hcMethod := types.StringValue("GET")
	hcResp := types.StringValue("")
	hcScheme := types.StringValue("http")
	hcType := types.StringValue("http")
	base := types.StringValue("")
	pub := types.StringValue("")
	drTag := types.StringValue("")
	dcd := types.StringValue("")
	gcs := types.StringValue("")
	wp := types.StringValue("")
	cdro := types.StringValue("")
	cl := types.StringValue("")
	cna := types.StringValue("")
	cnc := types.StringValue("")
	pm := types.StringValue("")
	red := types.StringValue("both")
	si := types.StringValue("nginx:alpine")
	authU := types.StringValue("")
	authP := types.StringValue("")
	pre := types.StringValue("")
	preC := types.StringValue("")
	post := types.StringValue("")
	postC := types.StringValue("")
	whBB := types.StringValue("")
	whGitea := types.StringValue("")
	whGH := types.StringValue("")
	whGL := types.StringValue("")
	isS := types.BoolValue(false)
	isSPA := types.BoolValue(false)
	isF := types.BoolValue(true)
	isAuth := types.BoolValue(false)
	conn := types.BoolValue(false)
	escape := types.BoolValue(true)
	pres := types.BoolValue(false)
	useBuild := types.BoolValue(false)
	fdo := types.BoolValue(false)

	f := commonAppFields{
		Name: &v, Description: &d, Domains: &dom,
		LimitsMemory: &mem, LimitsMemorySwap: &memSwap,
		LimitsMemoryReservation: &memRes, LimitsCPUs: &cpus,
		LimitsCPUSet: &cpuSet, LimitsMemorySwappiness: &swap,
		LimitsCPUShares:    &shares,
		HealthCheckEnabled: &hcEnabled, HealthCheckPath: &hcPath,
		HealthCheckPort: &hcPort, HealthCheckInterval: &hcInt,
		HealthCheckTimeout: &hcTO, HealthCheckRetries: &hcRet,
		HealthCheckStartPeriod: &hcSP, HealthCheckCommand: &hcCmd,
		HealthCheckHost: &hcHost, HealthCheckMethod: &hcMethod,
		HealthCheckResponseText: &hcResp, HealthCheckReturnCode: &hcRC,
		HealthCheckScheme: &hcScheme, HealthCheckType: &hcType,
		IsAutoDeployEnabled: &autoD,
		BaseDirectory:       &base, PublishDirectory: &pub,
		DockerRegistryImageTag: &drTag, DockerComposeDomains: &dcd,
		GitCommitSha: &gcs, WatchPaths: &wp,
		CustomDockerRunOptions: &cdro, CustomLabels: &cl,
		CustomNetworkAliases: &cna, CustomNginxConfiguration: &cnc,
		PortsMappings: &pm,
		Redirect:      &red, StaticImage: &si,
		IsStatic: &isS, IsSPA: &isSPA,
		IsForceHTTPSEnabled: &isF, IsHTTPBasicAuthEnabled: &isAuth,
		HTTPBasicAuthUsername: &authU, HTTPBasicAuthPassword: &authP,
		PreDeploymentCommand: &pre, PreDeploymentCommandContainer: &preC,
		PostDeploymentCommand: &post, PostDeploymentCommandContainer: &postC,
		ManualWebhookSecretBitbucket: &whBB, ManualWebhookSecretGitea: &whGitea,
		ManualWebhookSecretGitHub: &whGH, ManualWebhookSecretGitLab: &whGL,
		ConnectToDockerNetwork: &conn, IsContainerLabelEscapeEnabled: &escape,
		IsPreserveRepositoryEnabled: &pres, UseBuildServer: &useBuild,
		ForceDomainOverride: &fdo,
	}

	input := buildUpdateInput(f, f)

	// All diff fields should be nil when plan == state.
	if input.Name != nil {
		t.Errorf("expected Name nil, got %v", *input.Name)
	}
	if input.Description != nil {
		t.Errorf("expected Description nil, got %v", *input.Description)
	}
	if input.Domains != nil {
		t.Errorf("expected Domains nil, got %v", *input.Domains)
	}
	if input.LimitsMemory != nil {
		t.Errorf("expected LimitsMemory nil, got %v", *input.LimitsMemory)
	}
}

func TestBuildUpdateInput_SingleFieldChanged(t *testing.T) {
	t.Parallel()
	planName := types.StringValue("new-name")
	stateName := types.StringValue("old-name")
	desc := types.StringValue("same")
	dom := types.StringValue("")
	mem := types.StringValue("0")
	memSwap := types.StringValue("0")
	memRes := types.StringValue("0")
	cpus := types.StringValue("0")
	cpuSet := types.StringValue("")
	hcPath := types.StringValue("/")
	hcPort := types.StringValue("")
	swap := types.Int64Value(60)
	shares := types.Int64Value(1024)
	hcInt := types.Int64Value(5)
	hcTO := types.Int64Value(5)
	hcRet := types.Int64Value(10)
	hcSP := types.Int64Value(5)
	hcRC := types.Int64Value(200)
	hcEnabled := types.BoolValue(false)
	autoD := types.BoolValue(true)
	hcCmd := types.StringValue("")
	hcHost := types.StringValue("localhost")
	hcMethod := types.StringValue("GET")
	hcResp := types.StringValue("")
	hcScheme := types.StringValue("http")
	hcType := types.StringValue("http")
	base := types.StringValue("")
	pub := types.StringValue("")
	drTag := types.StringValue("")
	dcd := types.StringValue("")
	gcs := types.StringValue("")
	wp := types.StringValue("")
	cdro := types.StringValue("")
	cl := types.StringValue("")
	cna := types.StringValue("")
	cnc := types.StringValue("")
	pm := types.StringValue("")
	red := types.StringValue("both")
	si := types.StringValue("nginx:alpine")
	authU := types.StringValue("")
	authP := types.StringValue("")
	pre := types.StringValue("")
	preC := types.StringValue("")
	post := types.StringValue("")
	postC := types.StringValue("")
	whBB := types.StringValue("")
	whGitea := types.StringValue("")
	whGH := types.StringValue("")
	whGL := types.StringValue("")
	isS := types.BoolValue(false)
	isSPA := types.BoolValue(false)
	isF := types.BoolValue(true)
	isAuth := types.BoolValue(false)
	conn := types.BoolValue(false)
	escape := types.BoolValue(true)
	pres := types.BoolValue(false)
	useBuild := types.BoolValue(false)
	fdo := types.BoolValue(false)

	shared := commonAppFields{
		Description: &desc, Domains: &dom,
		LimitsMemory: &mem, LimitsMemorySwap: &memSwap,
		LimitsMemoryReservation: &memRes, LimitsCPUs: &cpus,
		LimitsCPUSet: &cpuSet, LimitsMemorySwappiness: &swap,
		LimitsCPUShares:    &shares,
		HealthCheckEnabled: &hcEnabled, HealthCheckPath: &hcPath,
		HealthCheckPort: &hcPort, HealthCheckInterval: &hcInt,
		HealthCheckTimeout: &hcTO, HealthCheckRetries: &hcRet,
		HealthCheckStartPeriod: &hcSP, HealthCheckCommand: &hcCmd,
		HealthCheckHost: &hcHost, HealthCheckMethod: &hcMethod,
		HealthCheckResponseText: &hcResp, HealthCheckReturnCode: &hcRC,
		HealthCheckScheme: &hcScheme, HealthCheckType: &hcType,
		IsAutoDeployEnabled: &autoD,
		BaseDirectory:       &base, PublishDirectory: &pub,
		DockerRegistryImageTag: &drTag, DockerComposeDomains: &dcd,
		GitCommitSha: &gcs, WatchPaths: &wp,
		CustomDockerRunOptions: &cdro, CustomLabels: &cl,
		CustomNetworkAliases: &cna, CustomNginxConfiguration: &cnc,
		PortsMappings: &pm,
		Redirect:      &red, StaticImage: &si,
		IsStatic: &isS, IsSPA: &isSPA,
		IsForceHTTPSEnabled: &isF, IsHTTPBasicAuthEnabled: &isAuth,
		HTTPBasicAuthUsername: &authU, HTTPBasicAuthPassword: &authP,
		PreDeploymentCommand: &pre, PreDeploymentCommandContainer: &preC,
		PostDeploymentCommand: &post, PostDeploymentCommandContainer: &postC,
		ManualWebhookSecretBitbucket: &whBB, ManualWebhookSecretGitea: &whGitea,
		ManualWebhookSecretGitHub: &whGH, ManualWebhookSecretGitLab: &whGL,
		ConnectToDockerNetwork: &conn, IsContainerLabelEscapeEnabled: &escape,
		IsPreserveRepositoryEnabled: &pres, UseBuildServer: &useBuild,
		ForceDomainOverride: &fdo,
	}

	plan := shared
	plan.Name = &planName
	state := shared
	state.Name = &stateName

	input := buildUpdateInput(plan, state)

	if input.Name == nil {
		t.Fatal("expected Name to be non-nil")
	}
	if *input.Name != "new-name" {
		t.Errorf("expected Name=%q, got %q", "new-name", *input.Name)
	}
	// Other fields should be nil.
	if input.Description != nil {
		t.Errorf("expected Description nil, got %v", *input.Description)
	}
}

func TestBuildUpdateInput_MaxRestartCountChanged(t *testing.T) {
	t.Parallel()
	planN := types.Int64Value(3)
	stateN := types.Int64Value(10)
	name := types.StringValue("app")
	desc := types.StringValue("d")
	plan := commonAppFields{Name: &name, Description: &desc, MaxRestartCount: &planN}
	state := commonAppFields{Name: &name, Description: &desc, MaxRestartCount: &stateN}
	// Fill required core pointers so buildCoreUpdateFields does not panic.
	empty := types.StringValue("")
	zero := types.StringValue("0")
	swap := types.Int64Value(60)
	shares := types.Int64Value(1024)
	hcInt := types.Int64Value(5)
	hcEnabled := types.BoolValue(false)
	autoD := types.BoolValue(true)
	for _, f := range []*commonAppFields{&plan, &state} {
		f.Domains = &empty
		f.LimitsMemory = &zero
		f.LimitsMemorySwap = &zero
		f.LimitsMemoryReservation = &zero
		f.LimitsCPUs = &zero
		f.LimitsCPUSet = &empty
		f.LimitsMemorySwappiness = &swap
		f.LimitsCPUShares = &shares
		f.HealthCheckEnabled = &hcEnabled
		f.HealthCheckPath = &empty
		f.HealthCheckPort = &empty
		f.HealthCheckInterval = &hcInt
		f.HealthCheckTimeout = &hcInt
		f.HealthCheckRetries = &hcInt
		f.HealthCheckStartPeriod = &hcInt
		f.HealthCheckCommand = &empty
		f.HealthCheckHost = &empty
		f.HealthCheckMethod = &empty
		f.HealthCheckResponseText = &empty
		f.HealthCheckReturnCode = &shares
		f.HealthCheckScheme = &empty
		f.HealthCheckType = &empty
		f.IsAutoDeployEnabled = &autoD
		f.BaseDirectory = &empty
		f.PublishDirectory = &empty
		f.DockerRegistryImageTag = &empty
		f.DockerComposeDomains = &empty
		f.GitCommitSha = &empty
		f.WatchPaths = &empty
		f.CustomDockerRunOptions = &empty
		f.CustomLabels = &empty
		f.CustomNetworkAliases = &empty
		f.CustomNginxConfiguration = &empty
		f.PortsMappings = &empty
		redir := types.StringValue("both")
		si := types.StringValue("nginx:alpine")
		f.Redirect = &redir
		f.StaticImage = &si
		f.HTTPBasicAuthUsername = &empty
		f.HTTPBasicAuthPassword = &empty
		f.PreDeploymentCommand = &empty
		f.PreDeploymentCommandContainer = &empty
		f.PostDeploymentCommand = &empty
		f.PostDeploymentCommandContainer = &empty
		f.ManualWebhookSecretBitbucket = &empty
		f.ManualWebhookSecretGitea = &empty
		f.ManualWebhookSecretGitHub = &empty
		f.ManualWebhookSecretGitLab = &empty
		f.IsStatic = &hcEnabled
		f.IsSPA = &hcEnabled
		f.IsForceHTTPSEnabled = &autoD
		f.IsHTTPBasicAuthEnabled = &hcEnabled
		f.ConnectToDockerNetwork = &hcEnabled
		f.IsContainerLabelEscapeEnabled = &autoD
		f.IsPreserveRepositoryEnabled = &hcEnabled
		f.UseBuildServer = &hcEnabled
	}
	input := buildUpdateInput(plan, state)
	if input.MaxRestartCount == nil || *input.MaxRestartCount != 3 {
		t.Fatalf("MaxRestartCount = %v, want 3", input.MaxRestartCount)
	}
}

func TestBuildUpdateInput_OmitsDockerfile(t *testing.T) {
	t.Parallel()
	plan := fillCommonAppFields(t, "plan-df", 1, true)
	state := fillCommonAppFields(t, "state-df", 2, false)
	planDF := types.StringValue("FROM alpine")
	stateDF := types.StringValue("FROM nginx")
	plan.Dockerfile = &planDF
	state.Dockerfile = &stateDF
	input := buildUpdateInput(plan, state)
	if input.Dockerfile != nil {
		t.Errorf("expected Dockerfile omitted from PATCH, got %q", *input.Dockerfile)
	}
}

func TestBuildUpdateInput_NilSafeOptionalPtrs(t *testing.T) {
	t.Parallel()
	// GitRepository nil in both sides should not panic and produce nil in output.
	name := types.StringValue("app")
	desc := types.StringValue("desc")
	dom := types.StringValue("")
	mem := types.StringValue("0")
	memSwap := types.StringValue("0")
	memRes := types.StringValue("0")
	cpus := types.StringValue("0")
	cpuSet := types.StringValue("")
	hcPath := types.StringValue("/")
	hcPort := types.StringValue("")
	swap := types.Int64Value(60)
	shares := types.Int64Value(1024)
	hcInt := types.Int64Value(5)
	hcTO := types.Int64Value(5)
	hcRet := types.Int64Value(10)
	hcSP := types.Int64Value(5)
	hcRC := types.Int64Value(200)
	hcEnabled := types.BoolValue(false)
	autoD := types.BoolValue(true)
	hcCmd := types.StringValue("")
	hcHost := types.StringValue("localhost")
	hcMethod := types.StringValue("GET")
	hcResp := types.StringValue("")
	hcScheme := types.StringValue("http")
	hcType := types.StringValue("http")
	base := types.StringValue("")
	pub := types.StringValue("")
	drTag := types.StringValue("")
	dcd := types.StringValue("")
	gcs := types.StringValue("")
	wp := types.StringValue("")
	cdro := types.StringValue("")
	cl := types.StringValue("")
	cna := types.StringValue("")
	cnc := types.StringValue("")
	pm := types.StringValue("")
	red := types.StringValue("both")
	si := types.StringValue("nginx:alpine")
	authU := types.StringValue("")
	authP := types.StringValue("")
	pre := types.StringValue("")
	preC := types.StringValue("")
	post := types.StringValue("")
	postC := types.StringValue("")
	whBB := types.StringValue("")
	whGitea := types.StringValue("")
	whGH := types.StringValue("")
	whGL := types.StringValue("")
	isS := types.BoolValue(false)
	isSPA := types.BoolValue(false)
	isF := types.BoolValue(true)
	isAuth := types.BoolValue(false)
	conn := types.BoolValue(false)
	escape := types.BoolValue(true)
	pres := types.BoolValue(false)
	useBuild := types.BoolValue(false)
	fdo := types.BoolValue(false)

	f := commonAppFields{
		Name: &name, Description: &desc, Domains: &dom,
		GitRepository: nil, GitBranch: nil, BuildPack: nil,
		PortsExposes: nil, InstallCommand: nil, BuildCommand: nil,
		StartCommand: nil, DockerfileLocation: nil,
		LimitsMemory: &mem, LimitsMemorySwap: &memSwap,
		LimitsMemoryReservation: &memRes, LimitsCPUs: &cpus,
		LimitsCPUSet: &cpuSet, LimitsMemorySwappiness: &swap,
		LimitsCPUShares:    &shares,
		HealthCheckEnabled: &hcEnabled, HealthCheckPath: &hcPath,
		HealthCheckPort: &hcPort, HealthCheckInterval: &hcInt,
		HealthCheckTimeout: &hcTO, HealthCheckRetries: &hcRet,
		HealthCheckStartPeriod: &hcSP, HealthCheckCommand: &hcCmd,
		HealthCheckHost: &hcHost, HealthCheckMethod: &hcMethod,
		HealthCheckResponseText: &hcResp, HealthCheckReturnCode: &hcRC,
		HealthCheckScheme: &hcScheme, HealthCheckType: &hcType,
		IsAutoDeployEnabled: &autoD,
		BaseDirectory:       &base, PublishDirectory: &pub,
		DockerRegistryImageTag: &drTag, DockerComposeDomains: &dcd,
		GitCommitSha: &gcs, WatchPaths: &wp,
		CustomDockerRunOptions: &cdro, CustomLabels: &cl,
		CustomNetworkAliases: &cna, CustomNginxConfiguration: &cnc,
		PortsMappings: &pm,
		Redirect:      &red, StaticImage: &si,
		IsStatic: &isS, IsSPA: &isSPA,
		IsForceHTTPSEnabled: &isF, IsHTTPBasicAuthEnabled: &isAuth,
		HTTPBasicAuthUsername: &authU, HTTPBasicAuthPassword: &authP,
		PreDeploymentCommand: &pre, PreDeploymentCommandContainer: &preC,
		PostDeploymentCommand: &post, PostDeploymentCommandContainer: &postC,
		ManualWebhookSecretBitbucket: &whBB, ManualWebhookSecretGitea: &whGitea,
		ManualWebhookSecretGitHub: &whGH, ManualWebhookSecretGitLab: &whGL,
		ConnectToDockerNetwork: &conn, IsContainerLabelEscapeEnabled: &escape,
		IsPreserveRepositoryEnabled: &pres, UseBuildServer: &useBuild,
		ForceDomainOverride: &fdo,
	}

	// Should not panic with nil optional pointers.
	input := buildUpdateInput(f, f)
	if input.GitRepository != nil {
		t.Error("expected GitRepository nil for nil optional ptrs")
	}
}

// ---------------------------------------------------------------------------
// #359: buildPostCreatePatch
// ---------------------------------------------------------------------------

func TestBuildPostCreatePatch_AllNil(t *testing.T) {
	t.Parallel()
	f := commonAppFields{}
	input := buildPostCreatePatch(f)
	if input.LimitsMemory != nil {
		t.Errorf("expected LimitsMemory nil, got %v", *input.LimitsMemory)
	}
	if input.HealthCheckEnabled != nil {
		t.Errorf("expected HealthCheckEnabled nil, got %v", *input.HealthCheckEnabled)
	}
}

func TestBuildPostCreatePatch_SetField(t *testing.T) {
	t.Parallel()
	mem := types.StringValue("512M")
	f := commonAppFields{LimitsMemory: &mem}
	input := buildPostCreatePatch(f)
	if input.LimitsMemory == nil {
		t.Fatal("expected LimitsMemory non-nil")
	}
	if *input.LimitsMemory != "512M" {
		t.Errorf("expected LimitsMemory=%q, got %q", "512M", *input.LimitsMemory)
	}
}

func TestBuildPostCreatePatch_DockerfileTargetBuild(t *testing.T) {
	t.Parallel()
	target := types.StringValue("production")
	f := commonAppFields{DockerfileTargetBuild: &target}
	input := buildPostCreatePatch(f)
	if input.DockerfileTargetBuild == nil {
		t.Fatal("expected DockerfileTargetBuild non-nil")
	}
	if *input.DockerfileTargetBuild != "production" {
		t.Errorf("expected DockerfileTargetBuild=%q, got %q", "production", *input.DockerfileTargetBuild)
	}
}

func TestBuildPostCreatePatch_MaxRestartCount(t *testing.T) {
	t.Parallel()
	n := types.Int64Value(3)
	f := commonAppFields{MaxRestartCount: &n}
	input := buildPostCreatePatch(f)
	if input.MaxRestartCount == nil {
		t.Fatal("expected MaxRestartCount non-nil")
	}
	if *input.MaxRestartCount != 3 {
		t.Errorf("expected MaxRestartCount=3, got %d", *input.MaxRestartCount)
	}
}

func TestBuildPostCreatePatch_TraefikCertificateResolver(t *testing.T) {
	t.Parallel()
	unset := buildPostCreatePatch(commonAppFields{})
	if unset.TraefikCertificateResolver != nil {
		t.Fatal("unset resolver was included")
	}
	null := types.StringNull()
	if in := buildPostCreatePatch(commonAppFields{TraefikCertificateResolver: &null}); in.TraefikCertificateResolver != nil {
		t.Fatal("null resolver was included")
	}
	cloudflare := types.StringValue("cloudflare")
	in := buildPostCreatePatch(commonAppFields{TraefikCertificateResolver: &cloudflare})
	if in.TraefikCertificateResolver == nil || *in.TraefikCertificateResolver != "cloudflare" {
		t.Fatalf("cloudflare: %#v", in.TraefikCertificateResolver)
	}
	none := types.StringValue("none")
	in = buildPostCreatePatch(commonAppFields{TraefikCertificateResolver: &none})
	if in.TraefikCertificateResolver == nil || *in.TraefikCertificateResolver != "none" {
		t.Fatalf("none: %#v", in.TraefikCertificateResolver)
	}
}

func TestAddApplicationSettingUpdateFields_TraefikCertificateResolver(t *testing.T) {
	t.Parallel()
	cloudflare := types.StringValue("cloudflare")
	same := types.StringValue("cloudflare")
	none := types.StringValue("none")
	null := types.StringNull()

	var unchanged client.UpdateApplicationInput
	addApplicationSettingUpdateFields(
		commonAppFields{TraefikCertificateResolver: &cloudflare},
		commonAppFields{TraefikCertificateResolver: &same},
		&unchanged,
	)
	if unchanged.TraefikCertificateResolver != nil {
		t.Fatal("unchanged resolver was sent")
	}

	var changed client.UpdateApplicationInput
	addApplicationSettingUpdateFields(
		commonAppFields{TraefikCertificateResolver: &none},
		commonAppFields{TraefikCertificateResolver: &cloudflare},
		&changed,
	)
	if changed.TraefikCertificateResolver == nil || *changed.TraefikCertificateResolver != "none" {
		t.Fatalf("changed: %#v", changed.TraefikCertificateResolver)
	}

	var bothNull client.UpdateApplicationInput
	addApplicationSettingUpdateFields(
		commonAppFields{TraefikCertificateResolver: &null},
		commonAppFields{TraefikCertificateResolver: &null},
		&bothNull,
	)
	if bothNull.TraefikCertificateResolver != nil {
		t.Fatal("null resolver was sent")
	}
}

// Update calls buildUpdateInput. The helper test above stays green if that call is removed.
func TestBuildUpdateInput_TraefikCertificateResolver(t *testing.T) {
	t.Parallel()
	cloudflare := types.StringValue("cloudflare")
	same := types.StringValue("cloudflare")
	none := types.StringValue("none")
	null := types.StringNull()

	unchangedPlan := commonAppFields{TraefikCertificateResolver: &cloudflare}
	unchangedState := commonAppFields{TraefikCertificateResolver: &same}
	fillNilFields(&unchangedPlan)
	fillNilFields(&unchangedState)
	if got := buildUpdateInput(unchangedPlan, unchangedState); got.TraefikCertificateResolver != nil {
		t.Fatal("unchanged resolver was sent")
	}

	changedPlan := commonAppFields{TraefikCertificateResolver: &none}
	changedState := commonAppFields{TraefikCertificateResolver: &cloudflare}
	fillNilFields(&changedPlan)
	fillNilFields(&changedState)
	got := buildUpdateInput(changedPlan, changedState)
	if got.TraefikCertificateResolver == nil || *got.TraefikCertificateResolver != "none" {
		t.Fatalf("changed: %#v", got.TraefikCertificateResolver)
	}

	nullPlan := commonAppFields{TraefikCertificateResolver: &null}
	nullState := commonAppFields{TraefikCertificateResolver: &null}
	fillNilFields(&nullPlan)
	fillNilFields(&nullState)
	if got := buildUpdateInput(nullPlan, nullState); got.TraefikCertificateResolver != nil {
		t.Fatal("null resolver was sent")
	}
}

func TestBuildPostCreatePatch_NullField(t *testing.T) {
	t.Parallel()
	null := types.StringNull()
	f := commonAppFields{LimitsMemory: &null}
	input := buildPostCreatePatch(f)
	if input.LimitsMemory != nil {
		t.Errorf("expected LimitsMemory nil for null value, got %v", *input.LimitsMemory)
	}
}

func TestBuildPostCreatePatch_UnknownField(t *testing.T) {
	t.Parallel()
	unk := types.StringUnknown()
	f := commonAppFields{LimitsMemory: &unk}
	input := buildPostCreatePatch(f)
	if input.LimitsMemory != nil {
		t.Errorf("expected LimitsMemory nil for unknown value, got %v", *input.LimitsMemory)
	}
}

func TestBuildPostCreatePatch_WebhookSecrets(t *testing.T) {
	t.Parallel()
	gh := types.StringValue("my-gh-secret")
	f := commonAppFields{ManualWebhookSecretGitHub: &gh}
	input := buildPostCreatePatch(f)
	if input.ManualWebhookSecretGitHub == nil {
		t.Fatal("expected ManualWebhookSecretGitHub non-nil")
	}
	if *input.ManualWebhookSecretGitHub != "my-gh-secret" {
		t.Errorf("got %q", *input.ManualWebhookSecretGitHub)
	}
}

func TestFlattenRestartLimitFields(t *testing.T) {
	t.Parallel()

	t.Run("MaxRestartCount nil API", func(t *testing.T) {
		t.Parallel()
		var dest types.Int64
		flattenRestartLimitFields(&client.Application{}, commonAppFields{MaxRestartCount: &dest})
		if !dest.IsNull() {
			t.Errorf("MaxRestartCount = %v, want null", dest)
		}
	})

	t.Run("MaxRestartCount 3", func(t *testing.T) {
		t.Parallel()
		var dest types.Int64
		n := int64(3)
		flattenRestartLimitFields(&client.Application{MaxRestartCount: &n}, commonAppFields{MaxRestartCount: &dest})
		if dest.IsNull() || dest.ValueInt64() != 3 {
			t.Errorf("MaxRestartCount = %v, want 3", dest)
		}
	})

	t.Run("RestartLimitReached nil", func(t *testing.T) {
		t.Parallel()
		var dest types.Bool
		flattenRestartLimitFields(&client.Application{}, commonAppFields{RestartLimitReached: &dest})
		if !dest.IsNull() {
			t.Errorf("RestartLimitReached = %v, want null (not false)", dest)
		}
	})

	t.Run("RestartLimitReached true", func(t *testing.T) {
		t.Parallel()
		var dest types.Bool
		v := true
		flattenRestartLimitFields(&client.Application{RestartLimitReached: &v}, commonAppFields{RestartLimitReached: &dest})
		if dest.IsNull() || !dest.ValueBool() {
			t.Errorf("RestartLimitReached = %v, want true", dest)
		}
	})

	t.Run("RestartLimitReached false", func(t *testing.T) {
		t.Parallel()
		var dest types.Bool
		v := false
		flattenRestartLimitFields(&client.Application{RestartLimitReached: &v}, commonAppFields{RestartLimitReached: &dest})
		if dest.IsNull() || dest.ValueBool() {
			t.Errorf("RestartLimitReached = %v, want false", dest)
		}
	})

	t.Run("ContainerPresent nil", func(t *testing.T) {
		t.Parallel()
		var dest types.Bool
		flattenRestartLimitFields(&client.Application{}, commonAppFields{ContainerPresent: &dest})
		if !dest.IsNull() {
			t.Errorf("ContainerPresent = %v, want null (not false)", dest)
		}
	})

	t.Run("ContainerPresent true", func(t *testing.T) {
		t.Parallel()
		var dest types.Bool
		v := true
		flattenRestartLimitFields(&client.Application{ContainerPresent: &v}, commonAppFields{ContainerPresent: &dest})
		if dest.IsNull() || !dest.ValueBool() {
			t.Errorf("ContainerPresent = %v, want true", dest)
		}
	})

	t.Run("ContainerPresent false", func(t *testing.T) {
		t.Parallel()
		var dest types.Bool
		v := false
		flattenRestartLimitFields(&client.Application{ContainerPresent: &v}, commonAppFields{ContainerPresent: &dest})
		if dest.IsNull() || dest.ValueBool() {
			t.Errorf("ContainerPresent = %v, want false", dest)
		}
	})

	t.Run("dest pointers nil", func(t *testing.T) {
		t.Parallel()
		n := int64(3)
		yes, no := true, false
		flattenRestartLimitFields(&client.Application{
			MaxRestartCount:     &n,
			RestartLimitReached: &yes,
			ContainerPresent:    &no,
		}, commonAppFields{})
	})

	t.Run("preserve configured when API is 10", func(t *testing.T) {
		t.Parallel()
		dest := types.Int64Value(3)
		n := int64(10)
		flattenRestartLimitFields(&client.Application{MaxRestartCount: &n}, commonAppFields{
			MaxRestartCount:              &dest,
			PreserveConfiguredMaxRestart: true,
		})
		if dest.IsNull() || dest.IsUnknown() || dest.ValueInt64() != 3 {
			t.Errorf("MaxRestartCount = %v, want 3 (preserve configured when API is 10)", dest)
		}
	})

	t.Run("overwrite from API when not preserve", func(t *testing.T) {
		t.Parallel()
		dest := types.Int64Value(3)
		n := int64(10)
		flattenRestartLimitFields(&client.Application{MaxRestartCount: &n}, commonAppFields{
			MaxRestartCount:              &dest,
			PreserveConfiguredMaxRestart: false,
		})
		if dest.IsNull() || dest.IsUnknown() || dest.ValueInt64() != 10 {
			t.Errorf("MaxRestartCount = %v, want 10 (API wins when preserve is false)", dest)
		}
	})

	t.Run("unknown dest takes API 10", func(t *testing.T) {
		t.Parallel()
		dest := types.Int64Unknown()
		n := int64(10)
		flattenRestartLimitFields(&client.Application{MaxRestartCount: &n}, commonAppFields{
			MaxRestartCount:              &dest,
			PreserveConfiguredMaxRestart: true,
		})
		if dest.IsNull() || dest.IsUnknown() || dest.ValueInt64() != 10 {
			t.Errorf("MaxRestartCount = %v, want 10 (unknown dest takes API)", dest)
		}
	})
}

func TestFlattenRestartLimitFields_OmitsAPIKeepsKnownDest(t *testing.T) {
	t.Parallel()
	dest := types.Int64Value(3)
	flattenRestartLimitFields(&client.Application{}, commonAppFields{MaxRestartCount: &dest})
	if dest.IsNull() || dest.ValueInt64() != 3 {
		t.Errorf("MaxRestartCount = %v, want 3 (preserve configured when API omits)", dest)
	}
}

// Coolify >= v4.3.21 returns 0 (restart limit disabled). Coolify v4.3.0
// through v4.3.20 returned 10. JSON omitempty does not apply on decode, so
// an explicit 0 is a pointer to 0, not a nil omitted field.
func TestFlattenRestartLimitFields_GetZeroVsGetTen(t *testing.T) {
	t.Parallel()

	t.Run("GET 0 new Coolify default", func(t *testing.T) {
		t.Parallel()
		var dest types.Int64
		n := int64(0)
		flattenRestartLimitFields(&client.Application{MaxRestartCount: &n}, commonAppFields{MaxRestartCount: &dest})
		if dest.IsNull() || dest.IsUnknown() || dest.ValueInt64() != 0 {
			t.Errorf("MaxRestartCount = %v, want 0 (v4.3.21 default, restart limit disabled)", dest)
		}
	})

	t.Run("GET 10 former Coolify default", func(t *testing.T) {
		t.Parallel()
		var dest types.Int64
		n := int64(10)
		flattenRestartLimitFields(&client.Application{MaxRestartCount: &n}, commonAppFields{MaxRestartCount: &dest})
		if dest.IsNull() || dest.IsUnknown() || dest.ValueInt64() != 10 {
			t.Errorf("MaxRestartCount = %v, want 10 (v4.3.0 through v4.3.20 default)", dest)
		}
	})

	t.Run("GET omitted stays null", func(t *testing.T) {
		t.Parallel()
		var dest types.Int64
		flattenRestartLimitFields(&client.Application{}, commonAppFields{MaxRestartCount: &dest})
		if !dest.IsNull() {
			t.Errorf("MaxRestartCount = %v, want null (omitted field is not the new 0 default)", dest)
		}
	})
}

func TestFlattenDomainPortOverrides(t *testing.T) {
	t.Parallel()

	t.Run("GET map populates Terraform map", func(t *testing.T) {
		t.Parallel()
		var dest types.Map
		overrides := map[string]int64{
			"https://app.example.com": 3000,
			"https://api.example.com": 8080,
		}
		flattenDomainPortOverrides(overrides, &dest)
		if dest.IsNull() || dest.IsUnknown() {
			t.Fatalf("DomainPortOverrides = %v, want map", dest)
		}
		elems := dest.Elements()
		if len(elems) != 2 {
			t.Fatalf("DomainPortOverrides len = %d, want 2", len(elems))
		}
		gotApp, ok := elems["https://app.example.com"].(types.Int64)
		if !ok || gotApp.IsNull() || gotApp.ValueInt64() != 3000 {
			t.Errorf("https://app.example.com = %v, want 3000", elems["https://app.example.com"])
		}
		gotAPI, ok := elems["https://api.example.com"].(types.Int64)
		if !ok || gotAPI.IsNull() || gotAPI.ValueInt64() != 8080 {
			t.Errorf("https://api.example.com = %v, want 8080", elems["https://api.example.com"])
		}
	})

	t.Run("missing stays null", func(t *testing.T) {
		t.Parallel()
		var dest types.Map
		flattenDomainPortOverrides(nil, &dest)
		if !dest.IsNull() {
			t.Errorf("DomainPortOverrides = %v, want null", dest)
		}
	})

	t.Run("nil map pointer stays null", func(t *testing.T) {
		t.Parallel()
		var dest types.Map
		var empty map[string]int64
		flattenDomainPortOverrides(empty, &dest)
		if !dest.IsNull() {
			t.Errorf("DomainPortOverrides = %v, want null", dest)
		}
	})

	t.Run("empty map is empty not null", func(t *testing.T) {
		t.Parallel()
		var dest types.Map
		overrides := map[string]int64{}
		flattenDomainPortOverrides(overrides, &dest)
		if dest.IsNull() || dest.IsUnknown() {
			t.Fatalf("DomainPortOverrides = %v, want empty map", dest)
		}
		if len(dest.Elements()) != 0 {
			t.Errorf("DomainPortOverrides len = %d, want 0", len(dest.Elements()))
		}
	})

	t.Run("dest pointer nil", func(t *testing.T) {
		t.Parallel()
		overrides := map[string]int64{"https://app.example.com": 3000}
		flattenDomainPortOverrides(overrides, nil)
	})
}

// ---------------------------------------------------------------------------
// #357: flattenApplicationCommon
// ---------------------------------------------------------------------------

// newDefaultFields returns a commonAppFields with all required pointer fields
// initialized to sensible defaults for flatten testing.
func newDefaultFields() (commonAppFields, *applicationCommonModel) {
	m := &applicationCommonModel{}
	f := m.common()
	return f, m
}

func TestFlattenApplicationCommon_DomainPortOverrides(t *testing.T) {
	t.Parallel()

	t.Run("GET map present", func(t *testing.T) {
		t.Parallel()
		f, _ := newDefaultFields()
		app := &client.Application{
			UUID:                "uuid-1",
			Name:                "app",
			DomainPortOverrides: client.DomainPortOverridesMap{"https://app.example.com": 3000},
		}
		flattenApplicationCommon(app, f)
		if f.DomainPortOverrides == nil || f.DomainPortOverrides.IsNull() || f.DomainPortOverrides.IsUnknown() {
			t.Fatalf("DomainPortOverrides = %v, want map", f.DomainPortOverrides)
		}
		elems := f.DomainPortOverrides.Elements()
		got, ok := elems["https://app.example.com"].(types.Int64)
		if !ok || got.IsNull() || got.ValueInt64() != 3000 {
			t.Errorf("https://app.example.com = %v, want 3000", elems["https://app.example.com"])
		}
	})

	t.Run("omitted stays null", func(t *testing.T) {
		t.Parallel()
		f, _ := newDefaultFields()
		app := &client.Application{
			UUID: "uuid-1",
			Name: "app",
		}
		flattenApplicationCommon(app, f)
		if f.DomainPortOverrides == nil || !f.DomainPortOverrides.IsNull() {
			t.Errorf("DomainPortOverrides = %v, want null", f.DomainPortOverrides)
		}
	})
}

func TestFlattenApplicationCommon_PreservesEquivalentDomains(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		configured string
		known      bool
		api        string
		ports      string
		isStatic   bool
		overrides  client.DomainPortOverridesMap
		want       string
	}{
		{
			name:       "host and scheme case",
			configured: "HTTPS://App.Example.com/Path",
			known:      true,
			api:        "https://app.example.com/Path",
			want:       "HTTPS://App.Example.com/Path",
		},
		{
			name:       "comma spacing",
			configured: "https://a.example.com, https://b.example.com",
			known:      true,
			api:        "https://a.example.com,https://b.example.com",
			want:       "https://a.example.com, https://b.example.com",
		},
		{
			name:       "path case is a real change",
			configured: "https://app.example.com/Old",
			known:      true,
			api:        "https://app.example.com/New",
			want:       "https://app.example.com/New",
		},
		{
			name:       "order is a real change",
			configured: "https://a.example.com,https://b.example.com",
			known:      true,
			api:        "https://b.example.com,https://a.example.com",
			want:       "https://b.example.com,https://a.example.com",
		},
		{
			name: "import adopts the API list",
			api:  "https://app.example.com",
			want: "https://app.example.com",
		},
		{
			name:       "cleared domains",
			configured: "https://app.example.com",
			known:      true,
			api:        "",
			want:       "",
		},
		{
			name:       "port kept when override matches",
			configured: "https://App.Example.com:8443/Path",
			known:      true,
			api:        "https://app.example.com/Path",
			overrides:  client.DomainPortOverridesMap{"https://app.example.com/Path": 8443},
			want:       "https://App.Example.com:8443/Path",
		},
		{
			name:       "non-default port kept when override map is omitted",
			configured: "https://app.example.com:9000",
			known:      true,
			api:        "https://app.example.com",
			ports:      "8000",
			want:       "https://app.example.com:9000",
		},
		{
			name:       "secondary exposed port kept when override map is omitted",
			configured: "https://app.example.com:8000",
			known:      true,
			api:        "https://app.example.com",
			ports:      "8080,8000",
			want:       "https://app.example.com:8000",
		},
		{
			name:       "port kept when returned map is empty and port is the first exposed port",
			configured: "https://app.example.com:8000",
			known:      true,
			api:        "https://app.example.com",
			ports:      "8000,8080",
			overrides:  client.DomainPortOverridesMap{},
			want:       "https://app.example.com:8000",
		},
		{
			name:       "port dropped when returned map is empty and only a secondary exposed port matches",
			configured: "https://app.example.com:8000",
			known:      true,
			api:        "https://app.example.com",
			ports:      "8080,8000",
			overrides:  client.DomainPortOverridesMap{},
			want:       "https://app.example.com",
		},
		{
			name:       "static app uses port 80 when the returned map has no entry",
			configured: "https://app.example.com:80",
			known:      true,
			api:        "https://app.example.com",
			ports:      "8000",
			isStatic:   true,
			overrides:  client.DomainPortOverridesMap{},
			want:       "https://app.example.com:80",
		},
		{
			name:       "static app drops a non-80 port when the returned map has no entry",
			configured: "https://app.example.com:8000",
			known:      true,
			api:        "https://app.example.com",
			ports:      "8000",
			isStatic:   true,
			overrides:  client.DomainPortOverridesMap{},
			want:       "https://app.example.com",
		},
		{
			name:       "static app keeps a non-80 port when the override map is omitted",
			configured: "https://app.example.com:8000",
			known:      true,
			api:        "https://app.example.com",
			ports:      "8000",
			isStatic:   true,
			want:       "https://app.example.com:8000",
		},
		{
			name:       "legacy inline API port takes precedence over exposed ports",
			configured: "https://app.example.com:8000",
			known:      true,
			api:        "https://app.example.com:9000",
			ports:      "8000",
			want:       "https://app.example.com:9000",
		},
		{
			name:       "port dropped when override differs",
			configured: "https://app.example.com:8443",
			known:      true,
			api:        "https://app.example.com",
			ports:      "8443",
			overrides:  client.DomainPortOverridesMap{"https://app.example.com": 9000},
			want:       "https://app.example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, _ := newDefaultFields()
			if tt.known {
				*f.Domains = types.StringValue(tt.configured)
			}
			flattenApplicationCommon(&client.Application{
				UUID:                "uuid-1",
				Name:                "app",
				Domains:             tt.api,
				PortsExposes:        tt.ports,
				IsStatic:            &tt.isStatic,
				DomainPortOverrides: tt.overrides,
			}, f)
			if f.Domains.ValueString() != tt.want {
				t.Errorf("domains = %q, want %q", f.Domains.ValueString(), tt.want)
			}
		})
	}
}

func TestFlattenApplicationCommon_BasicFields(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	app := &client.Application{
		UUID:            "uuid-1",
		Name:            "my-app",
		Description:     "test app",
		Domains:         "https://app.example.com",
		ProjectUUID:     "proj-1",
		ServerUUID:      "srv-1",
		EnvironmentName: "production",
		Status:          "running",
	}

	flattenApplicationCommon(app, f)

	if f.UUID.ValueString() != "uuid-1" {
		t.Errorf("UUID = %q, want %q", f.UUID.ValueString(), "uuid-1")
	}
	if f.Name.ValueString() != "my-app" {
		t.Errorf("Name = %q, want %q", f.Name.ValueString(), "my-app")
	}
	if f.Description.ValueString() != "test app" {
		t.Errorf("Description = %q, want %q", f.Description.ValueString(), "test app")
	}
	if f.ProjectUUID.ValueString() != "proj-1" {
		t.Errorf("ProjectUUID = %q, want %q", f.ProjectUUID.ValueString(), "proj-1")
	}
	if f.Status.ValueString() != "running" {
		t.Errorf("Status = %q, want %q", f.Status.ValueString(), "running")
	}
}

func TestFlattenApplicationCommon_NilAPIBoolDefaults(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	app := &client.Application{
		UUID:                "uuid-1",
		Name:                "app",
		HealthCheckEnabled:  nil, // API returns nil
		IsAutoDeployEnabled: nil, // API returns nil
	}

	flattenApplicationCommon(app, f)

	// HealthCheckEnabled nil -> defaults to false
	if f.HealthCheckEnabled.ValueBool() != false {
		t.Errorf("HealthCheckEnabled = %v, want false for nil API value", f.HealthCheckEnabled.ValueBool())
	}
	if f.IsAutoDeployEnabled.IsNull() || !f.IsAutoDeployEnabled.ValueBool() {
		t.Errorf("IsAutoDeployEnabled = %v, want true for nil API value", f.IsAutoDeployEnabled)
	}
}

func TestFlattenApplicationCommon_EmptyDockerfileLocationPreservesState(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	existing := types.StringValue("RnJvbSBub2RlOjIw")
	f.DockerfileLocation = &existing // Set the pointer (base model doesn't include it)

	app := &client.Application{
		UUID: "uuid-1",
		Name: "app",
		// DockerfileLocation is empty string from API (not returned on GET)
	}

	flattenApplicationCommon(app, f)

	// State should be preserved when API returns empty.
	if f.DockerfileLocation.ValueString() != "RnJvbSBub2RlOjIw" {
		t.Errorf("DockerfileLocation = %q, want preserved state value", f.DockerfileLocation.ValueString())
	}
}

func TestFlattenApplicationCommon_EmptyProjectUUIDPreservesState(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	existing := types.StringValue("proj-original")
	*f.ProjectUUID = existing

	app := &client.Application{
		UUID:        "uuid-1",
		Name:        "app",
		ProjectUUID: "", // API omits immutable field
	}

	flattenApplicationCommon(app, f)

	if f.ProjectUUID.ValueString() != "proj-original" {
		t.Errorf("ProjectUUID = %q, want preserved %q", f.ProjectUUID.ValueString(), "proj-original")
	}
}

// #575: preserve configured webhook secret when API hides it (empty GET).
func TestFlattenApplicationCommon_WebhookSecretPreserveWhenEmpty(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	*f.ManualWebhookSecretGitHub = types.StringValue("user-configured-secret")

	app := &client.Application{
		UUID: "uuid-1",
		Name: "app",
		// ManualWebhookSecretGitHub omitted / empty (no read:sensitive)
	}

	flattenApplicationCommon(app, f)

	if f.ManualWebhookSecretGitHub.ValueString() != "user-configured-secret" {
		t.Errorf("ManualWebhookSecretGitHub = %q, want preserved user value", f.ManualWebhookSecretGitHub.ValueString())
	}
}

// #575: seed null state when GET returns the secret (root/read:sensitive).
func TestFlattenApplicationCommon_WebhookSecretSeedsFromAPI(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	*f.ManualWebhookSecretGitHub = types.StringNull()

	app := &client.Application{
		UUID:                      "uuid-1",
		Name:                      "app",
		ManualWebhookSecretGitHub: "server-generated-secret",
	}

	flattenApplicationCommon(app, f)

	if f.ManualWebhookSecretGitHub.ValueString() != "server-generated-secret" {
		t.Errorf("ManualWebhookSecretGitHub = %q, want server-generated-secret", f.ManualWebhookSecretGitHub.ValueString())
	}
}

// #577: seed null state from API for import/read of build fields.
func TestFlattenApplicationCommon_SeedsBuildFieldsFromAPI(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	// Simulate post-import null state.
	*f.BaseDirectory = types.StringNull()
	*f.PublishDirectory = types.StringNull()
	*f.WatchPaths = types.StringNull()
	bc := types.StringNull()
	sc := types.StringNull()
	f.BuildCommand = &bc
	f.StartCommand = &sc

	app := &client.Application{
		UUID:             "uuid-1",
		Name:             "app",
		BaseDirectory:    "/mockup",
		PublishDirectory: "dist",
		WatchPaths:       "/src",
		BuildCommand:     "npm run build",
		StartCommand:     "node server.js",
	}

	flattenApplicationCommon(app, f)

	if f.BaseDirectory.ValueString() != "/mockup" {
		t.Errorf("BaseDirectory = %q, want /mockup", f.BaseDirectory.ValueString())
	}
	if f.PublishDirectory.ValueString() != "dist" {
		t.Errorf("PublishDirectory = %q, want dist", f.PublishDirectory.ValueString())
	}
	if f.WatchPaths.ValueString() != "/src" {
		t.Errorf("WatchPaths = %q, want /src", f.WatchPaths.ValueString())
	}
	if f.BuildCommand.ValueString() != "npm run build" {
		t.Errorf("BuildCommand = %q, want npm run build", f.BuildCommand.ValueString())
	}
	if f.StartCommand.ValueString() != "node server.js" {
		t.Errorf("StartCommand = %q, want node server.js", f.StartCommand.ValueString())
	}
}

// #577: do not force Coolify default "/" into null base_directory on create.
func TestFlattenApplicationCommon_BaseDirectoryDefaultNotSeeded(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	*f.BaseDirectory = types.StringNull()

	app := &client.Application{
		UUID:          "uuid-1",
		Name:          "app",
		BaseDirectory: "/",
	}

	flattenApplicationCommon(app, f)

	if !f.BaseDirectory.IsNull() {
		t.Errorf("BaseDirectory = %q, want null when API is default /", f.BaseDirectory.ValueString())
	}
}

func TestFlattenApplicationCommon_GitRepositoryNormalization(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	git := types.StringValue("https://github.com/org/repo")
	f.GitRepository = &git // Set the pointer (base model doesn't include it)

	app := &client.Application{
		UUID:          "uuid-1",
		Name:          "app",
		GitRepository: "org/repo", // Coolify strips the prefix
	}

	flattenApplicationCommon(app, f)

	// State has full URL, API returns bare slug; resolveGitRepository should preserve state.
	if f.GitRepository.ValueString() != "https://github.com/org/repo" {
		t.Errorf("GitRepository = %q, want preserved full URL", f.GitRepository.ValueString())
	}
}

func TestFlattenApplicationCommon_RedeployOnUpdatePreservation(t *testing.T) {
	t.Parallel()

	t.Run("null becomes false", func(t *testing.T) {
		t.Parallel()
		f, _ := newDefaultFields()
		null := types.BoolNull()
		*f.RedeployOnUpdate = null

		app := &client.Application{UUID: "uuid-1", Name: "app"}
		flattenApplicationCommon(app, f)

		if f.RedeployOnUpdate.ValueBool() != false {
			t.Errorf("RedeployOnUpdate = %v, want false for null", f.RedeployOnUpdate.ValueBool())
		}
	})

	t.Run("unknown becomes false", func(t *testing.T) {
		t.Parallel()
		f, _ := newDefaultFields()
		unk := types.BoolUnknown()
		*f.RedeployOnUpdate = unk

		app := &client.Application{UUID: "uuid-1", Name: "app"}
		flattenApplicationCommon(app, f)

		if f.RedeployOnUpdate.ValueBool() != false {
			t.Errorf("RedeployOnUpdate = %v, want false for unknown", f.RedeployOnUpdate.ValueBool())
		}
	})

	t.Run("true is preserved", func(t *testing.T) {
		t.Parallel()
		f, _ := newDefaultFields()
		tr := types.BoolValue(true)
		*f.RedeployOnUpdate = tr

		app := &client.Application{UUID: "uuid-1", Name: "app"}
		flattenApplicationCommon(app, f)

		if f.RedeployOnUpdate.ValueBool() != true {
			t.Errorf("RedeployOnUpdate = %v, want true (preserved)", f.RedeployOnUpdate.ValueBool())
		}
	})
}

// ---------------------------------------------------------------------------
// #357: flattenLimitsAndHealth
// ---------------------------------------------------------------------------

func TestFlattenLimitsAndHealth_NilHealthCheckEnabledDefault(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	app := &client.Application{HealthCheckEnabled: nil}

	flattenLimitsAndHealth(app, f)

	if f.HealthCheckEnabled.ValueBool() != false {
		t.Errorf("HealthCheckEnabled = %v, want false for nil API value", f.HealthCheckEnabled.ValueBool())
	}
}

func TestFlattenLimitsAndHealth_SetHealthCheckEnabled(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	tr := true
	app := &client.Application{HealthCheckEnabled: &tr}

	flattenLimitsAndHealth(app, f)

	if f.HealthCheckEnabled.ValueBool() != true {
		t.Errorf("HealthCheckEnabled = %v, want true", f.HealthCheckEnabled.ValueBool())
	}
}

func TestFlattenLimitsAndHealth_HealthCheckHostDefault(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	app := &client.Application{HealthCheckHost: ""}

	flattenLimitsAndHealth(app, f)

	if f.HealthCheckHost.ValueString() != "localhost" {
		t.Errorf("HealthCheckHost = %q, want %q", f.HealthCheckHost.ValueString(), "localhost")
	}
}

// ---------------------------------------------------------------------------
// #357: flattenExtendedDefaults
// ---------------------------------------------------------------------------

func TestFlattenExtendedDefaults_RedirectDefault(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	app := &client.Application{Redirect: ""}

	flattenExtendedDefaults(app, f)

	if f.Redirect.ValueString() != "both" {
		t.Errorf("Redirect = %q, want %q", f.Redirect.ValueString(), "both")
	}
}

func TestFlattenExtendedDefaults_InstantDeployNullDefaultsFalse(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	null := types.BoolNull()
	*f.InstantDeploy = null
	app := &client.Application{}

	flattenExtendedDefaults(app, f)

	if f.InstantDeploy.ValueBool() != false {
		t.Errorf("InstantDeploy = %v, want false for null", f.InstantDeploy.ValueBool())
	}
}

func TestFlattenExtendedDefaults_ConnectToDockerNetworkNilDefault(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	app := &client.Application{ConnectToDockerNetwork: nil}

	flattenExtendedDefaults(app, f)

	if f.ConnectToDockerNetwork.ValueBool() != false {
		t.Errorf("ConnectToDockerNetwork = %v, want false for nil API value", f.ConnectToDockerNetwork.ValueBool())
	}
}

func TestFlattenExtendedDefaults_BoolWithAPIValue(t *testing.T) {
	t.Parallel()
	f, _ := newDefaultFields()
	tr := true
	app := &client.Application{IsStatic: &tr}

	flattenExtendedDefaults(app, f)

	if f.IsStatic.ValueBool() != true {
		t.Errorf("IsStatic = %v, want true from API", f.IsStatic.ValueBool())
	}
}

// ---------------------------------------------------------------------------
// custom_labels auto-encoding: flatten preserves user's raw value
// ---------------------------------------------------------------------------

func TestFlattenExtendedFields_DockerfileRawPreserved(t *testing.T) {
	t.Parallel()
	raw := "FROM alpine"
	apiBase64 := base64.StdEncoding.EncodeToString([]byte(raw))

	df := types.StringValue(raw)
	f, _ := newDefaultFields()
	f.Dockerfile = &df

	app := &client.Application{Dockerfile: apiBase64}
	flattenExtendedFields(app, f)

	if f.Dockerfile.ValueString() != raw {
		t.Errorf("Dockerfile = %q, want user's raw value %q", f.Dockerfile.ValueString(), raw)
	}
}

func TestFlattenExtendedFields_CustomLabelsRawPreserved(t *testing.T) {
	t.Parallel()
	raw := "traefik.enable=true\ntraefik.port=80"
	apiBase64 := base64.StdEncoding.EncodeToString([]byte(raw))

	labels := types.StringValue(raw)
	f, _ := newDefaultFields()
	f.CustomLabels = &labels

	app := &client.Application{CustomLabels: apiBase64}
	flattenExtendedFields(app, f)

	if f.CustomLabels.ValueString() != raw {
		t.Errorf("CustomLabels = %q, want user's raw value %q", f.CustomLabels.ValueString(), raw)
	}
}

func TestFlattenExtendedFields_CustomLabelsExternalChange(t *testing.T) {
	t.Parallel()
	userRaw := "traefik.enable=true"
	externalRaw := "traefik.enable=false"
	apiBase64 := base64.StdEncoding.EncodeToString([]byte(externalRaw))

	labels := types.StringValue(userRaw)
	f, _ := newDefaultFields()
	f.CustomLabels = &labels

	app := &client.Application{CustomLabels: apiBase64}
	flattenExtendedFields(app, f)

	if f.CustomLabels.ValueString() != externalRaw {
		t.Errorf("CustomLabels = %q, want decoded external value %q", f.CustomLabels.ValueString(), externalRaw)
	}
}

func TestFlattenExtendedFields_CustomLabelsEmptyAPIPreservesState(t *testing.T) {
	t.Parallel()
	labels := types.StringValue("my-labels")
	f, _ := newDefaultFields()
	f.CustomLabels = &labels

	app := &client.Application{CustomLabels: ""}
	flattenExtendedFields(app, f)

	if f.CustomLabels.ValueString() != "my-labels" {
		t.Errorf("CustomLabels = %q, want preserved state value %q", f.CustomLabels.ValueString(), "my-labels")
	}
}

func TestFlattenExtendedFields_CustomNginxRawPreserved(t *testing.T) {
	t.Parallel()
	raw := "server { listen 80; location / { return 200; } }"
	apiBase64 := base64.StdEncoding.EncodeToString([]byte(raw))

	nginx := types.StringValue(raw)
	f, _ := newDefaultFields()
	f.CustomNginxConfiguration = &nginx

	app := &client.Application{CustomNginxConfiguration: apiBase64}
	flattenExtendedFields(app, f)

	if f.CustomNginxConfiguration.ValueString() != raw {
		t.Errorf("CustomNginxConfiguration = %q, want user's raw value %q", f.CustomNginxConfiguration.ValueString(), raw)
	}
}

func TestFlattenExtendedFields_CustomNginxExternalChange(t *testing.T) {
	t.Parallel()
	userRaw := "server { listen 80; }"
	externalRaw := "server { listen 443; }"
	apiBase64 := base64.StdEncoding.EncodeToString([]byte(externalRaw))

	nginx := types.StringValue(userRaw)
	f, _ := newDefaultFields()
	f.CustomNginxConfiguration = &nginx

	app := &client.Application{CustomNginxConfiguration: apiBase64}
	flattenExtendedFields(app, f)

	if f.CustomNginxConfiguration.ValueString() != externalRaw {
		t.Errorf("CustomNginxConfiguration = %q, want decoded external value %q", f.CustomNginxConfiguration.ValueString(), externalRaw)
	}
}

func TestFlattenExtendedFields_CustomNginxEmptyAPIPreservesState(t *testing.T) {
	t.Parallel()
	nginx := types.StringValue("server {}")
	f, _ := newDefaultFields()
	f.CustomNginxConfiguration = &nginx

	app := &client.Application{CustomNginxConfiguration: ""}
	flattenExtendedFields(app, f)

	if f.CustomNginxConfiguration.ValueString() != "server {}" {
		t.Errorf("CustomNginxConfiguration = %q, want preserved state value %q", f.CustomNginxConfiguration.ValueString(), "server {}")
	}
}

func TestFlattenExtendedFields_DockerComposeCustomCommandsImport(t *testing.T) {
	t.Parallel()

	start := types.StringNull()
	build := types.StringNull()
	app := client.Application{
		DockerComposeCustomStartCommand: "docker compose up -d",
		DockerComposeCustomBuildCommand: "docker compose build",
	}

	flattenExtendedFields(&app, commonAppFields{
		DockerComposeCustomStartCommand: &start,
		DockerComposeCustomBuildCommand: &build,
	})

	if start.IsNull() || start.ValueString() != "docker compose up -d" {
		t.Errorf("docker_compose_custom_start_command = %q null=%v, want seeded command", start.ValueString(), start.IsNull())
	}
	if build.IsNull() || build.ValueString() != "docker compose build" {
		t.Errorf("docker_compose_custom_build_command = %q null=%v, want seeded command", build.ValueString(), build.IsNull())
	}
}

func TestFlattenExtendedFields_DockerfileTargetBuildImport(t *testing.T) {
	t.Parallel()

	target := types.StringNull()
	app := client.Application{DockerfileTargetBuild: "production"}

	flattenExtendedFields(&app, commonAppFields{DockerfileTargetBuild: &target})

	if target.IsNull() || target.ValueString() != "production" {
		t.Errorf("dockerfile_target_build = %q null=%v, want production", target.ValueString(), target.IsNull())
	}
}

func TestFlattenExtendedFields_DockerComposeLocationImport(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		apiValue  string
		wantNull  bool
		wantValue string
	}{
		{
			name:      "default seeds computed state",
			apiValue:  "/docker-compose.yaml",
			wantValue: "/docker-compose.yaml",
		},
		{
			name:      "non-default seeds import state",
			apiValue:  "/compose.yaml",
			wantValue: "/compose.yaml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			location := types.StringNull()
			app := client.Application{
				DockerComposeLocation: tt.apiValue,
			}

			flattenExtendedFields(&app, commonAppFields{
				DockerComposeLocation: &location,
			})

			if tt.wantNull {
				if !location.IsNull() {
					t.Fatalf("docker_compose_location = %q, want null", location.ValueString())
				}
				return
			}

			if location.IsNull() {
				t.Fatal("docker_compose_location is null, want non-null value")
			}
			if location.ValueString() != tt.wantValue {
				t.Errorf(
					"docker_compose_location = %q, want %q",
					location.ValueString(),
					tt.wantValue,
				)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// custom_labels + custom_nginx_configuration: update input encoding
// ---------------------------------------------------------------------------

func TestBuildUpdateInput_EncodesCustomLabels(t *testing.T) {
	t.Parallel()
	raw := "traefik.enable=true"
	planLabels := types.StringValue(raw)
	stateLabels := types.StringValue("old-labels")
	plan := commonAppFields{CustomLabels: &planLabels}
	state := commonAppFields{CustomLabels: &stateLabels}
	fillNilFields(&plan)
	fillNilFields(&state)

	input := buildUpdateInput(plan, state)

	if input.CustomLabels == nil {
		t.Fatal("expected CustomLabels to be set in update input")
	}
	// The value should be base64-encoded.
	decoded, err := base64.StdEncoding.DecodeString(*input.CustomLabels)
	if err != nil {
		t.Fatalf("CustomLabels is not valid base64: %v", err)
	}
	if string(decoded) != raw {
		t.Errorf("decoded CustomLabels = %q, want %q", string(decoded), raw)
	}
}

func TestBuildUpdateInput_EncodesCustomNginxConfiguration(t *testing.T) {
	t.Parallel()
	raw := "server { listen 80; }"
	planNginx := types.StringValue(raw)
	stateNginx := types.StringValue("old-config")
	plan := commonAppFields{CustomNginxConfiguration: &planNginx}
	state := commonAppFields{CustomNginxConfiguration: &stateNginx}
	fillNilFields(&plan)
	fillNilFields(&state)

	input := buildUpdateInput(plan, state)

	if input.CustomNginxConfiguration == nil {
		t.Fatal("expected CustomNginxConfiguration to be set in update input")
	}
	decoded, err := base64.StdEncoding.DecodeString(*input.CustomNginxConfiguration)
	if err != nil {
		t.Fatalf("CustomNginxConfiguration is not valid base64: %v", err)
	}
	if string(decoded) != raw {
		t.Errorf("decoded CustomNginxConfiguration = %q, want %q", string(decoded), raw)
	}
}

// fillNilFields initializes nil pointer fields in commonAppFields to prevent
// panics in buildUpdateInput. Uses the same zero values for plan and state so
// they compare equal (no diff generated for unrelated fields).
func fillNilFields(f *commonAppFields) {
	zero := types.StringNull()
	zeroBool := types.BoolNull()
	zeroInt := types.Int64Null()
	setStr := func(p **types.String) {
		if *p == nil {
			*p = &zero
		}
	}
	setBool := func(p **types.Bool) {
		if *p == nil {
			*p = &zeroBool
		}
	}
	setInt := func(p **types.Int64) {
		if *p == nil {
			*p = &zeroInt
		}
	}
	setStr(&f.UUID)
	setStr(&f.Name)
	setStr(&f.Description)
	setStr(&f.PortsExposes)
	setStr(&f.Domains)
	setStr(&f.InstallCommand)
	setStr(&f.BuildCommand)
	setStr(&f.StartCommand)
	setStr(&f.Status)
	setStr(&f.ProjectUUID)
	setStr(&f.ServerUUID)
	setStr(&f.EnvironmentName)
	setStr(&f.LimitsMemory)
	setStr(&f.LimitsMemorySwap)
	setInt(&f.LimitsMemorySwappiness)
	setStr(&f.LimitsMemoryReservation)
	setStr(&f.LimitsCPUs)
	setStr(&f.LimitsCPUSet)
	setInt(&f.LimitsCPUShares)
	setBool(&f.HealthCheckEnabled)
	setStr(&f.HealthCheckPath)
	setStr(&f.HealthCheckPort)
	setInt(&f.HealthCheckInterval)
	setInt(&f.HealthCheckTimeout)
	setInt(&f.HealthCheckRetries)
	setInt(&f.HealthCheckStartPeriod)
	setStr(&f.HealthCheckCommand)
	setStr(&f.HealthCheckHost)
	setStr(&f.HealthCheckMethod)
	setStr(&f.HealthCheckResponseText)
	setInt(&f.HealthCheckReturnCode)
	setStr(&f.HealthCheckScheme)
	setStr(&f.HealthCheckType)
	setBool(&f.IsAutoDeployEnabled)
	setStr(&f.BaseDirectory)
	setStr(&f.Dockerfile)
	setStr(&f.DockerRegistryImageTag)
	setStr(&f.DockerComposeDomains)
	setStr(&f.GitCommitSha)
	setStr(&f.PublishDirectory)
	setStr(&f.WatchPaths)
	setStr(&f.PreviewURLTemplate)
	setStr(&f.CustomDockerRunOptions)
	setStr(&f.CustomLabels)
	setStr(&f.CustomNetworkAliases)
	setStr(&f.CustomNginxConfiguration)
	setStr(&f.PortsMappings)
	setBool(&f.ConnectToDockerNetwork)
	setStr(&f.Redirect)
	setStr(&f.StaticImage)
	setBool(&f.IsStatic)
	setBool(&f.IsSPA)
	setBool(&f.IsForceHTTPSEnabled)
	setBool(&f.IsHTTPBasicAuthEnabled)
	setStr(&f.HTTPBasicAuthUsername)
	setStr(&f.HTTPBasicAuthPassword)
	setStr(&f.PreDeploymentCommand)
	setStr(&f.PreDeploymentCommandContainer)
	setStr(&f.PostDeploymentCommand)
	setStr(&f.PostDeploymentCommandContainer)
	setStr(&f.ManualWebhookSecretBitbucket)
	setStr(&f.ManualWebhookSecretGitea)
	setStr(&f.ManualWebhookSecretGitHub)
	setStr(&f.ManualWebhookSecretGitLab)
	setBool(&f.ForceDomainOverride)
	setBool(&f.IsContainerLabelEscapeEnabled)
	setBool(&f.IsPreserveRepositoryEnabled)
	setBool(&f.UseBuildServer)
	setBool(&f.InstantDeploy)
	setBool(&f.RedeployOnUpdate)
	setStr(&f.DockerfileLocation)
}

func TestFlattenCoolify48_CustomDockerBuildOptions(t *testing.T) {
	t.Parallel()
	stored := "--pull"
	unknown := types.StringUnknown()
	f := commonAppFields{CustomDockerBuildOptions: &unknown}
	flattenCoolify48ApplicationSettings(&client.Application{CustomDockerBuildOptions: &stored}, f)
	if unknown.ValueString() != stored {
		t.Fatalf("read value = %#v, want %s", unknown, stored)
	}

	configured := types.StringValue("--cache-from type=local")
	hidden := commonAppFields{CustomDockerBuildOptions: &configured}
	flattenCoolify48ApplicationSettings(&client.Application{}, hidden)
	if configured.ValueString() != "--cache-from type=local" {
		t.Fatalf("hidden read replaced state: %#v", configured)
	}

	withheld := types.StringValue("--pull")
	kept := commonAppFields{WithholdCoolify48: true, CustomDockerBuildOptions: &withheld}
	other := "--cache-to=type=inline"
	flattenCoolify48ApplicationSettings(&client.Application{CustomDockerBuildOptions: &other}, kept)
	if withheld.ValueString() != "--pull" {
		t.Fatalf("withheld read = %#v, want --pull", withheld)
	}
}
