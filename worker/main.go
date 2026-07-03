package main

import (
	"context"
	"os"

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
		ServiceName: "online-judge-worker",
		Transports: config.TransportsConfig{
			Console: true,
		},
	}

	logger, err := snitch.InitLogger(cfg)
	if err != nil {
		panic(err)
	}

	logger.Info("Starting Worker Consumer", nil)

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

	// 2. Connect to Redis (Pub/Sub)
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

	// 3. Setup Asynq Server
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
	
	srv := asynq.NewServer(
		asynqRedisOpt,
		asynq.Config{
			Concurrency: 10,
			Queues: map[string]int{
				"default": 10,
			},
		},
	)

	// 4. Initialize Executor Processor
	processor := &ExecutorProcessor{
		DB:          db,
		RedisClient: redisClient,
		Logger:      logger,
	}

	mux := asynq.NewServeMux()
	mux.HandleFunc("TypeCodeExecution", processor.ProcessCodeExecution)

	if err := srv.Run(mux); err != nil {
		logger.Error("Could not start server", map[string]interface{}{"error": err.Error()})
		os.Exit(1)
	}
}
