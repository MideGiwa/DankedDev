//go:build ignore

package main

import (
	"fmt"
	"DankDev/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	dsn := "host=localhost user=postgres password=password dbname=online_judge port=5432 sslmode=disable TimeZone=UTC"
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		panic(err)
	}

	var problems []models.Problem
	db.Find(&problems)
	fmt.Printf("Found %d problems.\n", len(problems))
	for _, p := range problems {
		fmt.Printf("- %s: %s (%s)\n", p.ID.String(), p.Title, p.Difficulty)
	}
}
