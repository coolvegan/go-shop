package main

import (
	"log"
	"os"
)

func main() {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "postgres://marco@localhost:5433/go_shop?sslmode=disable&host=/tmp"
	}

	db, err := OpenDB(connStr)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := RunSchema(db, "/schema.sql", "/seed.sql"); err != nil {
		log.Fatalf("run schema: %v", err)
	}

	log.Fatal(StartMCPServer(db, ":3335"))
}
