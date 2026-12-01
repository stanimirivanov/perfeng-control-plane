package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
)

// serveTruncatedCatalogPilot creates the test-only candidate by removing
// just the second continuation. Perfeng still serves the real snapshot,
// including the original page count and digest, through its normal handler.
func serveTruncatedCatalogPilot(h http.Handler, w http.ResponseWriter, r *http.Request) {
	response := httptest.NewRecorder()
	h.ServeHTTP(response, r)
	header := response.Header()
	data := response.Body.Bytes()
	if response.Code == http.StatusOK && r.URL.Query().Get("cursor") != "" {
		var page map[string]json.RawMessage
		var position struct {
			Index      int     `json:"index"`
			Cursor     *string `json:"cursor"`
			NextCursor *string `json:"nextCursor"`
		}
		if json.Unmarshal(data, &page) != nil || json.Unmarshal(page["page"], &position) != nil {
			fail(w, http.StatusInternalServerError, "INTERNAL_ERROR")
			return
		}
		if position.Index == 1 {
			position.NextCursor = nil
			var err error
			page["page"], err = json.Marshal(position)
			if err == nil {
				data, err = json.Marshal(page)
			}
			if err != nil {
				fail(w, http.StatusInternalServerError, "INTERNAL_ERROR")
				return
			}
			header.Del("Content-Length")
		}
	}
	for key, values := range header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(response.Code)
	if _, err := w.Write(data); err != nil {
		return
	}
}
