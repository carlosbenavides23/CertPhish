package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/d-Rickyy-b/certstream-server-go/event"
	"github.com/d-Rickyy-b/certstream-server-go/internal/certstream"
	"github.com/d-Rickyy-b/certstream-server-go/internal/config"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "certstream-server-go",
	Short: "CertPhish headless collector development runner",
	RunE: func(cmd *cobra.Command, _ []string) error {
		version, err := cmd.Flags().GetBool("version")
		if err != nil {
			return err
		}
		if version {
			fmt.Fprintf(cmd.OutOrStdout(), "CertPhish collector (upstream %s, adapted)\n", config.Version)
			return nil
		}
		path, err := cmd.Flags().GetString("config")
		if err != nil {
			return err
		}
		cfg, err := config.ReadConfig(path)
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return runDevelopment(ctx, cfg, cmd.ErrOrStderr())
	},
}

func report(w io.Writer, s certstream.Snapshot) {
	fmt.Fprintf(w, "collector ct_certificates=%d ct_precertificates=%d ct_processed=%d events_accepted=%d events_delivered=%d rejected_saturation=%d canceled=%d consumer_errors=%d\n", s.CT.Certificates, s.CT.Precertificates, s.CT.Certificates+s.CT.Precertificates, s.Delivery.Accepted, s.Delivery.Delivered, s.Delivery.Saturated, s.Delivery.Canceled, s.Delivery.ConsumerErrors)
}

// The development consumer accepts structured events without detection or retention.
func runDevelopment(ctx context.Context, cfg config.Config, stderr io.Writer) error {
	c, err := certstream.NewCollector(ctx, cfg, func(context.Context, event.Event) error { return nil })
	if err != nil {
		return err
	}
	defer c.Close()
	done := make(chan struct{})
	reporterDone := make(chan struct{})
	go func() {
		defer close(reporterDone)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				report(stderr, c.Snapshot())
			case <-done:
				return
			}
		}
	}()
	err = c.Start()
	close(done)
	<-reporterDone
	report(stderr, c.Snapshot())
	if err != nil && !(ctx.Err() != nil && errors.Is(err, ctx.Err())) {
		fmt.Fprintf(stderr, "collector terminated: %v\n", err)
		return err
	}
	return nil
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
func init() {
	rootCmd.PersistentFlags().StringP("config", "c", "config.yaml", "Path to the collector YAML configuration")
	rootCmd.Flags().BoolP("version", "v", false, "Print upstream version and exit")
}
