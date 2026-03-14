package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/gorilla/websocket"
)

// allowedStrictFields lists all metadata field names that can be set as strict.
var allowedStrictFields = map[string]struct{}{
	"connection_id":     {},
	"client_region":     {},
	"destination":       {},
	"network_protocol":  {},
	"timestamp":         {},
	"daemon_version":    {},
	"daemon_platform":   {},
}

// Config represents the JSON configuration file.
type Config struct {
	StrictFields []string `json:"strict_fields"`
}

// approvalRequest mirrors client's payload.
type approvalRequest struct {
	ConnectionID    string `json:"connection_id"`
	ClientRegion    string `json:"client_region,omitempty"`
	Destination     string `json:"destination,omitempty"`
	NetworkProtocol string `json:"network_protocol,omitempty"`
	Timestamp       string `json:"timestamp,omitempty"`
	DaemonVersion   string `json:"daemon_version,omitempty"`
	DaemonPlatform  string `json:"daemon_platform,omitempty"`
}

// approvalResponse is sent back to the client.
type approvalResponse struct {
	Approved      bool     `json:"approved"`
	StrictFields  []string `json:"strict_fields,omitempty"`
	MissingStrict []string `json:"missing_strict,omitempty"`
}

// Server implements the DOIP approval server with admin API and optional GUI.
type Server struct {
	mu            sync.RWMutex
	strictFields  map[string]struct{}
	upgrader      websocket.Upgrader
	adminMux      *http.ServeMux
	wsHandler     func(http.ResponseWriter, *http.Request)
	staticDir     string // path to GUI static files
	logger        *log.Logger
	configPath    string     // path to JSON config file
	stopWatching  chan struct{} // used to stop the config watcher goroutine
}

// New creates a new server instance.
// Parameters:
//   - strictFields: initial strict fields (used if configPath is empty or config load fails)
//   - staticDir: directory for static GUI files
//   - logger: optional logger (uses default if nil)
//   - configPath: optional path to JSON config file for dynamic strict fields reloading
func New(strictFields []string, staticDir string, logger *log.Logger, configPath string) *Server {
	if logger == nil {
		logger = log.New(os.Stdout, "[approval] ", log.Flags())
	}
	fields := make(map[string]struct{}, len(strictFields))
	for _, f := range strictFields {
		fields[f] = struct{}{}
	}
	s := &Server{
		strictFields: fields,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
		staticDir:    staticDir,
		logger:       logger,
		configPath:   configPath,
		stopWatching: make(chan struct{}),
	}
	s.adminMux = http.NewServeMux()
	s.adminMux.HandleFunc("/admin/strict-fields", s.handleAdminStrictFields)
	s.wsHandler = s.handleWebSocket

	// If config path provided, load it and start watching for changes
	if configPath != "" {
		if loadedFields, err := s.loadConfigFile(configPath); err == nil {
			s.setStrictFields(loadedFields)
			logger.Printf("[config] loaded strict fields from %s: %v", configPath, loadedFields)
			// Start the watcher in a goroutine
			go s.watchConfig()
		} else if !os.IsNotExist(err) {
			logger.Printf("[config] warning: failed to load config file %s: %v", configPath, err)
		} else {
			logger.Printf("[config] config file %s does not exist; using initial strict fields", configPath)
		}
	}

	return s
}

// ServeHTTP routes requests to admin API, WebSocket, or static files.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Admin API under /admin/*
	if strings.HasPrefix(r.URL.Path, "/admin/") {
		s.adminMux.ServeHTTP(w, r)
		return
	}
	// WebSocket endpoint
	if r.URL.Path == "/ws" || r.URL.Path == "/approval" {
		s.wsHandler(w, r)
		return
	}
	// Serve static files
	if s.staticDir != "" {
		fs := http.StripPrefix("/", http.FileServer(http.Dir(s.staticDir)))
		fs.ServeHTTP(w, r)
		return
	}
	http.NotFound(w, r)
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.logger.Printf("WebSocket upgrade failed: %v", err)
		return
	}
	defer conn.Close()

	for {
		var req approvalRequest
		if err := conn.ReadJSON(&req); err != nil {
			// EOF or client closed connection is expected, no need to log error
			break
		}

		missing := s.missingStrict(&req)
		approved := len(missing) == 0

		resp := approvalResponse{
			Approved:      approved,
			StrictFields:  s.getStrictFields(),
			MissingStrict: missing,
		}
		if err := conn.WriteJSON(resp); err != nil {
			s.logger.Printf("failed to write approval response: %v", err)
			break
		}
	}
}

func (s *Server) handleAdminStrictFields(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"strict_fields": s.getStrictFields(),
		})
	case http.MethodPost:
		var payload struct {
			StrictFields []string `json:"strict_fields"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		// Validate each field is allowed
		for _, f := range payload.StrictFields {
			if _, ok := allowedStrictFields[f]; !ok {
				http.Error(w, "invalid strict field: "+f, http.StatusBadRequest)
				return
			}
		}
		s.setStrictFields(payload.StrictFields)
		s.logger.Printf("strict fields updated: %v", payload.StrictFields)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// setStrictFields updates the strict set.
func (s *Server) setStrictFields(fields []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.strictFields = make(map[string]struct{}, len(fields))
	for _, f := range fields {
		s.strictFields[f] = struct{}{}
	}
}

// loadConfigFile reads and parses the JSON config file, returning the strict fields.
func (s *Server) loadConfigFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	// Validate each field is allowed
	for _, f := range cfg.StrictFields {
		if _, ok := allowedStrictFields[f]; !ok {
			return nil, fmt.Errorf("invalid strict field: %s", f)
		}
	}
	return cfg.StrictFields, nil
}

// watchConfig watches the config file for changes and reloads strict fields dynamically.
func (s *Server) watchConfig() {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		s.logger.Printf("[config] failed to create watcher: %v", err)
		return
	}
	defer watcher.Close()

	if err := watcher.Add(s.configPath); err != nil {
		s.logger.Printf("[config] failed to watch %s: %v", s.configPath, err)
		return
	}
	s.logger.Printf("[config] watching %s for changes", s.configPath)

	for {
		select {
		case <-s.stopWatching:
			return
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			// React to file writes or creation
			if event.Op&(fsnotify.Write|fsnotify.Create) != 0 {
				// Small debounce: wait a tad to avoid partial writes
				time.Sleep(100 * time.Millisecond)
				fields, err := s.loadConfigFile(s.configPath)
				if err != nil {
					s.logger.Printf("[config] reload error: %v", err)
					continue
				}
				s.setStrictFields(fields)
				s.logger.Printf("[config] reloaded strict fields: %v", fields)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			s.logger.Printf("[config] watcher error: %v", err)
		}
	}
}

// getStrictFields returns a copy of current strict fields.
func (s *Server) getStrictFields() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.strictFields))
	for f := range s.strictFields {
		out = append(out, f)
	}
	return out
}

// missingStrict checks required fields in the request.
func (s *Server) missingStrict(req *approvalRequest) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var missing []string
	for field := range s.strictFields {
		present := false
		switch field {
		case "connection_id":
			present = req.ConnectionID != ""
		case "client_region":
			present = req.ClientRegion != ""
		case "destination":
			present = req.Destination != ""
		case "network_protocol":
			present = req.NetworkProtocol != ""
		case "timestamp":
			present = req.Timestamp != ""
		case "daemon_version":
			present = req.DaemonVersion != ""
		case "daemon_platform":
			present = req.DaemonPlatform != ""
		default:
			// Unknown field: consider not present
			present = false
		}
		if !present {
			missing = append(missing, field)
		}
	}
	return missing
}

// Close stops background goroutines like the config file watcher.
func (s *Server) Close() error {
	if s.stopWatching != nil {
		close(s.stopWatching)
	}
	return nil
}
