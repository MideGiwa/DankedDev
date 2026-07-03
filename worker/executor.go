package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"DankDev/models"

	"github.com/hibiken/asynq"
	"github.com/midegiwa/snitch"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type ExecutorProcessor struct {
	DB          *gorm.DB
	RedisClient *redis.Client
	Logger      *snitch.SnitchLogger
}

type ExecutionResult struct {
	Status          string  `json:"status"`
	RuntimeMs       int     `json:"runtime_ms,omitempty"`
	MemoryKb        *int    `json:"memory_kb,omitempty"`
	Output          string  `json:"output,omitempty"`
	Error           *string `json:"error,omitempty"`
	TestCasesPassed *int    `json:"test_cases_passed,omitempty"`
	TestCasesTotal  *int    `json:"test_cases_total,omitempty"`
}

type LanguageConfig struct {
	Image    string
	Filename string
	Cmd      []string
}

var langConfigs = map[string]LanguageConfig{
	"javascript": {
		Image:    "node:18-alpine",
		Filename: "solution.js",
		Cmd:      []string{"node", "solution.js"},
	},
	"python": {
		Image:    "python:3-alpine",
		Filename: "solution.py",
		Cmd:      []string{"python3", "solution.py"},
	},
	"go": {
		Image:    "golang:1.21-alpine",
		Filename: "solution.go",
		Cmd:      []string{"go", "run", "solution.go"},
	},
	"java": {
		Image:    "openjdk:17-alpine",
		Filename: "Solution.java",
		Cmd:      []string{"sh", "-c", "javac Solution.java && java Solution"},
	},
	"kotlin": {
		Image:    "zenika/kotlin",
		Filename: "solution.kt",
		Cmd:      []string{"sh", "-c", "kotlinc solution.kt -include-runtime -d solution.jar && java -jar solution.jar"},
	},
	"cpp": {
		Image:    "gcc:latest",
		Filename: "solution.cpp",
		Cmd:      []string{"sh", "-c", "g++ solution.cpp -o solution && ./solution"},
	},
}

func (p *ExecutorProcessor) ProcessCodeExecution(ctx context.Context, t *asynq.Task) error {
	var req models.SubmissionRequest
	if err := json.Unmarshal(t.Payload(), &req); err != nil {
		return fmt.Errorf("json.Unmarshal failed: %v", err)
	}

	sessionID, ok := asynq.GetTaskID(ctx)
	if !ok {
		return fmt.Errorf("failed to get task ID from context")
	}

	p.Logger.Info("Processing task", map[string]interface{}{"session_id": sessionID, "language": req.Language})

	var submission models.Submission
	if err := p.DB.Where("id = ?", sessionID).First(&submission).Error; err != nil {
		p.Logger.Error("Submission not found in DB", map[string]interface{}{"session_id": sessionID})
		return err
	}

	langConfig, exists := langConfigs[req.Language]
	if !exists {
		return p.updateAndPublish(ctx, &submission, "Language Not Supported", 0, 0, 0, 0, nil, nil, fmt.Errorf("unsupported language: %s", req.Language))
	}

	var problem models.Problem
	if err := p.DB.Where("id = ?", submission.ProblemID).First(&problem).Error; err != nil {
		return p.updateAndPublish(ctx, &submission, "Internal Error", 0, 0, 0, 0, nil, nil, fmt.Errorf("problem not found in DB"))
	}

	var testCases []models.TestCase
	if err := p.DB.Where("problem_id = ?", submission.ProblemID).Find(&testCases).Error; err != nil {
		return p.updateAndPublish(ctx, &submission, "Internal Error", 0, 0, 0, 0, nil, nil, fmt.Errorf("failed to fetch test cases: %v", err))
	}

	if len(testCases) == 0 {
		return p.updateAndPublish(ctx, &submission, "Internal Error", 0, 0, 0, 0, nil, nil, fmt.Errorf("no test cases found for problem"))
	}

	totalTestCases := len(testCases)
	testCasesPassed := 0

	maxRuntimeMs := 0
	maxMemoryKb := 0
	var finalOutput string

	for i, tc := range testCases {
		tmpDir, err := os.MkdirTemp("", "exec_")
		if err != nil {
			return p.updateAndPublish(ctx, &submission, "Internal Error", 0, 0, testCasesPassed, totalTestCases, nil, nil, fmt.Errorf("failed to create temp dir: %v", err))
		}

		filePath := filepath.Join(tmpDir, langConfig.Filename)
		if err := os.WriteFile(filePath, []byte(req.Code), 0644); err != nil {
			os.RemoveAll(tmpDir)
			return p.updateAndPublish(ctx, &submission, "Internal Error", 0, 0, testCasesPassed, totalTestCases, nil, nil, fmt.Errorf("failed to write code file: %v", err))
		}

		memoryFlag := fmt.Sprintf("--memory=%dm", problem.MemoryLimitMb)
		
		var wrappedCmd string
		if len(langConfig.Cmd) > 1 && langConfig.Cmd[0] == "sh" && langConfig.Cmd[1] == "-c" {
			wrappedCmd = fmt.Sprintf("%s ; EXIT_CODE=$? ; echo __MEMORY__$(cat /sys/fs/cgroup/memory.peak 2>/dev/null || cat /sys/fs/cgroup/memory/memory.max_usage_in_bytes 2>/dev/null) ; exit $EXIT_CODE", langConfig.Cmd[2])
		} else {
			wrappedCmd = fmt.Sprintf("%s ; EXIT_CODE=$? ; echo __MEMORY__$(cat /sys/fs/cgroup/memory.peak 2>/dev/null || cat /sys/fs/cgroup/memory/memory.max_usage_in_bytes 2>/dev/null) ; exit $EXIT_CODE", strings.Join(langConfig.Cmd, " "))
		}
		
		dockerArgs := []string{
			"run", "--rm",
			"--network=none",
			"--cpus=0.5",
			"--user=1000:1000",
			"--pids-limit=50",
			memoryFlag,
			"-v", fmt.Sprintf("%s:/app", tmpDir),
			"-w", "/app",
			"-i", langConfig.Image,
			"sh", "-c", wrappedCmd,
		}

		// Enforce timeout using Context
		timeoutCtx, cancel := context.WithTimeout(ctx, time.Duration(problem.TimeLimitMs)*time.Millisecond)
		defer cancel()

		cmd := exec.CommandContext(timeoutCtx, "docker", dockerArgs...)
		
		cmd.Stdin = strings.NewReader(tc.InputData)
		
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf

		start := time.Now()
		err = cmd.Run()
		runtime := time.Since(start)

		if timeoutCtx.Err() == context.DeadlineExceeded {
			os.RemoveAll(tmpDir)
			return p.updateAndPublish(ctx, &submission, "Time Limit Exceeded", int(runtime.Milliseconds()), 0, testCasesPassed, totalTestCases, nil, nil, nil)
		}

		os.RemoveAll(tmpDir)

		runtimeMs := int(runtime.Milliseconds())
		if runtimeMs > maxRuntimeMs {
			maxRuntimeMs = runtimeMs
		}

		stdoutStr := outBuf.String()
		stderrStr := errBuf.String()

		var memoryKb int
		lines := strings.Split(stdoutStr, "\n")
		var cleanStdout []string
		for _, line := range lines {
			if strings.HasPrefix(line, "__MEMORY__") {
				memStr := strings.TrimSpace(strings.TrimPrefix(line, "__MEMORY__"))
				if memStr != "" {
					memBytes, _ := strconv.Atoi(memStr)
					memoryKb = memBytes / 1024
				}
			} else {
				cleanStdout = append(cleanStdout, line)
			}
		}
		stdoutStr = strings.Join(cleanStdout, "\n")

		if memoryKb > maxMemoryKb {
			maxMemoryKb = memoryKb
		}

		if err != nil {
			status := "Runtime Error"
			if strings.Contains(err.Error(), "killed") {
				status = "Time Limit Exceeded"
			}
			errToReport := stderrStr
			if errToReport == "" {
				if stdoutStr != "" {
					errToReport = stdoutStr
				} else {
					errToReport = err.Error()
				}
			}
			return p.updateAndPublish(ctx, &submission, status, maxRuntimeMs, memoryKb, testCasesPassed, totalTestCases, &stdoutStr, &errToReport, nil)
		}

		expected := strings.TrimSpace(tc.ExpectedOutput)
		actual := strings.TrimSpace(stdoutStr)

		if expected != actual {
			errMsg := fmt.Sprintf("Failed Test Case #%d\nInput:\n%s\nExpected:\n%s\nGot:\n%s", i+1, tc.InputData, expected, actual)
			return p.updateAndPublish(ctx, &submission, "Wrong Answer", maxRuntimeMs, memoryKb, testCasesPassed, totalTestCases, &stdoutStr, &errMsg, nil)
		}
		
		testCasesPassed++
		finalOutput = stdoutStr
	}

	return p.updateAndPublish(ctx, &submission, "Accepted", maxRuntimeMs, maxMemoryKb, testCasesPassed, totalTestCases, &finalOutput, nil, nil)
}

func (p *ExecutorProcessor) updateAndPublish(
	ctx context.Context, 
	submission *models.Submission, 
	status string, 
	runtimeMs int, 
	memoryKb int,
	testCasesPassed int,
	testCasesTotal int,
	output *string, 
	errMsg *string,
	internalErr error,
) error {
	
	if internalErr != nil {
		errStr := internalErr.Error()
		errMsg = &errStr
	}

	submission.Status = status
	submission.RuntimeMs = &runtimeMs
	submission.MemoryKb = &memoryKb
	
	if errMsg != nil {
		submission.ErrorMessage = errMsg
	}

	if err := p.DB.Save(submission).Error; err != nil {
		p.Logger.Error("Failed to update submission in DB", map[string]interface{}{"error": err.Error()})
	}

	result := ExecutionResult{
		Status:          status,
		RuntimeMs:       runtimeMs,
		MemoryKb:        &memoryKb,
		TestCasesPassed: &testCasesPassed,
		TestCasesTotal:  &testCasesTotal,
	}
	if output != nil && *output != "" {
		result.Output = *output
	}
	if errMsg != nil {
		result.Error = errMsg
	}

	payloadBytes, _ := json.Marshal(result)
	channelName := "execution_result:" + submission.ID.String()

	p.RedisClient.Publish(ctx, channelName, string(payloadBytes))

	p.Logger.Info("Finished processing task", map[string]interface{}{"session_id": submission.ID.String(), "status": status})
	return nil
}
