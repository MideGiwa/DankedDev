package main

import (
	"context"
	"net/http"
	"os"

	"DankDev/handlers"
	authMw "DankDev/middleware"
	"DankDev/models"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/hibiken/asynq"
	"github.com/midegiwa/snitch"
	"github.com/midegiwa/snitch/config"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	cfg := config.LoggerConfig{
		Level:       "info",
		ServiceName: "online-judge-api",
		Transports: config.TransportsConfig{
			Console: true,
		},
	}

	logger, err := snitch.InitLogger(cfg)
	if err != nil {
		panic(err)
	}

	logger.Info("Application started", map[string]interface{}{"env": "development"})

	// 1. Connect to PostgreSQL
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=password dbname=online_judge port=5432 sslmode=disable TimeZone=UTC"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		logger.Error("Failed to connect to database", map[string]interface{}{"error": err.Error()})
		os.Exit(1)
	}

	// 2. Run Migrations
	err = db.AutoMigrate(&models.User{}, &models.Problem{}, &models.TestCase{}, &models.Submission{}, &models.ProblemStart{})
	if err != nil {
		logger.Error("Failed to run migrations", map[string]interface{}{"error": err.Error()})
		os.Exit(1)
	}

	// 3. Connect to Redis (Pub/Sub)
	redisURL := os.Getenv("REDIS_URL")
	var redisOpt *redis.Options
	if redisURL != "" {
		opt, err := redis.ParseURL(redisURL)
		if err != nil {
			logger.Error("Failed to parse REDIS_URL", map[string]interface{}{"error": err.Error()})
			os.Exit(1)
		}
		redisOpt = opt
	} else {
		redisOpt = &redis.Options{Addr: "localhost:6379"}
	}
	redisClient := redis.NewClient(redisOpt)

	// Ping Redis to ensure connection is valid
	if err := redisClient.Ping(context.Background()).Err(); err != nil {
		logger.Error("Failed to connect to Redis", map[string]interface{}{"error": err.Error()})
		os.Exit(1)
	}


	// 4. Connect to Asynq (Task Queue)
	var asynqRedisOpt asynq.RedisConnOpt
	if redisURL != "" {
		opt, err := asynq.ParseRedisURI(redisURL)
		if err != nil {
			logger.Error("Failed to parse REDIS_URL for asynq", map[string]interface{}{"error": err.Error()})
			os.Exit(1)
		}
		asynqRedisOpt = opt
	} else {
		asynqRedisOpt = asynq.RedisClientOpt{Addr: "localhost:6379"}
	}
	asynqClient := asynq.NewClient(asynqRedisOpt)
	defer asynqClient.Close()

	// 5. Initialize Handlers
	h := &handlers.Handler{
		DB:          db,
		AsynqClient: asynqClient,
		RedisClient: redisClient,
		Logger:      logger,
	}

	// 6. Setup Router
	r := chi.NewRouter()

	// Setup CORS
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"http://localhost:5173", "http://localhost:3000"}, // Allow Vite default port
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Public Auth routes
	r.Post("/register", h.RegisterHandler)
	r.Post("/login", h.LoginHandler)

	// Public Problem & Leaderboard routes
	r.Get("/problems", h.GetProblemsHandler)
	r.Get("/problems/{id}", h.GetProblemByIDHandler)
	r.Get("/leaderboard/{problem_id}", h.GetLeaderboardHandler)

	// Temporary seeding route (can be deleted later)
	r.Post("/seed", h.SeedDatabaseHandler)

	// Protected routes
	r.Group(func(r chi.Router) {
		r.Use(authMw.RequireAuth)
		r.Post("/submit", h.SubmitHandler)
		r.Get("/history", h.GetHistoryHandler)
		r.Post("/problems/{id}/start", h.StartProblemHandler)
	})

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Online Judge API is running properly."}`))
	})

	r.Get("/ws", h.WebSocketHandler)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	logger.Info("Starting API Producer on :"+port, nil)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		logger.Error("Failed to start server", map[string]interface{}{"error": err.Error()})
		os.Exit(1)
	}
}
