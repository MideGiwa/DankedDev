package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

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

type Example struct {
	Input       string `json:"Input"`
	Output      string `json:"Output"`
	Explanation string `json:"Explanation,omitempty"`
}

type ProblemResponse struct {
	models.Problem
	Description string    `json:"description"`
	Examples    []Example `json:"Examples"`
	Constraints []string  `json:"Constraints"`
}

func parseDescription(desc string) (string, []Example, []string) {
	var examples []Example
	var constraints []string

	parts := strings.Split(desc, "Constraints:")
	mainDescAndExamples := parts[0]
	if len(parts) > 1 {
		constraintsStr := parts[1]
		for _, line := range strings.Split(constraintsStr, "\n") {
			line = strings.TrimSpace(line)
			line = strings.TrimPrefix(line, "-")
			line = strings.TrimPrefix(line, "*")
			line = strings.TrimSpace(line)
			if line != "" {
				constraints = append(constraints, line)
			}
		}
	}

	exParts := strings.Split(mainDescAndExamples, "Example ")
	mainDesc := strings.TrimSpace(exParts[0])

	for i := 1; i < len(exParts); i++ {
		exStr := exParts[i]
		lines := strings.Split(exStr, "\n")
		var input, output, explanation string
		var currentSection string

		for _, line := range lines {
			if strings.HasSuffix(strings.TrimSpace(line), ":") && len(line) < 5 {
				continue // Skip "1:" or "2:" etc.
			}
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "Input:") {
				input = strings.TrimSpace(strings.TrimPrefix(line, "Input:"))
				currentSection = "input"
			} else if strings.HasPrefix(line, "Output:") {
				output = strings.TrimSpace(strings.TrimPrefix(line, "Output:"))
				currentSection = "output"
			} else if strings.HasPrefix(line, "Explanation:") {
				explanation = strings.TrimSpace(strings.TrimPrefix(line, "Explanation:"))
				currentSection = "explanation"
			} else if line != "" {
				if currentSection == "input" {
					input += " " + line
				} else if currentSection == "output" {
					output += " " + line
				} else if currentSection == "explanation" {
					explanation += " " + line
				}
			}
		}

		examples = append(examples, Example{
			Input:       input,
			Output:      output,
			Explanation: explanation,
		})
	}

	if constraints == nil {
		constraints = []string{}
	}
	if examples == nil {
		examples = []Example{}
	}

	return mainDesc, examples, constraints
}

func (h *Handler) GetProblemByIDHandler(w http.ResponseWriter, r *http.Request) {
	problemID := chi.URLParam(r, "id")
	
	var problem models.Problem
	if err := h.DB.Select("id", "title", "description", "difficulty", "time_limit_ms", "memory_limit_mb", "templates", "created_at").Where("id = ?", problemID).First(&problem).Error; err != nil {
		http.Error(w, "Problem not found", http.StatusNotFound)
		return
	}

	mainDesc, examples, constraints := parseDescription(problem.Description)
	
	resp := ProblemResponse{
		Problem:     problem,
		Description: mainDesc,
		Examples:    examples,
		Constraints: constraints,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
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
