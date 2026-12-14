package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
)

// maxBufferedResponse bounds the settings and health responses Handler reads
// before it answers.
const maxBufferedResponse = 16 * 1024 * 1024

// Handler answers legacy app plugin calls from the app settings API.
type Handler struct {
	// API serves app settings API requests. Handler passes it copies of the
	// legacy request, with their path and, for settings and health, their
	// method changed, so it must authenticate them as the caller of the legacy
	// endpoint: from the request's context or its headers.
	API http.Handler
}

// Serve answers a legacy call. Like the legacy endpoints, it first loads the
// plugin's settings, which the API authorizes as an app access check, and
// answers 404 when they do not exist, since only enabled plugins have
// settings. It then serves the call from the matching settings subresource.
func (h *Handler) Serve(w http.ResponseWriter, r *http.Request, namespace string, call Call) {
	if err := call.validate(); err != nil || namespace == "" {
		writeError(w, http.StatusBadRequest, "Invalid plugin request")
		return
	}
	if !h.settingsExist(w, r, namespace, call.PluginID) {
		return
	}
	switch call.Subresource {
	case Health:
		h.health(w, r, namespace, call)
	case Resources:
		h.API.ServeHTTP(w, apiRequest(r, call.APIPath(namespace)))
	}
}

func (h *Handler) settingsExist(w http.ResponseWriter, r *http.Request, namespace, pluginID string) bool {
	rsp, err := h.get(r, SettingsPath(namespace, pluginID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to get plugin settings")
		return false
	}
	switch rsp.status {
	case http.StatusOK:
		return true
	case http.StatusNotFound:
		writeError(w, http.StatusNotFound, "Plugin is not enabled")
	default:
		writeError(w, rsp.status, rsp.errorMessage())
	}
	return false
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
	rsp, err := h.get(r, call.APIPath(namespace))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to check plugin health")
		return
	}
	var result healthCheckResult
	if (rsp.status != http.StatusOK && rsp.status != http.StatusBadRequest) ||
		json.Unmarshal(rsp.body.Bytes(), &result) != nil || result.Kind != "HealthCheckResult" {
		if rsp.status < http.StatusBadRequest {
			writeError(w, http.StatusInternalServerError, "Invalid plugin health response")
			return
		}
		writeError(w, rsp.status, rsp.errorMessage())
		return
	}
	payload := map[string]any{
		"status":  result.Status,
		"message": result.Message,
	}
	if len(result.Details) > 0 {
		payload["details"] = result.Details
	}
	writeJSON(w, rsp.status, payload)
}

// get makes a GET request to the API and reads the response.
func (h *Handler) get(r *http.Request, path string) (*bufferedResponse, error) {
	req := apiRequest(r, path)
	req.Method = http.MethodGet
	req.Body = http.NoBody
	req.ContentLength = 0
	req.Header.Del("Content-Type")
	req.Header.Del("Content-Length")
	// The body is decoded here, so it must not come back compressed.
	req.Header.Del("Accept-Encoding")
	req.Header.Set("Accept", "application/json")

	rsp := &bufferedResponse{header: http.Header{}}
	h.API.ServeHTTP(rsp, req)
	if rsp.err != nil {
		return nil, rsp.err
	}
	if rsp.status == 0 {
		rsp.status = http.StatusOK
	}
	return rsp, nil
}

// apiRequest copies the legacy request to path. The query is kept, since the
// plugin resource call passes it on.
func apiRequest(r *http.Request, path string) *http.Request {
	req := r.Clone(r.Context())
	u := *r.URL
	u.Path = path
	u.RawPath = ""
	req.URL = &u
	req.RequestURI = u.RequestURI()
	return req
}

var errResponseTooLarge = errors.New("API response too large")

type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
	err    error
}

func (b *bufferedResponse) Header() http.Header { return b.header }

func (b *bufferedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bufferedResponse) Write(p []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	if b.body.Len()+len(p) > maxBufferedResponse {
		b.err = errResponseTooLarge
		return 0, b.err
	}
	return b.body.Write(p)
}

// Flush lets API handlers that flush their response write to this one.
func (b *bufferedResponse) Flush() {}

// errorMessage is the message of a Kubernetes status response, or the status
// text when the response has none.
func (b *bufferedResponse) errorMessage() string {
	var status struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(b.body.Bytes(), &status) == nil && status.Message != "" {
		return status.Message
	}
	return http.StatusText(b.status)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"message": message})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
