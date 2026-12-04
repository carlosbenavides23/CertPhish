package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/d-Rickyy-b/certstream-server-go/event"
	"github.com/d-Rickyy-b/certstream-server-go/internal/certstream"
	"github.com/d-Rickyy-b/certstream-server-go/internal/config"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:           "certstream-server-go",
	SilenceErrors: true, SilenceUsage: true,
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
		return runDevelopment(cmd.Context(), cfg, cmd.ErrOrStderr())
	},
}

func report(w io.Writer, s certstream.Snapshot) error {
	_, err := fmt.Fprintf(w, "collector ct_certificates=%d ct_precertificates=%d ct_processed=%d events_accepted=%d events_delivered=%d rejected_saturation=%d canceled=%d consumer_errors=%d expired=%d uncertain=%d rejected_terminal=%d queued=%d parser_rejected=%d acquisition_expired=%d acquisition_canceled=%d workers=%d degraded=%t\n", s.CT.Certificates, s.CT.Precertificates, s.CT.Certificates+s.CT.Precertificates, s.Delivery.Accepted, s.Delivery.Delivered, s.Delivery.Saturated, s.Delivery.Canceled, s.Delivery.ConsumerErrors, s.Delivery.Expired, s.Delivery.Uncertain, s.Delivery.RejectedTerminal, s.Delivery.Queued, s.CT.ParserRejected, s.CT.AcquisitionExpired, s.CT.AcquisitionCanceled, s.Source.Workers, s.Source.Degraded)
	return err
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
	var reportingErr error
	go func() {
		defer close(reporterDone)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := report(stderr, c.Snapshot()); err != nil {
					reportingErr = err
					c.Stop()
					return
				}
			case <-done:
				return
			}
		}
	}()
	noticeDone := make(chan struct{})
	go func() {
		defer close(noticeDone)
		select {
		case at := <-c.ShutdownStarted():
			notifyShutdown(ctx, at)
		case <-done:
		}
	}()
	err = c.Start()
	notifyShutdown(ctx, time.Now())
	close(done)
	<-noticeDone
	<-reporterDone
	err = errors.Join(err, reportingErr, report(stderr, c.Snapshot()))
	if err != nil {
		fmt.Fprintf(stderr, "collector terminated: %v\n", err)
		return err
	}
	return nil
}

func Execute() {
	err := executeProcess(func(ctx context.Context) error {
		err := rootCmd.ExecuteContext(ctx)
		if err != nil {
			notifyShutdown(ctx, time.Now())
			fmt.Fprintf(rootCmd.ErrOrStderr(), "collector error: %v\n", err)
		}
		return err
	})
	if err != nil {
		os.Exit(1)
	}
}
func init() {
	rootCmd.PersistentFlags().StringP("config", "c", "config.yaml", "Path to the collector YAML configuration")
	rootCmd.Flags().BoolP("version", "v", false, "Print upstream version and exit")
}
