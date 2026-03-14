package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func TestWebSocketApprovalFlow(t *testing.T) {
	s := New([]string{"connection_id", "destination"}, "", nil, "")

	// Use the server's ServeHTTP directly
	ts := httptest.NewServer(s)
	defer ts.Close()

	wsURL := strings.Replace(ts.URL, "http", "ws", 1) + "/approval"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer conn.Close()

	// Send request with all strict fields present
	req := approvalRequest{
		ConnectionID: "conn-123",
		Destination:  "server.example.com:443",
	}
	require.NoError(t, conn.WriteJSON(req))

	var resp approvalResponse
	require.NoError(t, conn.ReadJSON(&resp))
	require.True(t, resp.Approved)
	require.ElementsMatch(t, []string{"connection_id", "destination"}, resp.StrictFields)
	require.Len(t, resp.MissingStrict, 0)

	// Send another request missing a strict field on the same connection
	req2 := approvalRequest{
		ConnectionID: "conn-456",
	}
	require.NoError(t, conn.WriteJSON(req2))

	var resp2 approvalResponse
	require.NoError(t, conn.ReadJSON(&resp2))
	require.False(t, resp2.Approved)
	require.Contains(t, resp2.MissingStrict, "destination")
}

func TestAdminAPI_Validation(t *testing.T) {
	s := New([]string{}, "", nil, "")
	ts := httptest.NewServer(http.HandlerFunc(s.ServeHTTP))
	defer ts.Close()

	// Try to set an invalid field
	bad := map[string][]string{"strict_fields": {"unknown_field"}}
	data, _ := json.Marshal(bad)
	resp, err := http.Post(ts.URL+"/admin/strict-fields", "application/json", strings.NewReader(string(data)))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)

	// Valid fields should succeed
	good := map[string][]string{"strict_fields": {"connection_id", "client_region"}}
	data, _ = json.Marshal(good)
	resp2, err := http.Post(ts.URL+"/admin/strict-fields", "application/json", strings.NewReader(string(data)))
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)
}


func TestAdminAPI(t *testing.T) {
	s := New([]string{}, "", nil, "")

	// Create admin server using s.AdminMux() or use s.ServeHTTP with prefix
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/admin/") {
			// Route to adminMux; but Server's ServeHTTP does that, so:
			s.ServeHTTP(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	// GET current strict fields
	resp, err := http.Get(ts.URL + "/admin/strict-fields")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var getResp struct {
		StrictFields []string `json:"strict_fields"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&getResp))
	require.Empty(t, getResp.StrictFields)

	// POST new strict fields
	postData := map[string][]string{"strict_fields": {"connection_id", "timestamp", "daemon_version"}}
	jsonData, _ := json.Marshal(postData)
	resp2, err := http.Post(ts.URL+"/admin/strict-fields", "application/json", strings.NewReader(string(jsonData)))
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode)

	// GET again
	resp3, err := http.Get(ts.URL + "/admin/strict-fields")
	require.NoError(t, err)
	defer resp3.Body.Close()
	var getResp2 struct {
		StrictFields []string `json:"strict_fields"`
	}
	require.NoError(t, json.NewDecoder(resp3.Body).Decode(&getResp2))
	require.ElementsMatch(t, []string{"connection_id", "timestamp", "daemon_version"}, getResp2.StrictFields)
}
