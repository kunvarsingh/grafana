package appplugin

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana/pkg/apiserver/rest"
	"github.com/grafana/grafana/pkg/services/featuremgmt"
	"github.com/grafana/grafana/pkg/tests/apis"
	"github.com/grafana/grafana/pkg/util/testutil"
)

var legacyRoutePaths = []string{"/health", "/resources", "/resources/items"}

func legacyRequest(helper *apis.K8sTestHelper, path string) apis.K8sResponse[map[string]any] {
	return apis.DoRequest(helper, apis.RequestParams{User: helper.Org1.Admin, Path: "/api/plugins/" + testAppID + path}, &map[string]any{})
}

// With appplugins.loadApiFromAPIs, the legacy health and resources endpoints
// of an app plugin load its settings from the API. In unified-only storage the
// legacy settings table stays empty, so only the API knows the app is enabled.
func TestIntegrationAppPluginLegacyRoutes(t *testing.T) {
	testutil.SkipIntegrationTestInShortMode(t)

	helper := setupHelperWithPlugin(t, rest.Mode5, testAppSetup{noBackend: true}, featuremgmt.FlagApppluginsLoadApiFromAPIs)

	for _, path := range legacyRoutePaths {
		rsp := legacyRequest(helper, path)
		require.Equal(t, http.StatusBadRequest, rsp.Response.StatusCode, path)
		require.Equal(t, "plugin is not enabled", (*rsp.Result)["message"], path)
	}

	enableTestApp(t, helper)

	// The settings the legacy table does not have get each call to the plugin.
	requireCallsReachTheApp(t, helper)
}

// An auto-enabled app serves the legacy endpoints before its settings are
// saved, as it does without appplugins.loadApiFromAPIs.
func TestIntegrationAppPluginLegacyRoutesAutoEnabled(t *testing.T) {
	testutil.SkipIntegrationTestInShortMode(t)

	for _, mode := range []rest.DualWriterMode{rest.Mode0, rest.Mode5} {
		t.Run(fmt.Sprintf("mode %d", mode), func(t *testing.T) {
			helper := setupHelperWithPlugin(t, mode, testAppSetup{noBackend: true, autoEnabled: true}, featuremgmt.FlagApppluginsLoadApiFromAPIs)
			requireCallsReachTheApp(t, helper)
		})
	}
}

// requireCallsReachTheApp checks that each legacy call gets past the settings
// to the app, which is loaded without its backend and so fails each call.
func requireCallsReachTheApp(t *testing.T, helper *apis.K8sTestHelper) {
	t.Helper()
	rsp := legacyRequest(helper, "/health")
	require.Equal(t, http.StatusInternalServerError, rsp.Response.StatusCode, string(rsp.Body))
	require.Equal(t, map[string]any{"message": "Plugin unavailable"}, *rsp.Result)
	for _, path := range []string{"/resources", "/resources/items"} {
		rsp := legacyRequest(helper, path)
		require.Equal(t, http.StatusInternalServerError, rsp.Response.StatusCode, "%s: %s", path, rsp.Body)
		require.Equal(t, "An error occurred within the plugin", (*rsp.Result)["message"], path)
	}
}

// Without appplugins.loadApiFromAPIs, the legacy endpoints read the legacy
// settings table, which does not have the settings the API saved.
func TestIntegrationAppPluginLegacyRoutesFlagDisabled(t *testing.T) {
	testutil.SkipIntegrationTestInShortMode(t)

	helper := setupHelperWithPlugin(t, rest.Mode5, testAppSetup{noBackend: true})
	enableTestApp(t, helper)

	for _, path := range legacyRoutePaths {
		rsp := legacyRequest(helper, path)
		require.Equal(t, http.StatusNotFound, rsp.Response.StatusCode, path)
		require.Equal(t, "Plugin setting not found", (*rsp.Result)["message"], path)
	}
}
