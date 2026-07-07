// Package handler implements the HTTP handlers for the EMMA MockAPI service.
package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/LJ-3000/emma/internal/cache"
	"github.com/LJ-3000/emma/internal/canonical"
	"github.com/LJ-3000/emma/internal/config"
	"github.com/LJ-3000/emma/internal/domain"
	"github.com/LJ-3000/emma/internal/headerval"
	"github.com/LJ-3000/emma/internal/problem"
)

const managementPrefix = "/_mockapi/"

// Handler holds the dependencies for all HTTP handlers.
type Handler struct {
	repo  domain.RouteRepository
	cache *cache.CachedRepository // nil if not using cached mode
	cfg   *config.Config
}

// New creates a new Handler.
func New(repo domain.RouteRepository, cached *cache.CachedRepository, cfg *config.Config) *Handler {
	return &Handler{repo: repo, cache: cached, cfg: cfg}
}

// Router returns an http.Handler that routes requests to the appropriate handler.
func (h *Handler) Router() http.Handler {
	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("/healthcheck", h.handleHealthcheck)

	// Management API
	mux.HandleFunc("/_mockapi/routes/bulk", h.handleBulk)
	mux.HandleFunc("/_mockapi/routes/import", h.handleImport)
	mux.HandleFunc("/_mockapi/routes/", h.handleRouteByID)
	mux.HandleFunc("/_mockapi/routes", h.handleRoutes)
	mux.HandleFunc("/_mockapi/logs/", h.handleLogByID)
	mux.HandleFunc("/_mockapi/logs", h.handleLogs)

	// Public mock endpoint (catch-all)
	mux.HandleFunc("/", h.handlePublicMock)

	return mux
}

func (h *Handler) handleHealthcheck(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		w.Header().Set("Allow", "GET, HEAD")
		problem.Write(w, problem.New(http.StatusMethodNotAllowed, "Method Not Allowed", ""))
	}
}

// --- Route Management Handlers ---

func (h *Handler) handleRoutes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.listRoutes(w, r)
	case http.MethodPost:
		h.createRoute(w, r)
	case http.MethodPut:
		h.upsertRoute(w, r)
	default:
		w.Header().Set("Allow", "GET, POST, PUT")
		problem.Write(w, problem.New(http.StatusMethodNotAllowed, "Method Not Allowed", ""))
	}
}

func (h *Handler) handleRouteByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/_mockapi/routes/")
	if id == "" {
		problem.Write(w, problem.BadRequest("route ID is required"))
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getRoute(w, r, id)
	case http.MethodPut:
		h.updateRoute(w, r, id)
	case http.MethodDelete:
		h.deleteRoute(w, r, id)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		problem.Write(w, problem.New(http.StatusMethodNotAllowed, "Method Not Allowed", ""))
	}
}

func (h *Handler) listRoutes(w http.ResponseWriter, r *http.Request) {
	filter := domain.RouteFilter{
		Limit:  100,
		Offset: 0,
	}

	q := r.URL.Query()
	if v := q.Get("enabled"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			problem.Write(w, problem.BadRequest("invalid 'enabled' parameter"))
			return
		}
		filter.Enabled = &b
	} else {
		// Default: show only enabled routes
		enabled := true
		filter.Enabled = &enabled
	}
	if v := q.Get("method"); v != "" {
		m := strings.ToUpper(v)
		filter.Method = &m
	}
	if v := q.Get("path"); v != "" {
		filter.Path = &v
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			problem.Write(w, problem.BadRequest("invalid 'limit' parameter"))
			return
		}
		filter.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			problem.Write(w, problem.BadRequest("invalid 'offset' parameter"))
			return
		}
		filter.Offset = n
	}

	routes, err := h.repo.ListRoutes(r.Context(), filter)
	if err != nil {
		log.Printf("ERROR listing routes: %v", err)
		problem.Write(w, problem.InternalError("failed to list routes"))
		return
	}
	if routes == nil {
		routes = []domain.Route{}
	}
	writeJSON(w, http.StatusOK, routes)
}

func (h *Handler) createRoute(w http.ResponseWriter, r *http.Request) {
	var input domain.RouteInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		problem.Write(w, problem.BadRequest("invalid JSON: "+err.Error()))
		return
	}

	route, validationErr := h.validateAndPrepareRoute(&input)
	if validationErr != nil {
		problem.Write(w, validationErr)
		return
	}

	// Check for conflict with an existing enabled route
	existing, err := h.repo.FindRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
	if err != nil {
		log.Printf("ERROR checking route conflict: %v", err)
		problem.Write(w, problem.InternalError("failed to check for route conflict"))
		return
	}
	if existing != nil {
		problem.Write(w, problem.Conflict(existing.ID))
		return
	}

	// Check for existing disabled route to re-enable
	disabled, err := h.repo.FindDisabledRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
	if err != nil {
		log.Printf("ERROR checking disabled route: %v", err)
		problem.Write(w, problem.InternalError("failed to check for disabled route"))
		return
	}

	if disabled != nil {
		// Re-enable and update
		route.ID = disabled.ID
		updated, err := h.repo.UpdateRoute(r.Context(), disabled.ID, route)
		if err != nil {
			log.Printf("ERROR re-enabling route: %v", err)
			problem.Write(w, problem.InternalError("failed to re-enable route"))
			return
		}
		h.invalidateCache(route.Method, route.Path, route.BodyHash)
		writeJSON(w, http.StatusOK, updated)
		return
	}

	// Create new route
	created, err := h.repo.CreateRoute(r.Context(), route)
	if err != nil {
		log.Printf("ERROR creating route: %v", err)
		problem.Write(w, problem.InternalError("failed to create route"))
		return
	}
	h.invalidateCache(route.Method, route.Path, route.BodyHash)
	w.Header().Set("Location", fmt.Sprintf("/_mockapi/routes/%s", created.ID))
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) getRoute(w http.ResponseWriter, r *http.Request, id string) {
	route, err := h.repo.GetRoute(r.Context(), id)
	if err != nil {
		log.Printf("ERROR getting route: %v", err)
		problem.Write(w, problem.InternalError("failed to get route"))
		return
	}
	if route == nil {
		problem.Write(w, problem.NotFound("route not found"))
		return
	}
	writeJSON(w, http.StatusOK, route)
}

func (h *Handler) updateRoute(w http.ResponseWriter, r *http.Request, id string) {
	existing, err := h.repo.GetRoute(r.Context(), id)
	if err != nil {
		log.Printf("ERROR getting route for update: %v", err)
		problem.Write(w, problem.InternalError("failed to get route"))
		return
	}
	if existing == nil {
		problem.Write(w, problem.NotFound("route not found"))
		return
	}

	var input domain.RouteInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		problem.Write(w, problem.BadRequest("invalid JSON: "+err.Error()))
		return
	}

	route, validationErr := h.validateAndPrepareRoute(&input)
	if validationErr != nil {
		problem.Write(w, validationErr)
		return
	}

	// If the key changed, check for conflicts
	oldMethod := existing.Method
	oldPath := existing.Path
	oldBodyHash := existing.BodyHash
	keyChanged := route.Method != oldMethod || route.Path != oldPath || !bytesEqual(route.BodyHash, oldBodyHash)

	if keyChanged {
		conflict, err := h.repo.FindRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
		if err != nil {
			log.Printf("ERROR checking route conflict: %v", err)
			problem.Write(w, problem.InternalError("failed to check for route conflict"))
			return
		}
		if conflict != nil && conflict.ID != id {
			problem.Write(w, problem.Conflict(conflict.ID))
			return
		}
	}

	updated, err := h.repo.UpdateRoute(r.Context(), id, route)
	if err != nil {
		log.Printf("ERROR updating route: %v", err)
		problem.Write(w, problem.InternalError("failed to update route"))
		return
	}

	// Invalidate both old and new keys
	h.invalidateCache(oldMethod, oldPath, oldBodyHash)
	h.invalidateCache(route.Method, route.Path, route.BodyHash)

	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) deleteRoute(w http.ResponseWriter, r *http.Request, id string) {
	existing, err := h.repo.GetRoute(r.Context(), id)
	if err != nil {
		log.Printf("ERROR getting route for delete: %v", err)
		problem.Write(w, problem.InternalError("failed to get route"))
		return
	}
	if existing == nil {
		problem.Write(w, problem.NotFound("route not found"))
		return
	}

	if err := h.repo.DeleteRoute(r.Context(), id); err != nil {
		log.Printf("ERROR deleting route: %v", err)
		problem.Write(w, problem.InternalError("failed to delete route"))
		return
	}

	h.invalidateCache(existing.Method, existing.Path, existing.BodyHash)
	w.WriteHeader(http.StatusNoContent)
}

// --- Upsert Handler ---

func (h *Handler) upsertRoute(w http.ResponseWriter, r *http.Request) {
	var input domain.RouteInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		problem.Write(w, problem.BadRequest("invalid JSON: "+err.Error()))
		return
	}

	route, validationErr := h.validateAndPrepareRoute(&input)
	if validationErr != nil {
		problem.Write(w, validationErr)
		return
	}

	// Check for existing enabled route
	existing, err := h.repo.FindRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
	if err != nil {
		log.Printf("ERROR checking existing route: %v", err)
		problem.Write(w, problem.InternalError("failed to check for existing route"))
		return
	}

	if existing != nil {
		// Update in place
		updated, err := h.repo.UpdateRoute(r.Context(), existing.ID, route)
		if err != nil {
			log.Printf("ERROR updating route (upsert): %v", err)
			problem.Write(w, problem.InternalError("failed to update route"))
			return
		}
		h.invalidateCache(route.Method, route.Path, route.BodyHash)
		writeJSON(w, http.StatusOK, updated)
		return
	}

	// Check for disabled route to re-enable
	disabled, err := h.repo.FindDisabledRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
	if err != nil {
		log.Printf("ERROR checking disabled route: %v", err)
		problem.Write(w, problem.InternalError("failed to check for disabled route"))
		return
	}

	if disabled != nil {
		route.ID = disabled.ID
		updated, err := h.repo.UpdateRoute(r.Context(), disabled.ID, route)
		if err != nil {
			log.Printf("ERROR re-enabling route (upsert): %v", err)
			problem.Write(w, problem.InternalError("failed to re-enable route"))
			return
		}
		h.invalidateCache(route.Method, route.Path, route.BodyHash)
		writeJSON(w, http.StatusOK, updated)
		return
	}

	// Create new
	created, err := h.repo.CreateRoute(r.Context(), route)
	if err != nil {
		log.Printf("ERROR creating route (upsert): %v", err)
		problem.Write(w, problem.InternalError("failed to create route"))
		return
	}
	h.invalidateCache(route.Method, route.Path, route.BodyHash)
	w.Header().Set("Location", fmt.Sprintf("/_mockapi/routes/%s", created.ID))
	writeJSON(w, http.StatusCreated, created)
}

// --- Bulk Handler ---

func (h *Handler) handleBulk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		problem.Write(w, problem.New(http.StatusMethodNotAllowed, "Method Not Allowed", ""))
		return
	}

	var payload struct {
		Routes []domain.RouteInput `json:"routes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		problem.Write(w, problem.BadRequest("invalid JSON: "+err.Error()))
		return
	}

	if len(payload.Routes) == 0 {
		problem.Write(w, problem.BadRequest("routes array must not be empty"))
		return
	}
	if len(payload.Routes) > h.cfg.MaxBulkRoutes {
		problem.Write(w, problem.BadRequest(fmt.Sprintf("batch size %d exceeds maximum of %d", len(payload.Routes), h.cfg.MaxBulkRoutes)))
		return
	}

	// Validate all routes upfront
	routes := make([]*domain.Route, len(payload.Routes))
	var validationErrors []problem.BulkResult
	for i, input := range payload.Routes {
		route, err := h.validateAndPrepareRoute(&input)
		if err != nil {
			validationErrors = append(validationErrors, problem.BulkResult{
				Index:  i,
				Status: err.Status,
				Error:  err,
			})
		} else {
			routes[i] = route
		}
	}
	if len(validationErrors) > 0 {
		p := &problem.Problem{
			Type:    "about:blank",
			Title:   "Bulk insert failed",
			Status:  http.StatusBadRequest,
			Detail:  "One or more items were invalid; no changes were applied.",
			Results: validationErrors,
		}
		problem.Write(w, p)
		return
	}

	// Execute in transaction
	tx, err := h.repo.BeginTx(r.Context())
	if err != nil {
		log.Printf("ERROR beginning bulk transaction: %v", err)
		problem.Write(w, problem.InternalError("failed to start transaction"))
		return
	}
	defer tx.Rollback()

	results := make([]problem.BulkResult, len(routes))
	var txErrors []problem.BulkResult

	for i, route := range routes {
		// Check for conflict
		existing, err := tx.FindRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
		if err != nil {
			log.Printf("ERROR checking bulk conflict: %v", err)
			txErrors = append(txErrors, problem.BulkResult{
				Index:  i,
				Status: http.StatusInternalServerError,
				Error:  problem.InternalError("failed to check for conflict"),
			})
			break
		}
		if existing != nil {
			txErrors = append(txErrors, problem.BulkResult{
				Index:  i,
				Status: http.StatusConflict,
				Error:  problem.Conflict(existing.ID),
			})
			continue
		}

		// Check for disabled route to re-enable
		disabled, err := tx.FindDisabledRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
		if err != nil {
			log.Printf("ERROR checking disabled route in bulk: %v", err)
			txErrors = append(txErrors, problem.BulkResult{
				Index:  i,
				Status: http.StatusInternalServerError,
				Error:  problem.InternalError("failed to check for disabled route"),
			})
			break
		}

		if disabled != nil {
			route.ID = disabled.ID
			updated, err := tx.UpdateRoute(r.Context(), disabled.ID, route)
			if err != nil {
				log.Printf("ERROR re-enabling bulk route: %v", err)
				txErrors = append(txErrors, problem.BulkResult{
					Index:  i,
					Status: http.StatusInternalServerError,
					Error:  problem.InternalError("failed to re-enable route"),
				})
				break
			}
			results[i] = problem.BulkResult{Index: i, Status: http.StatusOK, ID: updated.ID}
		} else {
			created, err := tx.CreateRoute(r.Context(), route)
			if err != nil {
				log.Printf("ERROR creating bulk route: %v", err)
				txErrors = append(txErrors, problem.BulkResult{
					Index:  i,
					Status: http.StatusInternalServerError,
					Error:  problem.InternalError("failed to create route"),
				})
				break
			}
			results[i] = problem.BulkResult{Index: i, Status: http.StatusCreated, ID: created.ID}
		}
	}

	if len(txErrors) > 0 {
		p := &problem.Problem{
			Type:    "about:blank",
			Title:   "Bulk insert failed",
			Status:  http.StatusBadRequest,
			Detail:  "One or more items were invalid; no changes were applied.",
			Results: txErrors,
		}
		problem.Write(w, p)
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("ERROR committing bulk transaction: %v", err)
		problem.Write(w, problem.InternalError("failed to commit transaction"))
		return
	}

	// Invalidate cache for all affected routes
	for _, route := range routes {
		h.invalidateCache(route.Method, route.Path, route.BodyHash)
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"results": results,
	})
}

// --- Import Handler ---

func (h *Handler) handleImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		problem.Write(w, problem.New(http.StatusMethodNotAllowed, "Method Not Allowed", ""))
		return
	}

	ct := r.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		problem.Write(w, problem.BadRequest("failed to read request body"))
		return
	}

	var payload struct {
		Routes []domain.RouteInput `json:"routes"`
	}

	ctLower := strings.ToLower(strings.TrimSpace(ct))
	if strings.Contains(ctLower, "yaml") {
		// YAML support - parse as JSON since we avoid extra dependencies in v1
		// For simplicity, require JSON-compatible YAML
		problem.Write(w, problem.BadRequest("YAML import is not yet supported; use application/json"))
		return
	}

	if err := json.Unmarshal(body, &payload); err != nil {
		problem.Write(w, problem.BadRequest("invalid JSON: "+err.Error()))
		return
	}

	if len(payload.Routes) == 0 {
		problem.Write(w, problem.BadRequest("routes array must not be empty"))
		return
	}
	if len(payload.Routes) > h.cfg.MaxBulkRoutes {
		problem.Write(w, problem.BadRequest(fmt.Sprintf("batch size %d exceeds maximum of %d", len(payload.Routes), h.cfg.MaxBulkRoutes)))
		return
	}

	dryRun := r.URL.Query().Get("dryRun") == "true"

	// Validate all routes upfront
	routes := make([]*domain.Route, len(payload.Routes))
	var validationErrors []problem.BulkResult
	for i, input := range payload.Routes {
		route, vErr := h.validateAndPrepareRoute(&input)
		if vErr != nil {
			validationErrors = append(validationErrors, problem.BulkResult{
				Index:  i,
				Status: vErr.Status,
				Error:  vErr,
			})
		} else {
			routes[i] = route
		}
	}
	if len(validationErrors) > 0 {
		p := &problem.Problem{
			Type:    "about:blank",
			Title:   "Import failed",
			Status:  http.StatusBadRequest,
			Detail:  "One or more items were invalid; no changes were applied.",
			Results: validationErrors,
		}
		problem.Write(w, p)
		return
	}

	if dryRun {
		h.handleImportDryRun(w, r, routes)
		return
	}

	// Execute in transaction (merge/upsert semantics)
	tx, err := h.repo.BeginTx(r.Context())
	if err != nil {
		log.Printf("ERROR beginning import transaction: %v", err)
		problem.Write(w, problem.InternalError("failed to start transaction"))
		return
	}
	defer tx.Rollback()

	results := make([]problem.BulkResult, len(routes))
	var created, updated int

	for i, route := range routes {
		// Check for existing enabled route (upsert)
		existing, err := tx.FindRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
		if err != nil {
			log.Printf("ERROR checking import conflict: %v", err)
			problem.Write(w, problem.InternalError("failed to check for existing route"))
			return
		}

		if existing != nil {
			// Update existing
			upd, err := tx.UpdateRoute(r.Context(), existing.ID, route)
			if err != nil {
				log.Printf("ERROR updating import route: %v", err)
				problem.Write(w, problem.InternalError("failed to update route"))
				return
			}
			results[i] = problem.BulkResult{Index: i, Status: http.StatusOK, ID: upd.ID}
			updated++
			continue
		}

		// Check for disabled route to re-enable
		disabled, err := tx.FindDisabledRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
		if err != nil {
			log.Printf("ERROR checking disabled import route: %v", err)
			problem.Write(w, problem.InternalError("failed to check for disabled route"))
			return
		}

		if disabled != nil {
			route.ID = disabled.ID
			upd, err := tx.UpdateRoute(r.Context(), disabled.ID, route)
			if err != nil {
				log.Printf("ERROR re-enabling import route: %v", err)
				problem.Write(w, problem.InternalError("failed to re-enable route"))
				return
			}
			results[i] = problem.BulkResult{Index: i, Status: http.StatusOK, ID: upd.ID}
			updated++
			continue
		}

		// Create new
		cr, err := tx.CreateRoute(r.Context(), route)
		if err != nil {
			log.Printf("ERROR creating import route: %v", err)
			problem.Write(w, problem.InternalError("failed to create route"))
			return
		}
		results[i] = problem.BulkResult{Index: i, Status: http.StatusCreated, ID: cr.ID}
		created++
	}

	if err := tx.Commit(); err != nil {
		log.Printf("ERROR committing import transaction: %v", err)
		problem.Write(w, problem.InternalError("failed to commit transaction"))
		return
	}

	// Invalidate cache
	for _, route := range routes {
		h.invalidateCache(route.Method, route.Path, route.BodyHash)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"created": created,
		"updated": updated,
		"results": results,
	})
}

func (h *Handler) handleImportDryRun(w http.ResponseWriter, r *http.Request, routes []*domain.Route) {
	plan := make([]problem.BulkResult, len(routes))
	var wouldCreate, wouldUpdate int

	for i, route := range routes {
		existing, err := h.repo.FindRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
		if err != nil {
			log.Printf("ERROR checking dry-run conflict: %v", err)
			problem.Write(w, problem.InternalError("failed to check for existing route"))
			return
		}

		if existing != nil {
			plan[i] = problem.BulkResult{Index: i, Action: "update", ExistingID: existing.ID}
			wouldUpdate++
			continue
		}

		disabled, err := h.repo.FindDisabledRouteByKey(r.Context(), route.Method, route.Path, route.BodyHash)
		if err != nil {
			log.Printf("ERROR checking dry-run disabled: %v", err)
			problem.Write(w, problem.InternalError("failed to check for disabled route"))
			return
		}

		if disabled != nil {
			plan[i] = problem.BulkResult{Index: i, Action: "update", ExistingID: disabled.ID}
			wouldUpdate++
		} else {
			plan[i] = problem.BulkResult{Index: i, Action: "create"}
			wouldCreate++
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"wouldCreate": wouldCreate,
		"wouldUpdate": wouldUpdate,
		"plan":        plan,
	})
}

// --- Request Log Handlers ---

func (h *Handler) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		problem.Write(w, problem.New(http.StatusMethodNotAllowed, "Method Not Allowed", ""))
		return
	}

	filter := domain.LogFilter{Limit: 100, Offset: 0}
	q := r.URL.Query()

	if v := q.Get("method"); v != "" {
		m := strings.ToUpper(v)
		filter.Method = &m
	}
	if v := q.Get("path_prefix"); v != "" {
		filter.PathPrefix = &v
	}
	if v := q.Get("matched_route_id"); v != "" {
		filter.MatchedRouteID = &v
	}
	if v := q.Get("status"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			problem.Write(w, problem.BadRequest("invalid 'status' parameter"))
			return
		}
		filter.Status = &n
	}
	if v := q.Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			problem.Write(w, problem.BadRequest("invalid 'since' parameter; use RFC3339 format"))
			return
		}
		filter.Since = &t
	}
	if v := q.Get("until"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			problem.Write(w, problem.BadRequest("invalid 'until' parameter; use RFC3339 format"))
			return
		}
		filter.Until = &t
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			problem.Write(w, problem.BadRequest("invalid 'limit' parameter"))
			return
		}
		filter.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			problem.Write(w, problem.BadRequest("invalid 'offset' parameter"))
			return
		}
		filter.Offset = n
	}

	logs, err := h.repo.ListRequestLogs(r.Context(), filter)
	if err != nil {
		log.Printf("ERROR listing request logs: %v", err)
		problem.Write(w, problem.InternalError("failed to list request logs"))
		return
	}
	if logs == nil {
		logs = []domain.RequestLog{}
	}
	writeJSON(w, http.StatusOK, logs)
}

func (h *Handler) handleLogByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		problem.Write(w, problem.New(http.StatusMethodNotAllowed, "Method Not Allowed", ""))
		return
	}

	id := strings.TrimPrefix(r.URL.Path, "/_mockapi/logs/")
	if id == "" {
		problem.Write(w, problem.BadRequest("log ID is required"))
		return
	}

	logEntry, err := h.repo.GetRequestLog(r.Context(), id)
	if err != nil {
		log.Printf("ERROR getting request log: %v", err)
		problem.Write(w, problem.InternalError("failed to get request log"))
		return
	}
	if logEntry == nil {
		problem.Write(w, problem.NotFound("request log not found"))
		return
	}
	writeJSON(w, http.StatusOK, logEntry)
}

// --- Public Mock Handler ---

func (h *Handler) handlePublicMock(w http.ResponseWriter, r *http.Request) {
	// Check for management API prefix
	if strings.HasPrefix(r.URL.Path, "/_mockapi/") {
		// Already handled by more specific routes, but just in case
		problem.Write(w, problem.NotFound("management endpoint not found"))
		return
	}

	method := strings.ToUpper(r.Method)
	decodedPath, err := url.PathUnescape(r.URL.Path)
	if err != nil {
		decodedPath = r.URL.Path
	}

	// Read request body
	var bodyBytes []byte
	var bodyTruncated bool
	if r.Body != nil {
		limited := io.LimitReader(r.Body, h.cfg.MaxMatchBodyBytes+1)
		bodyBytes, err = io.ReadAll(limited)
		if err != nil {
			log.Printf("ERROR reading request body: %v", err)
			problem.Write(w, problem.InternalError("failed to read request body"))
			return
		}
		if int64(len(bodyBytes)) > h.cfg.MaxMatchBodyBytes {
			bodyTruncated = true
			bodyBytes = bodyBytes[:h.cfg.MaxMatchBodyBytes]
		}
	}

	var matchedRoute *domain.Route
	bodyMatchType := "none"

	isEmpty := len(bodyBytes) == 0

	if !isEmpty && !bodyTruncated {
		// Attempt body-specific match
		ct := r.Header.Get("Content-Type")
		class := canonical.ClassifyContentType(ct)

		if class == canonical.JSON || class == canonical.XML {
			// Validate parsability
			_, parseErr := canonical.Canonicalize(bodyBytes, class)
			if parseErr != nil {
				problem.Write(w, problem.BadRequest(fmt.Sprintf("malformed %s body: %v", contentClassName(class), parseErr)))
				h.logRequest(r, method, decodedPath, bodyBytes, bodyTruncated, nil, http.StatusBadRequest, "none")
				return
			}
		}

		hash, hashErr := canonical.CanonicalizeAndHash(bodyBytes, ct)
		if hashErr != nil {
			// Already validated above, so this should not happen
			problem.Write(w, problem.BadRequest("failed to process request body"))
			return
		}

		var findErr error
		if h.cache != nil {
			matchedRoute, findErr = h.cache.FindRouteByKey(r.Context(), method, decodedPath, hash)
		} else {
			matchedRoute, findErr = h.repo.FindRouteByKey(r.Context(), method, decodedPath, hash)
		}
		if findErr != nil {
			log.Printf("ERROR finding body-specific route: %v", findErr)
			problem.Write(w, problem.InternalError("failed to find route"))
			return
		}

		if matchedRoute != nil {
			bodyMatchType = "specific"
		}
	}

	// Fallback to catch-all
	if matchedRoute == nil {
		var findErr error
		if h.cache != nil {
			matchedRoute, findErr = h.cache.FindRouteByKey(r.Context(), method, decodedPath, nil)
		} else {
			matchedRoute, findErr = h.repo.FindRouteByKey(r.Context(), method, decodedPath, nil)
		}
		if findErr != nil {
			log.Printf("ERROR finding catch-all route: %v", findErr)
			problem.Write(w, problem.InternalError("failed to find route"))
			return
		}
		if matchedRoute != nil {
			bodyMatchType = "catchall"
		}
	}

	if matchedRoute != nil {
		// Replay configured response
		headers := headerval.ParseHeaders(matchedRoute.ResponseHeaders)
		for _, hdr := range headers {
			w.Header().Add(hdr[0], hdr[1])
		}
		w.WriteHeader(matchedRoute.ResponseStatus)
		w.Write([]byte(matchedRoute.ResponseBody))

		h.logRequest(r, method, decodedPath, bodyBytes, bodyTruncated, matchedRoute, matchedRoute.ResponseStatus, bodyMatchType)
	} else {
		// Diagnostic 404
		resp := map[string]string{
			"error":  "no matching mock route found",
			"method": method,
			"path":   decodedPath,
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(resp)

		h.logRequest(r, method, decodedPath, bodyBytes, bodyTruncated, nil, http.StatusNotFound, "none")
	}
}

func contentClassName(class canonical.ContentTypeClass) string {
	switch class {
	case canonical.JSON:
		return "JSON"
	case canonical.XML:
		return "XML"
	default:
		return "opaque"
	}
}

// --- Helpers ---

func (h *Handler) validateAndPrepareRoute(input *domain.RouteInput) (*domain.Route, *problem.Problem) {
	if input.Method == "" {
		return nil, problem.BadRequest("method is required")
	}
	if input.Path == "" {
		return nil, problem.BadRequest("path is required")
	}

	method := strings.ToUpper(input.Method)
	path := input.Path
	if !isKnownRouteMethod(method) {
		return nil, problem.BadRequest("method must be one of GET, HEAD, OPTIONS, POST, PUT, PATCH, DELETE")
	}
	if !strings.HasPrefix(path, "/") {
		return nil, problem.BadRequest("path must start with /")
	}

	// Reject reserved prefix
	if strings.HasPrefix(path, "/_mockapi/") || path == "/_mockapi" {
		return nil, problem.BadRequest("path must not start with /_mockapi/")
	}

	// Validate response status
	if input.Response.Status < 100 || input.Response.Status > 599 {
		return nil, problem.BadRequest("response status must be between 100 and 599")
	}

	// Validate response headers
	if err := headerval.ValidateResponseHeaders(input.Response.Headers); err != nil {
		return nil, problem.BadRequest(err.Error())
	}

	route := &domain.Route{
		Method:          method,
		Path:            path,
		Enabled:         true,
		ResponseStatus:  input.Response.Status,
		ResponseHeaders: input.Response.Headers,
		ResponseBody:    input.Response.Body,
	}

	if input.Enabled != nil {
		route.Enabled = *input.Enabled
	}

	// Process body_matcher
	if input.BodyMatcher != nil && *input.BodyMatcher != "" {
		if input.BodyMatcherContentType == nil || *input.BodyMatcherContentType == "" {
			return nil, problem.BadRequest("body_matcher_content_type is required when body_matcher is present")
		}

		route.BodyMatcher = input.BodyMatcher
		route.BodyMatcherContentType = input.BodyMatcherContentType

		// Validate parsability and compute hash
		hash, err := canonical.CanonicalizeAndHash([]byte(*input.BodyMatcher), *input.BodyMatcherContentType)
		if err != nil {
			return nil, problem.BadRequest(fmt.Sprintf("body_matcher is not valid for content type %q: %v", *input.BodyMatcherContentType, err))
		}
		route.BodyHash = hash
	}

	return route, nil
}

func isKnownRouteMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func (h *Handler) invalidateCache(method, path string, bodyHash []byte) {
	if h.cache != nil {
		h.cache.InvalidateRoute(method, path, bodyHash)
	}
}

func (h *Handler) logRequest(r *http.Request, method, decodedPath string, body []byte, truncated bool, route *domain.Route, status int, matchType string) {
	logEntry := &domain.RequestLog{
		Timestamp:      time.Now().UTC(),
		Method:         method,
		Path:           decodedPath,
		QueryString:    r.URL.RawQuery,
		OriginalURI:    r.RequestURI,
		ResponseStatus: status,
		BodyMatchType:  matchType,
		BodyTruncated:  truncated,
	}

	if route != nil {
		logEntry.MatchedRouteID = &route.ID
	}

	if h.cfg.LogRequestHeaders {
		headers, err := json.Marshal(r.Header)
		if err != nil {
			log.Printf("ERROR marshaling request headers: %v", err)
		} else {
			s := string(headers)
			logEntry.RequestHeaders = &s
		}
	}

	if len(body) > 0 {
		logBody := body
		if int64(len(logBody)) > h.cfg.MaxLogBodyBytes {
			logBody = logBody[:h.cfg.MaxLogBodyBytes]
			logEntry.BodyTruncated = true
		}
		s := string(logBody)
		logEntry.RequestBody = &s
	}

	if err := h.repo.CreateRequestLog(r.Context(), logEntry); err != nil {
		log.Printf("ERROR creating request log: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
