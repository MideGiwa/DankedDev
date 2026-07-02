package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"DankDev/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// LeetCodeExample maps to the "examples" array in the JSON file
type LeetCodeExample struct {
	ExampleText string `json:"example_text"`
}

// LeetCodeProblem maps to the root structure of the JSON file
type LeetCodeProblem struct {
	Title        string            `json:"title"`
	Difficulty   string            `json:"difficulty"`
	Description  string            `json:"description"`
	Examples     []LeetCodeExample `json:"examples"`
	CodeSnippets map[string]string `json:"code_snippets"`
}

func main() {
	// 1. Connect to the database
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		// Fallback to local default if not provided
		dsn = "host=localhost user=postgres password=postgres dbname=danked-db port=5432 sslmode=disable"
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// 2. Ensure the tables exist
	err = db.AutoMigrate(&models.Problem{}, &models.TestCase{})
	if err != nil {
		log.Fatalf("Failed to migrate tables: %v", err)
	}

	// 3. Define the 10 problems to extract from the cloned repo
	problemFiles := []string{
		"0001-two-sum.json",
		"0020-valid-parentheses.json",
		"0070-climbing-stairs.json",
		"0121-best-time-to-buy-and-sell-stock.json",
		"0003-longest-substring-without-repeating-characters.json",
		"0011-container-with-most-water.json",
		"0033-search-in-rotated-sorted-array.json",
		"0200-number-of-islands.json",
		"0004-median-of-two-sorted-arrays.json",
		"0051-n-queens.json",
	}

	baseDir := filepath.Join("tmp", "leetcode-problems", "problems")

	// 4. Regex parsers to extract standard I/O from LeetCode's human-readable strings
	// Matches: "Input: {input}\nOutput: {output}\n"
	ioRegex := regexp.MustCompile(`(?s)Input:\s*(.*?)\nOutput:\s*(.*?)(?:\n|$)`)
	// Matches variable assignments like "nums = " or "target = "
	varAssignmentRegex := regexp.MustCompile(`[a-zA-Z0-9_]+\s*=\s*`)

	log.Println("Starting database seed...")

	for _, filename := range problemFiles {
		path := filepath.Join(baseDir, filename)
		data, err := os.ReadFile(path)
		if err != nil {
			log.Printf("⚠️ Failed to read %s: %v", filename, err)
			continue
		}

		var lcp LeetCodeProblem
		if err := json.Unmarshal(data, &lcp); err != nil {
			log.Printf("⚠️ Failed to parse %s: %v", filename, err)
			continue
		}

		// Convert CodeSnippets map to raw JSON bytes for our Templates column
		templatesJSON, _ := json.Marshal(lcp.CodeSnippets)

		// Create the DankedDev problem record
		problem := models.Problem{
			Title:         lcp.Title,
			Description:   lcp.Description,
			Difficulty:    lcp.Difficulty,
			TimeLimitMs:   2000,
			MemoryLimitMb: 128,
			Templates:     templatesJSON,
		}

		if err := db.Create(&problem).Error; err != nil {
			log.Printf("❌ Failed to insert problem %s: %v", lcp.Title, err)
			continue
		}

		log.Printf("✅ Inserted problem: %s", problem.Title)

		// Process and insert TestCases
		for i, ex := range lcp.Examples {
			matches := ioRegex.FindStringSubmatch(ex.ExampleText)
			if len(matches) < 3 {
				continue // No matching Input/Output structure found
			}

			rawInput := matches[1]
			rawOutput := matches[2]

			/* 
			 * Clean the input data for Standard I/O usage.
			 * Example raw: "nums = [2,7,11,15], target = 9"
			 * 1. Remove assignments -> "[2,7,11,15], 9"
			 * 2. Replace comma+space with newline -> "[2,7,11,15]\n9"
			 */
			cleanInput := varAssignmentRegex.ReplaceAllString(rawInput, "")
			cleanInput = strings.ReplaceAll(cleanInput, ", ", "\n")
			cleanInput = strings.TrimSpace(cleanInput)
			
			rawOutput = strings.TrimSpace(rawOutput)

			tc := models.TestCase{
				ProblemID:      problem.ID,
				InputData:      cleanInput,
				ExpectedOutput: rawOutput,
				IsHidden:       i > 0, // First example is public, the rest are hidden test cases
			}

			if err := db.Create(&tc).Error; err != nil {
				log.Printf("  -> ❌ Failed to insert test case for %s: %v", lcp.Title, err)
			} else {
				visibility := "Hidden"
				if !tc.IsHidden {
					visibility = "Public"
				}
				log.Printf("  -> ✅ Added %s TestCase", visibility)
			}
		}
	}
	
	log.Println("🎉 Seeding complete!")
}
