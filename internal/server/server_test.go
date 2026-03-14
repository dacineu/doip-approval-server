package server

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMissingStrict(t *testing.T) {
	cases := []struct {
		name     string
		strict   []string
		req      approvalRequest
		expected []string
	}{
		{
			name:   "missing client_region only",
			strict: []string{"connection_id", "destination", "client_region"},
			req: approvalRequest{
				ConnectionID: "c1",
				Destination:  "d.com:443",
			},
			expected: []string{"client_region"},
		},
		{
			name:   "all present",
			strict: []string{"connection_id", "destination", "client_region"},
			req: approvalRequest{
				ConnectionID: "c2",
				Destination:  "d.com:443",
				ClientRegion: "us",
			},
			expected: []string{},
		},
		{
			name:   "missing connection_id only",
			strict: []string{"connection_id", "destination"},
			req: approvalRequest{
				Destination: "d.com:443",
			},
			expected: []string{"connection_id"},
		},
		{
			name:   "missing destination only",
			strict: []string{"destination"},
			req: approvalRequest{
				ConnectionID: "c3",
			},
			expected: []string{"destination"},
		},
		{
			name:   "multiple missing",
			strict: []string{"connection_id", "destination", "network_protocol"},
			req: approvalRequest{
				ConnectionID: "c4",
			},
			expected: []string{"destination", "network_protocol"},
		},
		{
			name:   "timestamp strict but empty",
			strict: []string{"timestamp"},
			req: approvalRequest{
				ConnectionID: "c5",
			},
			expected: []string{"timestamp"},
		},
		{
			name:   "timestamp strict and present",
			strict: []string{"timestamp"},
			req: approvalRequest{
				ConnectionID: "c6",
				Timestamp:    "2025-01-01T00:00:00Z",
			},
			expected: []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := New(tc.strict, "", nil, "")
			missing := s.missingStrict(&tc.req)

			// Convert to maps for orderless comparison
			expMap := make(map[string]struct{}, len(tc.expected))
			for _, f := range tc.expected {
				expMap[f] = struct{}{}
			}
			gotMap := make(map[string]struct{}, len(missing))
			for _, f := range missing {
				gotMap[f] = struct{}{}
			}
			require.Equal(t, expMap, gotMap)
		})
	}
}

func TestSetGetStrict(t *testing.T) {
	s := New([]string{}, "", nil, "")

	// Set initial
	s.setStrictFields([]string{"timestamp", "daemon_version"})
	got := s.getStrictFields()
	require.Contains(t, got, "timestamp")
	require.Contains(t, got, "daemon_version")
	require.Len(t, got, 2)

	// Update
	s.setStrictFields([]string{"network_protocol"})
	got = s.getStrictFields()
	require.Contains(t, got, "network_protocol")
	require.Len(t, got, 1)
}
