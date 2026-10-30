package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Lucas-Damasceno-dev/dock-trim/internal/cleaner"
	"github.com/Lucas-Damasceno-dev/dock-trim/internal/config"
	"github.com/Lucas-Damasceno-dev/dock-trim/internal/docker"
	"github.com/spf13/cobra"
)

var (
	version    = "1.0.0"
	configPath string
	dryRun     bool
	jsonOutput bool
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "dock-trim",
		Short: "dock-trim is an intelligent, rule-based Docker garbage collector daemon and CLI",
		Long: `dock-trim connects to your Docker daemon to automatically analyze and reclaim disk space
occupied by dangling images, orphaned volumes, stopped containers, and stale build caches.`,
	}

	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "dock-trim.yaml", "Path to config YAML file")
	rootCmd.PersistentFlags().BoolVarP(&dryRun, "dry-run", "d", false, "Simulate pruning without deleting resources")
	rootCmd.PersistentFlags().BoolVar(&jsonOutput, "json", false, "Output results as structured JSON")

	rootCmd.AddCommand(newRunCmd())
	rootCmd.AddCommand(newDaemonCmd())
	rootCmd.AddCommand(newAnalyzeCmd())
	rootCmd.AddCommand(newInitConfigCmd())
	rootCmd.AddCommand(newVersionCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func newRunCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "run",
		Short: "Execute a single cleanup pass",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadConfig(configPath)
			if err != nil {
				return err
			}
			if dryRun {
				cfg.DryRun = true
			}

			client, err := docker.NewRealClient()
			if err != nil {
				return fmt.Errorf("failed to connect to docker daemon: %w", err)
			}
			defer client.Close()

			ctx := context.Background()
			if err := client.Ping(ctx); err != nil {
				return fmt.Errorf("cannot reach docker daemon (is Docker running?): %w", err)
			}

			engine := cleaner.NewEngine(client, cfg)
			report, err := engine.Run(ctx, cfg.DryRun)
			if err != nil {
				return err
			}

			if jsonOutput || cfg.LogFormat == "json" {
				jsonStr, _ := report.RenderJSON()
				fmt.Println(jsonStr)
			} else {
				fmt.Print(report.RenderText())
			}
			return nil
		},
	}
}

func newAnalyzeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "analyze",
		Short: "Analyze potential reclaimable disk space (dry-run mode)",
		RunE: func(cmd *cobra.Command, args []string) error {
			dryRun = true
			runCmd := newRunCmd()
			return runCmd.RunE(cmd, args)
		},
	}
}

func newDaemonCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "daemon",
		Short: "Run in daemon mode with periodic cleanup ticks",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadConfig(configPath)
			if err != nil {
				return err
			}

			client, err := docker.NewRealClient()
			if err != nil {
				return fmt.Errorf("failed to connect to docker daemon: %w", err)
			}
			defer client.Close()

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			sigChan := make(chan os.Signal, 1)
			signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

			fmt.Printf("🚀 dock-trim daemon started (Interval: %v | DryRun: %v)\n", cfg.Interval, cfg.DryRun)
			fmt.Println("Press Ctrl+C to stop.")

			engine := cleaner.NewEngine(client, cfg)
			ticker := time.NewTicker(cfg.Interval)
			defer ticker.Stop()

			// Run immediately once on start
			if report, err := engine.Run(ctx, cfg.DryRun); err == nil {
				fmt.Print(report.RenderText())
			}

			for {
				select {
				case <-sigChan:
					fmt.Println("\n🛑 dock-trim daemon shutting down gracefully...")
					return nil
				case <-ticker.C:
					fmt.Printf("\n⏰ [%s] Starting scheduled prune cycle...\n", time.Now().Format("2006-01-02 15:04:05"))
					report, err := engine.Run(ctx, cfg.DryRun)
					if err != nil {
						fmt.Fprintf(os.Stderr, "Prune cycle error: %v\n", err)
					} else {
						fmt.Print(report.RenderText())
					}
				}
			}
		},
	}
}

func newInitConfigCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init-config [path]",
		Short: "Generate a default dock-trim.yaml configuration file",
		RunE: func(cmd *cobra.Command, args []string) error {
			target := "dock-trim.yaml"
			if len(args) > 0 {
				target = args[0]
			}
			if err := config.SaveDefaultConfig(target); err != nil {
				return fmt.Errorf("failed to write config file: %w", err)
			}
			fmt.Printf("✅ Default config saved to %s\n", target)
			return nil
		},
	}
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version info",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("dock-trim version %s\n", version)
		},
	}
}
