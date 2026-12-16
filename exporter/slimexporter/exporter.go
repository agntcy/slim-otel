// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package slimexporter

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/collector/component"
	"go.opentelemetry.io/collector/pdata/plog"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	"go.uber.org/zap"

	slim "github.com/agntcy/slim-bindings-go/v3"
	slimcommon "github.com/agntcy/slim-otel/internal/slim"
	"github.com/agntcy/slim-otel/slimconfig"
)

const (
	sessionTimeoutMs  = 1000
	defaultMaxRetries = 10
	defaultIntervalMs = 1000
)

// slimExporter implements the exporter for traces, metrics, and logs
type slimExporter struct {
	config     *Config
	signalType slimconfig.SignalType
	app        *slim.App
	connID     uint64
	sessions   *slimcommon.SessionsList
	cancelFunc context.CancelFunc
}

// createApp creates a new slim application and connects to the SLIM server
// if not done yet. Returns the app instance and connection ID.
func CreateApp(
	ctx context.Context,
	cfg *Config,
	signalType slimconfig.SignalType,
) (*slim.App, uint64, error) {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	connID, err := slimcommon.InitAndConnect(*cfg.ConnectionConfig)
	if err != nil {
		return nil, 0, err
	}

	logger.Info("connected to SLIM server",
		zap.String("endpoint", cfg.ConnectionConfig.Address),
		zap.Uint64("connection_id", connID),
	)

	exporterName, err := cfg.ExporterNames.GetNameForSignal(string(signalType))
	if err != nil {
		return nil, 0, err
	}

	app, err := slimcommon.CreateApp(exporterName, cfg.SharedSecret, connID, slim.DirectionSend)
	if err != nil {
		return nil, 0, err
	}

	slimcommon.LoggerFromContextOrDefault(ctx).Info("created SLIM app",
		zap.String("app_name", exporterName),
		zap.String("signal", string(signalType)))
	return app, connID, nil
}

// createSessionForChannel creates a session for the given channel, invites the given
// participants, and registers the session in e.sessions.
func createSessionForChannel(
	ctx context.Context,
	e *slimExporter,
	channelName string,
	participants []string,
	mlsEnabled bool,
) error {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)

	name, err := slimcommon.SplitID(channelName)
	if err != nil {
		return fmt.Errorf("failed to parse channel name: %w", err)
	}

	interval := time.Millisecond * defaultIntervalMs
	var mlsSettings *slim.MlsSettings
	if mlsEnabled {
		mlsSettings = &slim.MlsSettings{HeaderIntegrityValidationPercent: 100}
	}
	sessionConfig := slim.SessionConfig{
		SessionType: slim.SessionTypeGroup,
		MlsSettings: mlsSettings,
		MaxRetries:  &[]uint32{defaultMaxRetries}[0],
		Interval:    &interval,
		Metadata:    make(map[string]string),
	}

	session, err := e.app.CreateSessionAndWait(sessionConfig, name)
	if err != nil {
		return fmt.Errorf("failed to create the session: %w", err)
	}

	logger.Info("Created session for channel",
		zap.String("signal", string(e.signalType)),
		zap.String("channel", channelName))

	for _, participant := range participants {
		participantName, parseErr := slimcommon.SplitID(participant)
		if parseErr != nil {
			_ = e.app.DeleteSessionAndWait(session)
			return fmt.Errorf("failed to parse participant name %s for channel %s: %w", participant, channelName, parseErr)
		}
		if routeErr := e.app.SetRoute(participantName, e.connID); routeErr != nil {
			_ = e.app.DeleteSessionAndWait(session)
			return fmt.Errorf("failed to set route for participant %s for channel %s: %w", participant, channelName, routeErr)
		}
		if inviteErr := session.InviteAndWait(participantName); inviteErr != nil {
			_ = e.app.DeleteSessionAndWait(session)
			return fmt.Errorf("failed to invite participant %s for channel %s: %w", participant, channelName, inviteErr)
		}
	}

	if addErr := e.sessions.AddSession(ctx, session); addErr != nil {
		_ = e.app.DeleteSessionAndWait(session)
		return fmt.Errorf("failed to add session for channel %s: %w", channelName, addErr)
	}

	logger.Info("Created session and invited participants",
		zap.String("signal", string(e.signalType)),
		zap.String("channel", channelName),
		zap.Strings("participants", participants))

	return nil
}

// createSessionsAndInvite creates sessions for all configured channels
func createSessionsAndInvite(
	ctx context.Context,
	e *slimExporter,
) error {
	signalType := string(e.signalType)
	for _, config := range e.config.Channels {
		if config.Signal != signalType {
			continue
		}
		if err := createSessionForChannel(ctx, e, config.ChannelName, config.Participants, config.MlsEnabled); err != nil {
			return err
		}
	}
	return nil
}

// listenForSessions listens for all incoming sessions
func listenForSessions(ctx context.Context, e *slimExporter) {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	logger.Info("Listener started, waiting for incoming sessions...")

	for {
		select {
		case <-ctx.Done():
			logger.Info("Shutting down listener...")
			return

		default:
			timeout := time.Millisecond * sessionTimeoutMs
			session, err := e.app.ListenForSession(&timeout)
			if err != nil {
				// no error, this is just the timeout
				continue
			}

			logger.Info("New session received",
				zap.String("signal", string(e.signalType)))

			// add session to the list
			err = e.sessions.AddSession(ctx, session)
			if err != nil {
				logger.Error("Failed to add session", zap.String("signal", string(e.signalType)), zap.Error(err))
				continue
			}
		}
	}
}

// newSlimExporter creates a new instance of the slim exporter
func newSlimExporter(ctx context.Context, cfg *Config, signalType slimconfig.SignalType) (*slimExporter, error) {
	app, connID, err := CreateApp(ctx, cfg, signalType)
	if err != nil {
		return nil, fmt.Errorf("failed to create/connect app: %w", err)
	}

	slim := &slimExporter{
		config:     cfg,
		signalType: signalType,
		app:        app,
		connID:     connID,
		sessions:   slimcommon.NewSessionsList(signalType),
	}

	return slim, nil
}

// start is invoked during service startup
func (e *slimExporter) start(ctx context.Context, _ component.Host) error {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	logger.Info("Starting Slim exporter",
		zap.String("signal", string(e.signalType)))

	// create all sessions defined in the config
	err := createSessionsAndInvite(ctx, e)
	if err != nil {
		return err
	}

	// Create a background context for the listener goroutine
	listenerCtx, cancel := context.WithCancel(context.Background())
	// Copy logger from the original context to the new background context
	listenerCtx = slimcommon.InitContextWithLogger(listenerCtx, logger)
	e.cancelFunc = cancel

	// start to listen for incoming sessions
	logger.Info("Start to listen for new sessions", zap.String("signal", string(e.signalType)))
	go listenForSessions(listenerCtx, e)

	return nil
}

// shutdown is invoked during service shutdown
func (e *slimExporter) shutdown(ctx context.Context) error {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	logger.Info("Shutting down Slim exporter", zap.String("signal", string(e.signalType)))

	// stop the receiver listener by canceling the background context
	if e.cancelFunc != nil {
		e.cancelFunc()
	}

	// remove all sessions
	e.sessions.DeleteAll(ctx, e.app)

	// destroy the app
	e.app.Destroy()

	return nil
}

// deleteAndRecreateSession hard-deletes a stalled session and recreates it.
//
// Hard-deleting the session fires all pending Rust ack_notifiers with
// SessionError::SessionClosed, which unblocks any goroutines still waiting in
// PublishAndWait from a previous publish cycle.  A new session is then created
// and the configured participants are re-invited so the channel recovers without
// requiring a full collector restart.
func (e *slimExporter) deleteAndRecreateSession(ctx context.Context, session *slim.Session, channelName string) {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)

	// Delete the old session. This triggers SessionSender::close() in Rust which
	// fires all pending ack_notifiers, unblocking any goroutines still stuck in
	// PublishAndWait from a prior publish cycle.
	if err := e.app.DeleteSessionAndWait(session); err != nil {
		logger.Warn("Error deleting stalled session",
			zap.String("channel", channelName),
			zap.Error(err))
		// Continue: even if delete fails, attempt to recreate.
	}

	signalType := string(e.signalType)
	for _, config := range e.config.Channels {
		if config.ChannelName != channelName || config.Signal != signalType {
			continue
		}
		if err := createSessionForChannel(ctx, e, channelName, config.Participants, config.MlsEnabled); err != nil {
			logger.Error("Failed to recreate stalled session",
				zap.String("channel", channelName),
				zap.Error(err))
		} else {
			logger.Info("Recreated stalled session",
				zap.String("channel", channelName),
				zap.String("signal", signalType))
		}
		return
	}

	logger.Error("No channel config found for stalled session, channel will be silent until restart",
		zap.String("channel", channelName),
		zap.String("signal", signalType))
}

// publishData sends data to all sessions, removes closed ones, and recreates stalled ones.
func (e *slimExporter) publishData(ctx context.Context, data []byte) error {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	closedSessions, stalledSessions, err := e.sessions.PublishToAll(ctx, data)
	if err != nil {
		return err
	}

	// Remove closed sessions after iteration
	for _, id := range closedSessions {
		logger.Info("Removing closed session", zap.Uint32("session_id", id))
		if _, removeErr := e.sessions.RemoveSessionByID(ctx, id); removeErr != nil {
			return removeErr
		}
	}

	// Recreate stalled sessions in the background.  The session is removed from the
	// active list immediately so future publishes do not hit the same stall.
	for _, id := range stalledSessions {
		session, getErr := e.sessions.GetSessionByID(ctx, id)
		if getErr != nil {
			logger.Error("Failed to get stalled session for recreation", zap.Uint32("session_id", id), zap.Error(getErr))
			continue
		}
		dst, dstErr := session.Destination()
		if dstErr != nil {
			logger.Error("Failed to get stalled session destination", zap.Uint32("session_id", id), zap.Error(dstErr))
			continue
		}
		channelName := dst.String()

		logger.Warn("Session stalled (receiver offline), scheduling recreation",
			zap.Uint32("session_id", id),
			zap.String("channel", channelName))

		if _, removeErr := e.sessions.RemoveSessionByID(ctx, id); removeErr != nil {
			logger.Error("Failed to remove stalled session", zap.Uint32("session_id", id), zap.Error(removeErr))
			continue
		}

		// Run deletion + recreation in the background to avoid blocking the exporter's
		// send path.  Any subsequent publish to this channel will find no session and
		// be silently dropped until recreation completes; exporterhelper will retry.
		go e.deleteAndRecreateSession(ctx, session, channelName)
	}

	return nil
}

// pushTraces exports trace data
func (e *slimExporter) pushTraces(ctx context.Context, td ptrace.Traces) error {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	marshaler := ptrace.ProtoMarshaler{}
	message, err := marshaler.MarshalTraces(td)
	if err != nil {
		logger.Error("Failed to marshal traces to OTLP format", zap.Error(err))
		return err
	}

	return e.publishData(ctx, message)
}

// pushMetrics exports metrics data
func (e *slimExporter) pushMetrics(ctx context.Context, md pmetric.Metrics) error {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	marshaler := pmetric.ProtoMarshaler{}
	message, err := marshaler.MarshalMetrics(md)
	if err != nil {
		logger.Error("Failed to marshal metrics to OTLP format", zap.Error(err))
		return err
	}

	return e.publishData(ctx, message)
}

// pushLogs exports logs data
func (e *slimExporter) pushLogs(ctx context.Context, ld plog.Logs) error {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	marshaler := plog.ProtoMarshaler{}
	message, err := marshaler.MarshalLogs(ld)
	if err != nil {
		logger.Error("Failed to marshal logs to OTLP format", zap.Error(err))
		return err
	}

	return e.publishData(ctx, message)
}
