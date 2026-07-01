package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"DankDev/models"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/hibiken/asynq"
	"github.com/midegiwa/snitch"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for MVP
	},
}

type Handler struct {
	DB          *gorm.DB
	AsynqClient *asynq.Client
	RedisClient *redis.Client
	Logger      *snitch.SnitchLogger
}

func (h *Handler) SubmitHandler(w http.ResponseWriter, r *http.Request) {
	var req models.SubmissionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.Logger.Error("Invalid request payload", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	userID, ok := r.Context().Value("user_id").(string)
	if !ok {
		h.Logger.Error("User ID not found in context", nil)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	userUUID, err := uuid.Parse(userID)
	if err != nil {
		h.Logger.Error("Invalid user ID", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	problemUUID, err := uuid.Parse(req.ProblemID)
	if err != nil {
		h.Logger.Error("Invalid problem ID format", map[string]interface{}{"error": err.Error(), "problem_id": req.ProblemID})
		http.Error(w, "Invalid problem ID format", http.StatusBadRequest)
		return
	}

	var startRecord models.ProblemStart
	var solveTimeMs *int64
	if err := h.DB.Where("user_id = ? AND problem_id = ?", userUUID, problemUUID).First(&startRecord).Error; err == nil {
		delta := time.Since(startRecord.StartedAt).Milliseconds()
		
		// Calculate Penalty (5 minutes per Wrong Answer)
		var wrongAnswers int64
		h.DB.Model(&models.Submission{}).
			Where("user_id = ? AND problem_id = ? AND status = ?", userUUID, problemUUID, "Wrong Answer").
			Count(&wrongAnswers)
			
		delta += wrongAnswers * 300000 // 300,000 ms = 5 minutes
		solveTimeMs = &delta
	}

	// Create Submission record
	submission := models.Submission{
		UserID:      userUUID,
		ProblemID:   problemUUID,
		Code:        req.Code,
		Language:    req.Language,
		Status:      "Pending",
		SolveTimeMs: solveTimeMs,
	}

	if err := h.DB.Create(&submission).Error; err != nil {
		h.Logger.Error("Failed to create submission", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	sessionID := submission.ID.String()

	// Enqueue Asynq task
	payload, err := json.Marshal(req)
	if err != nil {
		h.Logger.Error("Failed to marshal payload", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	task := asynq.NewTask("TypeCodeExecution", payload, asynq.TaskID(sessionID))
	
	if _, err := h.AsynqClient.Enqueue(task); err != nil {
		h.Logger.Error("Failed to enqueue task", map[string]interface{}{"error": err.Error()})
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.Logger.Info("Submission successfully processed and queued", map[string]interface{}{"session_id": sessionID})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{
		"session_id": sessionID,
	})
}

func (h *Handler) WebSocketHandler(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("session_id")
	if sessionID == "" {
		h.Logger.Error("Missing session_id in websocket request", nil)
		http.Error(w, "Missing session_id", http.StatusBadRequest)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.Logger.Error("Failed to upgrade connection", map[string]interface{}{"error": err.Error()})
		return
	}
	defer conn.Close()

	ctx := context.Background()
	channelName := "execution_result:" + sessionID
	pubsub := h.RedisClient.Subscribe(ctx, channelName)
	defer pubsub.Close()

	// Ensure the subscription is active before blocking on ReceiveMessage
	_, err = pubsub.Receive(ctx)
	if err != nil {
		h.Logger.Error("Failed to subscribe to channel", map[string]interface{}{"error": err.Error(), "channel": channelName})
		return
	}

	h.Logger.Info("WebSocket successfully subscribed to execution results", map[string]interface{}{"session_id": sessionID})

	// Race Condition Fix: Check the Database directly in case the worker finished instantly
	var submission models.Submission
	if err := h.DB.First(&submission, "id = ?", sessionID).Error; err == nil {
		if submission.Status != "Pending" {
			h.Logger.Info("Execution finished before WebSocket connected. Using DB state.", map[string]interface{}{"session_id": sessionID})
			
			result := map[string]interface{}{
				"status": submission.Status,
			}
			if submission.RuntimeMs != nil {
				result["runtime_ms"] = *submission.RuntimeMs
			}
			if submission.ErrorMessage != nil {
				result["error"] = *submission.ErrorMessage
			}
			
			payloadBytes, _ := json.Marshal(result)
			conn.WriteMessage(websocket.TextMessage, payloadBytes)
			return
		}
	}

	// Wait for the message from Redis
	msg, err := pubsub.ReceiveMessage(ctx)
	if err != nil {
		h.Logger.Error("Failed to receive message", map[string]interface{}{"error": err.Error()})
		return
	}

	// Dumb Pipe: blast the raw JSON payload straight down the socket
	err = conn.WriteMessage(websocket.TextMessage, []byte(msg.Payload))
	if err != nil {
		h.Logger.Error("Failed to write to websocket", map[string]interface{}{"error": err.Error()})
		return
	}

	h.Logger.Info("Execution result successfully sent to client", map[string]interface{}{"session_id": sessionID})
	// Connection closes organically after delivering the payload
}
