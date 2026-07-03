package main

import (
	"encoding/json"
	"log"
	"os"

	"DankDev/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// SeedProblem matches our seed_data.json structure
type SeedProblem struct {
	Title         string          `json:"title"`
	Difficulty    string          `json:"difficulty"`
	Description   string          `json:"description"`
	TimeLimitMs   int             `json:"time_limit_ms"`
	MemoryLimitMb int             `json:"memory_limit_mb"`
	Examples      json.RawMessage `json:"examples"`
	TestCases     []struct {
		Input          string `json:"input"`
		ExpectedOutput string `json:"expected_output"`
		IsHidden       bool   `json:"is_hidden"`
	} `json:"test_cases"`
}

func main() {
	// 1. Connect to the database
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=postgres dbname=danked-db port=5432 sslmode=disable"
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// 2. Wipe existing data to ensure a clean slate
	log.Println("Wiping existing problems and test cases...")
	// Delete TestCases first to satisfy foreign key constraints, then Problems
	db.Exec("DELETE FROM test_cases")
	db.Exec("DELETE FROM problems")

	// Ensure tables exist
	db.AutoMigrate(&models.Problem{}, &models.TestCase{})

	// 3. Read seed_data.json
	data, err := os.ReadFile("scripts/seed_data.json")
	if err != nil {
		log.Fatalf("Failed to read seed_data.json: %v", err)
	}

	var problems []SeedProblem
	if err := json.Unmarshal(data, &problems); err != nil {
		log.Fatalf("Failed to parse JSON: %v", err)
	}

	// 4. Define our base starter templates
	templates := map[string]string{
		"javascript": "const fs = require('fs');\n\nfunction solve() {\n    const input = fs.readFileSync('/dev/stdin', 'utf-8');\n    // Your code here\n}\n\nsolve();",
		"python":     "import sys\n\ndef solve():\n    input_data = sys.stdin.read()\n    # Your code here\n\nif __name__ == '__main__':\n    solve()",
		"go":         "package main\n\nimport (\n\t\"fmt\"\n\t\"io\"\n\t\"os\"\n)\n\nfunc main() {\n\tinput, _ := io.ReadAll(os.Stdin)\n\t// Your code here\n}",
		"java":       "import java.util.Scanner;\n\npublic class Solution {\n    public static void main(String[] args) {\n        Scanner scanner = new Scanner(System.in);\n        // Your code here\n    }\n}",
		"kotlin":     "import java.util.Scanner\n\nfun main(args: Array<String>) {\n    val scanner = Scanner(System.`in`)\n    // Your code here\n}",
		"cpp":        "#include <iostream>\n\nusing namespace std;\n\nint main() {\n    // Your code here\n    return 0;\n}",
	}

	templatesJSON, _ := json.Marshal(templates)

	log.Println("Starting database seed...")

	for _, p := range problems {
		problem := models.Problem{
			Title:         p.Title,
			Description:   p.Description,
			Difficulty:    p.Difficulty,
			TimeLimitMs:   p.TimeLimitMs,
			MemoryLimitMb: p.MemoryLimitMb,
			Templates:     templatesJSON,
			Examples:      p.Examples,
		}

		if err := db.Create(&problem).Error; err != nil {
			log.Printf("❌ Failed to insert problem %s: %v", p.Title, err)
			continue
		}
		log.Printf("✅ Inserted problem: %s", problem.Title)

		for _, tc := range p.TestCases {
			testCase := models.TestCase{
				ProblemID:      problem.ID,
				InputData:      tc.Input,
				ExpectedOutput: tc.ExpectedOutput,
				IsHidden:       tc.IsHidden,
			}
			if err := db.Create(&testCase).Error; err != nil {
				log.Printf("  -> ❌ Failed to insert test case for %s: %v", p.Title, err)
			}
		}
	}
	
	log.Println("🎉 Seeding complete!")
}
