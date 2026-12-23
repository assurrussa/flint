"""Run the local Go smoke tests without inheriting application or fixture settings."""
import json
import os
from pathlib import Path
import subprocess
import sys

from fixture_env import fixture_environment
from release_modules import CORE


# Use exact names and check the result. go test -run succeeds even when a test was renamed.
CASES = {
    ".": ("TestMinimalPanelAndRootProvider", "TestModuleNavigationAndSlots", "TestModelWithHostAuth",
          "TestHostRoutesUseLaravelNamesAndPolicies", "TestRouteGroupsKeepEachPermission",
          "TestGroupPolicyRunsBeforeRecordChecks", "TestInvalidHostRouteDeclarations",
          "TestNamedPanelTargets", "TestStandaloneScreens", "TestStandaloneScreenDefaults",
          "TestGridListSelection", "TestGridCustomQueryAndNavigation"),
    "e2etest": ("TestAccessReplicaExportRevocation",
                "TestRolePreviewRequiresGlobalGrantWithoutCatalogueManagement",
                "TestModelFieldsRegistrationFailure", "TestModelFieldsDoctorAndPanel",
                "TestInspectorFlashBoundToCurrentPage", "TestEmailPolicyUpgradeWithSession",
                "TestSocialProviderRetirement"),
    "examples/minimal": ("TestOptionalAbout",),
    "examples/health": ("TestReportAgeAndMissingChecks", "TestOnlyAuthorizedReads"),
    "testdata/docs/orders": ("TestOrders",),
    "benchmarks": ("TestOrderListProfile",),
    "internal/commands": ("TestMakeResourceSuggestedFields", "TestMakeResourceRejectsInvalidFieldSelections",
                          "TestMakeResourceColumnNames"),
    "internal/laravelmodel": ("TestWizardSearchSelection", "TestWizardDraftDependencies",
                              "TestWizardServerPrefix", "TestWizardDraftTransaction"),
    "datagrid": ("TestPaginationConfig", "TestResolveActionsDoesNotPublishPartialResults"),
    "dashboard": ("TestWidgetDefaultWidths", "TestHostLoaders"),
    "form": ("TestPrepareKeepsHostValuesAndDefaultsPrivate", "TestPrepareRejectsMalformedDeclarations",
             "TestNativeControlsKeepStringsAndExplicitValues"),
    "examples/starter/posts": ("TestPostRequestsUseLaravelValidation", "TestPostLifecycleWithoutPanel"),
    "examples/starter/bootstrap": ("TestStarterInspectorRequiresIndependentAccess", "TestStarterTelemetryDefaults"),
    "examples/starter": ("TestStarterFlintCLIHelp", "TestStarterFlintCLIDisabledOperations",
                         "TestStarterLoginFavicon", "TestVenueDraftOptIn", "TestAnalyticsSources",
                         "TestIndependentAdminAndHostSessions"),
    "integrations/analytics": ("TestConsent", "TestExplicitCallback", "TestSiteAccess",
                              "TestRefreshDisconnect", "TestRotatingToken", "TestSearchIndependent",
                              "TestNoSource", "TestReportLifecycle", "TestWrongPeriod", "TestReportPublication", "TestReportBounds",
                              "TestServiceAccounts", "TestReplaceReader", "TestDisconnectDuringCollection",
                              "TestCollectionRetryAfter", "TestLatestDuringPublication", "TestAnalyticsRetryMigration"),
    "integrations/gouploads": ("TestTransportAcceptsOnlyConfiguredStrategies", "TestVerifyCompletedVideoUsesActualBytes"),
    "integrations/mediaresizer": ("TestImageProfileOnlyAdmitsEligibleUploads", "TestProfileNamesMustBeUnique"),
    "integrations/mcp": ("TestDeveloperBuilder", "TestReadTools", "TestResourceSelections"),
    "integrations/authhub": ("TestProviderBindsConfiguredCallback",),
    "integrations/locks": ("TestLaravelPackageUsesCustomStore", "TestLaravelPackageRejectsInvalidSetup"),
    "integrations/notifyhub": ("TestNativeSendSelectsExplicitChannelAndReusesHandoff", "TestAuthMailRepeatsTheExactQueueHandoff"),
    "integrations/oidc": ("TestProviderConfiguration", "TestAuthorizationCodeFlow"),
}


def module_batches(cases):
    # Explicit packages include testdata/docs/orders, which ./... omits.
    batches = {}
    for directory, tests in cases.items():
        package = Path(directory)
        module = next(parent for parent in (package, *package.parents) if (parent / 'go.mod').is_file())
        batches.setdefault(module, {})[package] = tests
    return batches


def check(module, packages, env):
    # A test with the same name in another package cannot satisfy this check.
    paths = {(Path(CORE) / package).as_posix(): tests for package, tests in packages.items()}
    expected = {(path, test) for path, tests in paths.items() for test in tests}
    pattern = "^(" + "|".join(sorted({test for _, test in expected})) + ")$"
    result = subprocess.run(
        [os.environ.get("GO", "go"), "-C", str(module), "test", "-mod=readonly", "-json", "-run", pattern, *paths],
        env=env, stdout=subprocess.PIPE, text=True,
    )
    events = [json.loads(line) for line in result.stdout.splitlines()]
    passed = {(e["Package"], e["Test"]) for e in events if e["Action"] == "pass" and "Test" in e}
    missing = expected - passed
    skipped = {(e["Package"], e["Test"]) for e in events if e["Action"] == "skip" and "Test" in e}
    if result.returncode or missing or skipped:
        for event in events:
            if "Output" in event:
                sys.stderr.write(event["Output"])
        names = ", ".join(f"{pkg}.{test}" for pkg, test in sorted(missing | skipped))
        sys.exit(f"{module}: failed, missing or skipped tests" + (f" ({names})" if names else ""))
    for package, tests in packages.items():
        print(f"ok  {package} ({len(tests)} passed)", flush=True)


def analytics_boundary(env):
    go = os.environ.get("GO", "go")
    module = "github.com/assurrussa/flint/integrations/analytics"
    graph = subprocess.check_output([go, "list", "-mod=readonly", "-deps", "./...", "./examples/minimal"],
                                    env=env, text=True)
    if any(line.startswith((module, "google.golang.org/api/")) for line in graph.splitlines()):
        sys.exit("Core or minimal imports analytics dependencies")
    exports = subprocess.check_output([go, "-C", "integrations/analytics", "list", "-mod=readonly",
                                       "-export", "-deps", "-f", "{{.ImportPath}}|{{.Name}}|{{.Export}}", "./..."],
                                      env=env)
    api = json.loads(subprocess.check_output([go, "run", "-mod=readonly", "./internal/apicheck"],
                                             input=exports, env=env))
    if module not in api:
        sys.exit("Analytics API missing")
    for name, symbols in api.items():
        if name == module or name.startswith(module + "/"):
            for provider in ("google.golang.org/api/", "cloud.google.com/go/", "github.com/spatie/", "golang.org/x/oauth2"):
                if provider in json.dumps(symbols):
                    sys.exit("Analytics public API exposes " + provider)


if __name__ == "__main__":
    environment = fixture_environment()
    environment.setdefault("GOMAXPROCS", "2")
    analytics_boundary(environment)
    if "--boundary-only" in sys.argv:
        sys.exit(0)
    for directory, packages in module_batches(CASES).items():
        check(directory, packages, environment)
