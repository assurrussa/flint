"""Run the local Go smoke tests without inheriting application or fixture settings."""
import json
import os
import subprocess
import sys

from fixture_env import fixture_environment


# Use exact names and check the result. go test -run succeeds even when a test was renamed.
CASES = {
    ".": ("TestMinimalPanelAndRootProvider", "TestModuleNavigationAndSlots", "TestModelWithHostAuth",
          "TestHostRoutesUseLaravelNamesAndPolicies", "TestRouteGroupsKeepEachPermission",
          "TestGroupPolicyRunsBeforeRecordChecks", "TestInvalidHostRouteDeclarations",
          "TestNamedPanelTargets", "TestStandaloneScreens", "TestStandaloneScreenDefaults",
          "TestGridListSelection", "TestGridCustomQueryAndNavigation", "TestAccessReplicaExportRevocation",
          "TestRolePreviewRequiresGlobalGrantWithoutCatalogueManagement"),
    "examples/minimal": ("TestOptionalAbout",),
    "examples/health": ("TestReportAgeAndMissingChecks", "TestOnlyAuthorizedReads"),
    "testdata/docs/orders": ("TestOrders",),
    "benchmarks": ("TestOrderListProfile",),
    "internal/commands": ("TestMakeResourceSuggestedFields", "TestMakeResourceRejectsInvalidFieldSelections"),
    "datagrid": ("TestPaginationConfig", "TestResolveActionsDoesNotPublishPartialResults"),
    "dashboard": ("TestWidgetDefaultWidths", "TestHostLoaders"),
    "form": ("TestPrepareKeepsHostValuesAndDefaultsPrivate", "TestPrepareRejectsMalformedDeclarations",
             "TestNativeControlsKeepStringsAndExplicitValues"),
    "examples/starter/posts": ("TestPostRequestsUseLaravelValidation", "TestPostLifecycleWithoutPanel"),
    "examples/starter": ("TestStarterFlintCLIHelp", "TestStarterFlintCLIDisabledOperations", "TestStarterLoginFavicon"),
    "integrations/gouploads": ("TestTransportAcceptsOnlyConfiguredStrategies", "TestVerifyCompletedVideoUsesActualBytes"),
    "integrations/mediaresizer": ("TestImageProfileOnlyAdmitsEligibleUploads", "TestProfileNamesMustBeUnique"),
    "integrations/mcp": ("TestDeveloperBuilder", "TestReadTools", "TestResourceSelections"),
}


def check(directory, tests, env):
    pattern = "^(" + "|".join(tests) + ")$"
    result = subprocess.run(
        [os.environ.get("GO", "go"), "-C", directory, "test", "-mod=readonly", "-json", "-run", pattern, "."],
        env=env, stdout=subprocess.PIPE, text=True,
    )
    events = [json.loads(line) for line in result.stdout.splitlines()]
    passed = {e.get("Test") for e in events if e["Action"] == "pass"}
    missing = set(tests) - passed
    skipped = {e["Test"] for e in events if e["Action"] == "skip" and "Test" in e}
    if result.returncode or missing or skipped:
        for event in events:
            if "Output" in event:
                sys.stderr.write(event["Output"])
        names = ", ".join(sorted(missing | skipped))
        sys.exit(f"{directory}: failed, missing or skipped tests" + (f" ({names})" if names else ""))
    print(f"ok  {directory} ({len(tests)} passed)", flush=True)


if __name__ == "__main__":
    environment = fixture_environment()
    environment.setdefault("GOMAXPROCS", "2")
    for package, cases in CASES.items():
        check(package, cases, environment)
