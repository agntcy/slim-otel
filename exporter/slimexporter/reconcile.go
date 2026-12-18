// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package slimexporter

import (
	"context"
	"time"

	"go.uber.org/zap"

	slim "github.com/agntcy/slim-bindings-go/v3"
	slimcommon "github.com/agntcy/slim-otel/internal/slim"
)

const defaultParticipantsCheckInterval = time.Minute

// managedChannel is a group session created (and moderated) by this exporter
// together with the configuration of its channel.
type managedChannel struct {
	session groupSession
	// ID of the session in the exporter's sessions list
	id     uint32
	signal string
	config ChannelsConfig
}

// groupSession is the subset of *slim.Session used to keep a group populated.
type groupSession interface {
	ParticipantsList() ([]slim.ParticipantInfo, error)
	InviteAndWait(participant *slim.Name) error
	RemoveAndWait(participant *slim.Name) error
}

// reconcileParticipants periodically makes sure that every participant
// configured for a channel is an online member of the channel session. It
// returns when ctx is canceled.
func (e *slimExporter) reconcileParticipants(ctx context.Context, interval time.Duration) {
	logger := slimcommon.LoggerFromContextOrDefault(ctx)
	logger.Info("Participants check started",
		zap.String("signal", string(e.signalType)),
		zap.Duration("interval", interval))

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	setRoute := func(name *slim.Name) error { return e.app.SetRoute(name, e.connID) }
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, channel := range e.managed {
				// the session is dropped from the list when it is closed
				if _, err := e.sessions.GetSessionByID(ctx, channel.id); err != nil {
					logger.Debug("Skipping participants check, the session is not active anymore",
						zap.String("signal", string(e.signalType)),
						zap.String("channel", channel.config.ChannelName))
					continue
				}
				reconcileChannel(ctx, channel, setRoute)
			}
		}
	}
}

// reconcileChannel compares the members of a channel session with the
// configured participants:
//   - online member: nothing to do
//   - not a member (never joined, skipped at startup or evicted): invite
//   - offline member: remove and invite again. SLIM refuses to invite a
//     participant that is already in the group, even if it is offline, and a
//     restarted participant has lost its session state.
//
// Failures are logged and retried at the next check.
func reconcileChannel(
	ctx context.Context,
	channel managedChannel,
	setRoute func(*slim.Name) error,
) {
	logger := slimcommon.LoggerFromContextOrDefault(ctx).With(zap.String("signal", channel.signal))
	channelName := channel.config.ChannelName

	infos, err := channel.session.ParticipantsList()
	if err != nil {
		logger.Warn("Failed to get the participants list",
			zap.String("channel", channelName), zap.Error(err))
		return
	}
	// Participants are matched by name only, without the instance ID. If several
	// instances share the same name they are treated as a single participant.
	status := make(map[string]slim.ParticipantStatus, len(infos))
	for _, info := range infos {
		status[info.Name.String()] = info.Status
	}

	for _, participant := range channel.config.Participants {
		if ctx.Err() != nil {
			return
		}

		name, err := slimcommon.SplitID(participant)
		if err != nil {
			continue // already validated when the session was created
		}

		current, member := status[name.String()]
		if member && current == slim.ParticipantStatusOnline {
			continue
		}

		if member {
			logger.Info("Participant is offline, removing it before inviting it again",
				zap.String("channel", channelName), zap.String("participant", participant))
			// Removing an unreachable participant waits for its ACK, so it
			// usually reports a timeout even though the participant is removed.
			// Check the membership again to tell the two cases apart.
			if err := channel.session.RemoveAndWait(name); err != nil {
				if stillMember(channel.session, name) {
					logger.Warn("Failed to remove offline participant, will retry at the next check",
						zap.String("channel", channelName),
						zap.String("participant", participant), zap.Error(err))
					continue
				}
				logger.Debug("Remove of offline participant reported an error but it is not a member anymore",
					zap.String("channel", channelName),
					zap.String("participant", participant), zap.Error(err))
			}
		}

		if err := setRoute(name); err != nil {
			logger.Warn("Failed to set route for participant",
				zap.String("channel", channelName),
				zap.String("participant", participant), zap.Error(err))
			continue
		}
		if err := channel.session.InviteAndWait(name); err != nil {
			logger.Warn("Failed to invite participant, will retry at the next check",
				zap.String("channel", channelName),
				zap.String("participant", participant), zap.Error(err))
			continue
		}
		logger.Info("Participant (re)invited",
			zap.String("channel", channelName), zap.String("participant", participant))
	}
}

// stillMember reports whether name is in the session participants. If the list
// cannot be read, the participant is assumed to be still a member.
func stillMember(session groupSession, name *slim.Name) bool {
	infos, err := session.ParticipantsList()
	if err != nil {
		return true
	}
	for _, info := range infos {
		if info.Name.String() == name.String() {
			return true
		}
	}
	return false
}
