package plugins

import (
	"encoding/json"
	"net/http"

	"github.com/grafana/grafana/pkg/legacyapi/internal/upstream"
)

// Handler answers legacy app plugin calls from the app settings API.
type Handler struct {
	// API serves app settings API requests. Handler passes it copies of the
	// legacy request with their path changed, so it must authenticate them as
	// the caller of the legacy endpoint: from the request's context or its
	// headers.
	API http.Handler
}

// Serve answers a legacy call from the matching settings subresource, which
// authorizes app access and refuses apps that are not enabled, as the legacy
// endpoints do.
func (h *Handler) Serve(w http.ResponseWriter, r *http.Request, namespace string, call Call) {
	if err := call.validate(); err != nil || namespace == "" {
		upstream.WriteError(w, http.StatusBadRequest, "Invalid plugin request")
		return
	}
	switch call.Subresource {
	case Health:
		h.health(w, r, namespace, call)
	case Resources:
		h.API.ServeHTTP(w, resourceRequest(r, call.APIPath(namespace)))
	}
}

// healthCheckResult is the settings health subresource's response.
type healthCheckResult struct {
	Kind    string          `json:"kind"`
	Status  string          `json:"status"`
	Message string          `json:"message"`
	Details json.RawMessage `json:"details,omitempty"`
}

// health answers in the legacy shape: the plugin's status, message and
// details, with 400 when the plugin is not healthy.
func (h *Handler) health(w http.ResponseWriter, r *http.Request, namespace string, call Call) {
	rsp, err := upstream.Do(h.API, r, http.MethodGet, call.APIPath(namespace), nil, nil)
	if err != nil {
		upstream.WriteError(w, http.StatusInternalServerError, "Failed to check plugin health")
		return
	}
	var result healthCheckResult
	if (rsp.Status != http.StatusOK && rsp.Status != http.StatusBadRequest) ||
		json.Unmarshal(rsp.Body, &result) != nil || result.Kind != "HealthCheckResult" {
		if rsp.Status < http.StatusBadRequest {
			upstream.WriteError(w, http.StatusInternalServerError, "Invalid plugin health response")
			return
		}
		upstream.WriteUpstreamError(w, rsp)
		return
	}
	payload := map[string]any{
		"status":  result.Status,
		"message": result.Message,
	}
	if len(result.Details) > 0 {
		payload["details"] = result.Details
	}
	upstream.WriteJSON(w, rsp.Status, payload)
}

// resourceRequest copies the legacy request to path. Unlike upstream.Do, it
// keeps the method, body and query, since the plugin resource call passes
// them on, and the response is streamed to the caller.
func resourceRequest(r *http.Request, path string) *http.Request {
	req := r.Clone(r.Context())
	u := *r.URL
	u.Path = path
	u.RawPath = ""
	req.URL = &u
	req.RequestURI = u.RequestURI()
	return req
}
