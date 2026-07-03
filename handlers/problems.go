package handlers

import (
	"encoding/json"
	"net/http"

	"DankDev/models"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *Handler) GetProblemsHandler(w http.ResponseWriter, r *http.Request) {
	var problems []models.Problem
	// Select specifically excludes the TestCases so hidden data is not leaked
	if err := h.DB.Select("id", "title", "description", "difficulty", "time_limit_ms", "memory_limit_mb", "templates", "created_at").Find(&problems).Error; err != nil {
		h.Logger.Error("Failed to fetch problems", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(problems)
}

func (h *Handler) GetProblemByIDHandler(w http.ResponseWriter, r *http.Request) {
	problemID := chi.URLParam(r, "id")
	
	var problem models.Problem
	if err := h.DB.Select("id", "title", "description", "difficulty", "time_limit_ms", "memory_limit_mb", "templates", "examples", "constraints", "created_at").Where("id = ?", problemID).First(&problem).Error; err != nil {
		http.Error(w, "Problem not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(problem)
}

func (h *Handler) StartProblemHandler(w http.ResponseWriter, r *http.Request) {
	problemID := chi.URLParam(r, "id")
	userID, ok := r.Context().Value("user_id").(string)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	pUUID, err := uuid.Parse(problemID)
	if err != nil {
		http.Error(w, "Invalid problem ID", http.StatusBadRequest)
		return
	}
	uUUID, err := uuid.Parse(userID)
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	start := models.ProblemStart{
		UserID:    uUUID,
		ProblemID: pUUID,
	}

	// Create if it doesn't exist, ignore if it does
	if err := h.DB.FirstOrCreate(&start, models.ProblemStart{UserID: uUUID, ProblemID: pUUID}).Error; err != nil {
		h.Logger.Error("Failed to record problem start", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":    "Problem started",
		"started_at": start.StartedAt,
	})
}
