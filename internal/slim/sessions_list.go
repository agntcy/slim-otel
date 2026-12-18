// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package slimcommon

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"

	"go.uber.org/zap"

	slim "github.com/agntcy/slim-bindings-go/v3"
	"github.com/agntcy/slim-otel/slimconfig"
)

// SessionsList holds sessions related to a specific signal type
type SessionsList struct {
	mutex      sync.RWMutex
	signalType slimconfig.SignalType
	// map of session ID to Session
	sessionsByID map[uint32]*slim.Session
	// map of session Name to Session
	// used to check if there are duplicate sessions by name
	sessionsByName map[string]*slim.Session
	// map of session ID to session name. Use this to get session name when session is closed
	idToName map[uint32]string
}

// NewSessionsList creates a new SessionsList instance
func NewSessionsList(signalType slimconfig.SignalType) *SessionsList {
	return &SessionsList{
		signalType:     signalType,
		sessionsByID:   make(map[uint32]*slim.Session),
		sessionsByName: make(map[string]*slim.Session),
		idToName:       make(map[uint32]string),
	}
}

func (s *SessionsList) AddSession(_ context.Context, session *slim.Session) error {
	id, name, err := sessionKeys(session)
	if err != nil {
		return err
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.addLocked(id, name, session)
}

// sessionKeys returns the id and destination name of a session.
func sessionKeys(session *slim.Session) (uint32, string, error) {
	id, err := session.SessionId()
	if err != nil {
		return 0, "", fmt.Errorf("session id is not set")
	}

	name, err := session.Destination()
	if err != nil {
		return 0, "", fmt.Errorf("session name is not set")
	}
	return id, name.String(), nil
}

// addLocked adds a session. Caller must hold the write lock.
func (s *SessionsList) addLocked(id uint32, name string, session *slim.Session) error {
	if s.sessionsByID == nil {
		s.sessionsByID = make(map[uint32]*slim.Session)
		s.sessionsByName = make(map[string]*slim.Session)
		s.idToName = make(map[uint32]string)
	}
	// check if session with the same id or name already exists
	if _, exists := s.sessionsByID[id]; exists {
		return fmt.Errorf("session with id %d already exists", id)
	}
	if _, exists := s.sessionsByName[name]; exists {
		return fmt.Errorf("session with name %s already exists", name)
	}
	s.sessionsByID[id] = session
	s.sessionsByName[name] = session
	s.idToName[id] = name

	return nil
}

// AddOrReplaceSession adds a session. If a different session with the same
// name is already present (e.g. the peer died without closing it and then
// reconnected), the stale one is dropped from the list and returned so the
// caller can close it. Returned session is nil when nothing was replaced.
func (s *SessionsList) AddOrReplaceSession(_ context.Context, session *slim.Session) (*slim.Session, error) {
	id, name, err := sessionKeys(session)
	if err != nil {
		return nil, err
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.addOrReplaceLocked(id, name, session)
}

// addOrReplaceLocked implements AddOrReplaceSession. Caller must hold the write lock.
func (s *SessionsList) addOrReplaceLocked(id uint32, name string, session *slim.Session) (*slim.Session, error) {
	stale := s.sessionsByName[name]
	if stale != nil {
		// purge every id mapped to this name; ids are looked up in idToName
		// because FFI calls on the stale (possibly closed) session may fail
		for oldID, n := range s.idToName {
			if n == name {
				delete(s.sessionsByID, oldID)
				delete(s.idToName, oldID)
			}
		}
		delete(s.sessionsByName, name)
	}

	if err := s.addLocked(id, name, session); err != nil {
		return stale, err
	}
	return stale, nil
}

func (s *SessionsList) GetSessionByID(_ context.Context, id uint32) (*slim.Session, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	if s.sessionsByID == nil {
		return nil, fmt.Errorf("sessions map is nil")
	}
	session, exists := s.sessionsByID[id]

	if !exists {
		return nil, fmt.Errorf("session with id %d not found", id)
	}
	return session, nil
}

func (s *SessionsList) GetSessionByName(_ context.Context, name string) (*slim.Session, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	if s.sessionsByName == nil {
		return nil, fmt.Errorf("sessions map is nil")
	}

	session, exists := s.sessionsByName[name]
	if !exists {
		return nil, fmt.Errorf("session with name %s not found", name)
	}
	return session, nil
}

func (s *SessionsList) RemoveSessionByID(_ context.Context, id uint32) (*slim.Session, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.sessionsByID == nil {
		return nil, fmt.Errorf("sessions map is nil")
	}
	session, exists := s.sessionsByID[id]
	if !exists {
		return nil, fmt.Errorf("session with id %d not found", id)
	}

	// Get name from idToName map instead of calling session.Destination()
	// which fails on closed sessions
	name, exists := s.idToName[id]
	if !exists {
		return nil, fmt.Errorf("session name not found for id %d", id)
	}

	delete(s.sessionsByID, id)
	delete(s.sessionsByName, name)
	delete(s.idToName, id)
	return session, nil
}

func (s *SessionsList) RemoveSessionByName(_ context.Context, name string) (*slim.Session, error) {
	session, err := s.GetSessionByName(context.Background(), name)
	if err != nil {
		return nil, err
	}

	id, err := session.SessionId()
	if err != nil {
		return nil, fmt.Errorf("failed to get session id for name %s: %w", name, err)
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	delete(s.sessionsByID, id)
	delete(s.sessionsByName, name)
	delete(s.idToName, id)
	return session, nil
}

func (s *SessionsList) ListSessionNames(_ context.Context) []string {
	s.mutex.RLock()
	if s.sessionsByID == nil {
		s.mutex.RUnlock()
		// nothing to do
		return []string{}
	}

	// get the keys to avoid holding the lock during PublishAndWait
	keys := maps.Keys(s.sessionsByName)
	s.mutex.RUnlock()

	var sessionNames []string
	for name := range keys {
		sessionNames = append(sessionNames, name)
	}

	return sessionNames
}

func (s *SessionsList) DeleteAll(ctx context.Context, app *slim.App) {
	logger := LoggerFromContextOrDefault(ctx)
	if app == nil {
		logger.Warn("Cannot delete sessions, app is nil", zap.String("signal_type", string(s.signalType)))
		return
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.sessionsByID == nil {
		// nothing to do
		return
	}

	for id, session := range s.sessionsByID {
		if err := app.DeleteSessionAndWait(session); err != nil {
			// log and continue
			logger.Warn("failed to delete session",
				zap.Uint32("session_id", id),
				zap.Error(err))
		}
	}

	logger.Info("All sessions deleted for signal", zap.String("signal_type", string(s.signalType)))

	s.sessionsByID = nil
	s.sessionsByName = nil
	s.idToName = nil
}

// PublishToAll publishes data to all sessions and returns a list of closed session IDs.
// A failure on one session does not prevent publishing to the others: the
// remaining sessions are still attempted and all failures are returned joined
// in a single error. The closed session IDs are returned even when err is set,
// so the caller can remove them.
func (s *SessionsList) PublishToAll(ctx context.Context, data []byte) ([]uint32, error) {
	logger := LoggerFromContextOrDefault(ctx)

	if data == nil {
		return nil, fmt.Errorf("missing data")
	}

	s.mutex.RLock()
	if s.sessionsByID == nil {
		// nothing to do
		logger.Debug("No sessions to publish to", zap.String("signal_name", string(s.signalType)))
		s.mutex.RUnlock()
		return nil, nil
	}

	// Copy session pointers under the lock to avoid holding it during PublishAndWait (I/O).
	// The snapshot may be stale: removed sessions are handled below, new ones are skipped.
	snapshot := make(map[uint32]*slim.Session, len(s.sessionsByID))
	for id, session := range s.sessionsByID {
		snapshot[id] = session
	}
	s.mutex.RUnlock()

	var closedSessions []uint32
	var errs []error
	for id, session := range snapshot {

		if err := session.PublishAndWait(data, nil, nil); err != nil {
			if strings.Contains(err.Error(), "Session already closed or dropped") {
				logger.Info("Session closed, marking for removal", zap.Uint32("session_id", id))
				closedSessions = append(closedSessions, id)
				continue
			}
			logger.Error("Error sending "+string(s.signalType)+" message",
				zap.Uint32("session_id", id), zap.Error(err))
			errs = append(errs, fmt.Errorf("session %d: %w", id, err))
		}
	}

	return closedSessions, errors.Join(errs...)
}
