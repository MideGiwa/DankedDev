package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID           uuid.UUID    `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Username     string       `gorm:"type:varchar(50);uniqueIndex;not null"`
	Email        string       `gorm:"type:varchar(255);uniqueIndex;not null"`
	PasswordHash string       `gorm:"not null" json:"-"`
	CreatedAt    time.Time
	Submissions  []Submission `gorm:"foreignKey:UserID"`
}

type Problem struct {
	ID            uuid.UUID       `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	Title         string          `gorm:"type:varchar(100);not null"`
	Description   string          `gorm:"type:text;not null"`
	Difficulty    string          `gorm:"type:varchar(20);not null"`
	TimeLimitMs   int             `gorm:"default:1000;not null"`
	MemoryLimitMb int             `gorm:"default:64;not null"`
	Templates     json.RawMessage `gorm:"type:jsonb"`
	Examples      json.RawMessage `gorm:"type:jsonb"`
	Constraints   json.RawMessage `gorm:"type:jsonb"`
	CreatedAt     time.Time
	TestCases     []TestCase   `gorm:"foreignKey:ProblemID"`
	Submissions   []Submission `gorm:"foreignKey:ProblemID"`
}

type TestCase struct {
	ID             uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	ProblemID      uuid.UUID `gorm:"type:uuid;not null;index"`
	InputData      string    `gorm:"type:text;not null"`
	ExpectedOutput string    `gorm:"type:text;not null"`
	IsHidden       bool      `gorm:"default:true"`
}

type Submission struct {
	ID           uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();primaryKey"`
	UserID       uuid.UUID `gorm:"type:uuid;not null;index"`
	ProblemID    uuid.UUID `gorm:"type:uuid;not null;index"`
	Code         string    `gorm:"type:text;not null"`
	Language     string    `gorm:"type:varchar(20);not null"` // e.g., "python"
	Status       string    `gorm:"type:varchar(50);default:'Pending'"`
	RuntimeMs    *int      // Pointer so it can be NULL while Pending
	MemoryKb     *int      // Changed from MemoryMb to MemoryKb
	SolveTimeMs  *int64    // Time taken from viewing problem to submission in ms
	ErrorMessage *string   `gorm:"type:text"`
	SubmittedAt  time.Time `gorm:"autoCreateTime"`
	User         User      `gorm:"foreignKey:UserID"`
	Problem      Problem   `gorm:"foreignKey:ProblemID"`
}

type SubmissionRequest struct {
	Code      string `json:"code"`
	Language  string `json:"language"`
	ProblemID string `json:"problem_id"`
	UserID    string `json:"user_id"`
}

type ProblemStart struct {
	UserID    uuid.UUID `gorm:"type:uuid;primaryKey"`
	ProblemID uuid.UUID `gorm:"type:uuid;primaryKey"`
	StartedAt time.Time `gorm:"autoCreateTime"`
}
