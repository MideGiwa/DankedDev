package handlers

import (
	"encoding/json"
	"net/http"

	"DankDev/models"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) GetHistoryHandler(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value("user_id").(string)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var submissions []models.Submission
	if err := h.DB.Where("user_id = ?", userID).Order("submitted_at desc").Limit(50).Find(&submissions).Error; err != nil {
		h.Logger.Error("Failed to fetch history", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(submissions)
}

func (h *Handler) GetLeaderboardHandler(w http.ResponseWriter, r *http.Request) {
	problemID := chi.URLParam(r, "problem_id")

	var allSubmissions []models.Submission
	if err := h.DB.Where("problem_id = ? AND status = ? AND solve_time_ms IS NOT NULL", problemID, "Accepted").
		Order("solve_time_ms asc").
		Preload("User").
		Find(&allSubmissions).Error; err != nil {
		h.Logger.Error("Failed to fetch leaderboard", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	seen := make(map[string]bool)
	var submissions []models.Submission
	for _, sub := range allSubmissions {
		if !seen[sub.UserID.String()] {
			seen[sub.UserID.String()] = true
			submissions = append(submissions, sub)
			if len(submissions) == 10 {
				break
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(submissions)
}
