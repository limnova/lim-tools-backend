package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/limnova/lim-tools-backend/internal/config"
	"github.com/limnova/lim-tools-backend/internal/platform/database"
	"github.com/limnova/lim-tools-backend/migrations"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 || (args[0] != "up" && args[0] != "status" && args[0] != "down") {
		return errors.New("usage: migrate up | status | down")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := database.OpenWithOptions(ctx, cfg.DatabaseURL, database.PoolOptions{
		MaxOpenConns:     2,
		MaxIdleConns:     1,
		StatementTimeout: "2min",
	})
	if err != nil {
		return err
	}
	defer db.Close()
	provider, err := migrations.New(db)
	if err != nil {
		return err
	}
	switch args[0] {
	case "up":
		results, err := provider.Up(ctx)
		if err != nil {
			return err
		}
		fmt.Printf("Applied %d migration(s)\n", len(results))
	case "status":
		statuses, err := provider.Status(ctx)
		if err != nil {
			return err
		}
		for _, s := range statuses {
			fmt.Printf("%s\t%s\n", s.State, s.Source.Path)
		}
	case "down":
		result, err := provider.Down(ctx)
		if err != nil {
			return err
		}
		fmt.Println(result)
	}
	return nil
}
