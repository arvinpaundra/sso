package cmd

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/arvinpaundra/sso/internal/app"
	"github.com/arvinpaundra/sso/internal/config"
	"github.com/arvinpaundra/sso/internal/database"
	"github.com/arvinpaundra/sso/internal/infrastructure/clock"
	"github.com/arvinpaundra/sso/internal/infrastructure/mail"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

var port string

var restCmd = &cobra.Command{
	Use:   "rest",
	Short: "Start the HTTP server",
	RunE: func(cmd *cobra.Command, _ []string) error {
		logger, err := zap.NewProduction()
		if err != nil {
			return err
		}

		cfg, err := config.Load()
		if err != nil {
			return err
		}

		db, err := database.Open(cfg.DatabaseURL, logger)
		if err != nil {
			return err
		}

		ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()

		handler, err := app.New(app.Deps{
			Context: ctx,
			Config:  cfg,
			DB:      db,
			Logger:  logger,
			Clock:   clock.System{},
			Mailer: mail.NewResend(mail.Settings{
				APIKey: cfg.ResendAPIKey,
				From:   cfg.MailFrom,
			}),
		})
		if err != nil {
			return err
		}

		server := &http.Server{
			Addr:              ":" + port,
			Handler:           handler,
			TLSConfig:         cfg.TLS,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       time.Minute,
		}

		failed := make(chan error, 1)
		go func() {
			if cfg.TLS != nil {
				// An empty file pair makes the server use the certificate already in TLSConfig.
				failed <- server.ListenAndServeTLS("", "")

				return
			}

			failed <- server.ListenAndServe()
		}()

		logger.Info("listening", zap.String("addr", server.Addr))

		select {
		case err := <-failed:
			return err
		case <-ctx.Done():
		}

		shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := server.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}

		return nil
	},
}

func init() {
	restCmd.Flags().StringVarP(&port, "port", "p", "8000", "port to listen on")
	rootCmd.AddCommand(restCmd)
}
