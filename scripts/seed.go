package main

import (
	"encoding/json"
	"os"

	"DankDev/models"

	"github.com/google/uuid"
	"github.com/midegiwa/snitch"
	"github.com/midegiwa/snitch/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	cfg := config.LoggerConfig{
		Level:       "info",
		ServiceName: "online-judge-seeder",
		Transports: config.TransportsConfig{
			Console: true,
		},
	}

	logger, err := snitch.InitLogger(cfg)
	if err != nil {
		panic(err)
	}

	dsn := "host=localhost user=postgres password=password dbname=online_judge port=5432 sslmode=disable TimeZone=UTC"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		logger.Error("Failed to connect to database", map[string]interface{}{"error": err.Error()})
		os.Exit(1)
	}

	db.AutoMigrate(&models.User{}, &models.Problem{})

	// 1. Create a dummy user
	user := models.User{
		ID:           uuid.MustParse("00000000-0000-0000-0000-000000000001"),
		Username:     "frontend_user",
		Email:        "frontend@example.com",
		PasswordHash: "hashedpassword",
	}
	db.FirstOrCreate(&user, models.User{ID: user.ID})

	templatesMap := map[string]string{
		"javascript": "const fs = require('fs');\nconst input = fs.readFileSync(0, 'utf-8').trim();\n// Input is a single string. Parse it as needed.\n// For Two Sum: input might be '2,7,11,15|9'\n\nfunction twoSum(nums, target) {\n    // Write your logic here\n    return [];\n}\n\n// Example test runner (adjust based on input format):\n// const parts = input.split('|');\n// const nums = parts[0].split(',').map(Number);\n// const target = Number(parts[1]);\n// console.log(twoSum(nums, target).join(','));",
		"python": "import sys\ninput_data = sys.stdin.read().strip()\n\ndef two_sum(nums, target):\n    # Write your logic here\n    return []\n\n# Example test runner:\n# parts = input_data.split('|')\n# if len(parts) == 2:\n#     nums = list(map(int, parts[0].split(',')))\n#     target = int(parts[1])\n#     res = two_sum(nums, target)\n#     print(','.join(map(str, res)))",
		"go": "package main\nimport (\n\t\"fmt\"\n\t\"io\"\n\t\"os\"\n)\n\nfunc twoSum(nums []int, target int) []int {\n\t// Write your logic here\n\treturn nil\n}\n\nfunc main() {\n\tb, _ := io.ReadAll(os.Stdin)\n\t// Parse input string from b and call twoSum\n\tfmt.Println(string(b))\n}",
		"java": "import java.util.Scanner;\n\npublic class Main {\n    public static int[] twoSum(int[] nums, int target) {\n        // Write your logic here\n        return new int[]{};\n    }\n\n    public static void main(String[] args) {\n        Scanner scanner = new Scanner(System.in);\n        if(scanner.hasNext()) {\n            String input = scanner.useDelimiter(\"\\\\A\").next();\n            // Parse input string and call twoSum\n            System.out.println(input);\n        }\n    }\n}",
		"cpp": "#include <iostream>\n#include <string>\n#include <vector>\nusing namespace std;\n\nvector<int> twoSum(vector<int>& nums, int target) {\n    // Write your logic here\n    return {};\n}\n\nint main() {\n    string input;\n    if (getline(cin, input, '\\0')) {\n        // Parse input string and call twoSum\n        cout << input << endl;\n    }\n    return 0;\n}",
	}
	templatesJSON, _ := json.Marshal(templatesMap)

	// 2. Create a dummy problem
	problem := models.Problem{
		ID:            uuid.MustParse("00000000-0000-0000-0000-000000000002"),
		Title:         "Two Sum",
		Description:   "Given an array of integers `nums` and an integer `target`, return indices of the two numbers such that they add up to `target`.\n\nYou may assume that each input would have exactly one solution, and you may not use the same element twice.\n\nYou can return the answer in any order.\n\n**Example 1:**\n```\nInput: nums = [2,7,11,15], target = 9\nOutput: [0,1]\nExplanation: Because nums[0] + nums[1] == 9, we return [0, 1].\n```",
		Difficulty:    "Easy",
		TimeLimitMs:   1000,
		MemoryLimitMb: 64,
		Templates:     templatesJSON,
	}
	db.Where(models.Problem{ID: problem.ID}).Assign(problem).FirstOrCreate(&problem)

	logger.Info("Database Seeded with Deterministic UUIDs Successfully!", map[string]interface{}{
		"user_id":    user.ID.String(),
		"problem_id": problem.ID.String(),
	})
}
