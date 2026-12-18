// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package slimcommon

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	slim "github.com/agntcy/slim-bindings-go/v3"
	"github.com/agntcy/slim-otel/slimconfig"
)

// TestNewSessionsList tests creating a new SessionsList
func TestNewSessionsList(t *testing.T) {
	ss := NewSessionsList(slimconfig.SignalTraces)

	assert.NotNil(t, ss)
	assert.Equal(t, slimconfig.SignalTraces, ss.signalType)
	assert.NotNil(t, ss.sessionsByID)
	assert.NotNil(t, ss.sessionsByName)
	assert.Equal(t, 0, len(ss.sessionsByID))
	assert.Equal(t, 0, len(ss.sessionsByName))
}

// TestSessionsList_GetSessionByID tests getting sessions by ID
func TestSessionsList_GetSessionByID(t *testing.T) {
	t.Run("get non-existing session", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalTraces)

		_, err := ss.GetSessionByID(t.Context(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "session with id 1 not found")
	})

	t.Run("get from nil sessions map", func(t *testing.T) {
		ss := &SessionsList{
			signalType:   slimconfig.SignalTraces,
			sessionsByID: nil,
		}

		_, err := ss.GetSessionByID(t.Context(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sessions map is nil")
	})
}

// TestSessionsList_GetSessionByName tests getting sessions by name
func TestSessionsList_GetSessionByName(t *testing.T) {
	t.Run("get non-existing session", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalMetrics)

		_, err := ss.GetSessionByName(t.Context(), "test-session")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "session with name test-session not found")
	})

	t.Run("get from nil sessions map", func(t *testing.T) {
		ss := &SessionsList{
			signalType:     slimconfig.SignalMetrics,
			sessionsByName: nil,
		}

		_, err := ss.GetSessionByName(t.Context(), "test-session")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sessions map is nil")
	})
}

// TestSessionsList_RemoveSessionByID tests removing sessions by ID
func TestSessionsList_RemoveSessionByID(t *testing.T) {
	t.Run("remove non-existing session", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalLogs)

		_, err := ss.RemoveSessionByID(t.Context(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "session with id 1 not found")
	})

	t.Run("remove from nil sessions map", func(t *testing.T) {
		ss := &SessionsList{
			signalType:   slimconfig.SignalLogs,
			sessionsByID: nil,
		}

		_, err := ss.RemoveSessionByID(t.Context(), 1)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sessions map is nil")
	})
}

// TestSessionsList_RemoveSessionByName tests removing sessions by name
func TestSessionsList_RemoveSessionByName(t *testing.T) {
	t.Run("remove non-existing session", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalTraces)

		_, err := ss.RemoveSessionByName(t.Context(), "test-session")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "session with name test-session not found")
	})

	t.Run("remove from nil sessions map", func(t *testing.T) {
		ss := &SessionsList{
			signalType:     slimconfig.SignalTraces,
			sessionsByName: nil,
		}

		_, err := ss.RemoveSessionByName(t.Context(), "test-session")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sessions map is nil")
	})
}

// TestSessionsList_ListSessionNames tests listing session names
func TestSessionsList_ListSessionNames(t *testing.T) {
	t.Run("list from empty sessions", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalMetrics)

		names := ss.ListSessionNames(t.Context())
		assert.Equal(t, 0, len(names))
	})

	t.Run("list from nil sessions map", func(t *testing.T) {
		ss := &SessionsList{
			signalType:   slimconfig.SignalMetrics,
			sessionsByID: nil,
		}

		names := ss.ListSessionNames(t.Context())
		assert.Equal(t, 0, len(names))
	})
}

// TestSessionsList_DeleteAll tests removing all sessions
func TestSessionsList_DeleteAll(t *testing.T) {
	t.Run("delete all with nil app does not delete sessions", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalTraces)

		ss.DeleteAll(t.Context(), nil)

		// When app is nil, the method returns early without deleting sessions
		assert.NotNil(t, ss.sessionsByID)
		assert.NotNil(t, ss.sessionsByName)
	})

	t.Run("delete all with nil sessions map", func(t *testing.T) {
		ss := &SessionsList{
			signalType:   slimconfig.SignalMetrics,
			sessionsByID: nil,
		}

		// Should not panic
		ss.DeleteAll(t.Context(), nil)
	})
}

// TestSessionsList_PublishToAll tests publishing data to all sessions
func TestSessionsList_PublishToAll(t *testing.T) {
	t.Run("publish to all sessions with empty map", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalLogs)

		data := []byte("test data")
		closedSessions, err := ss.PublishToAll(t.Context(), data)
		require.NoError(t, err)
		assert.Equal(t, 0, len(closedSessions))
	})

	t.Run("publish with nil data", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalTraces)

		closedSessions, err := ss.PublishToAll(t.Context(), nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing data")
		assert.Nil(t, closedSessions)
	})

	t.Run("publish with nil sessions map", func(t *testing.T) {
		ss := &SessionsList{
			signalType:   slimconfig.SignalMetrics,
			sessionsByID: nil,
		}

		data := []byte("test data")
		closedSessions, err := ss.PublishToAll(t.Context(), data)

		require.NoError(t, err)
		assert.Nil(t, closedSessions)
	})
}

// TestSessionsList_ConcurrentAccess tests concurrent access to SessionsList
func TestSessionsList_ConcurrentAccess(t *testing.T) {
	t.Run("concurrent operations", func(_ *testing.T) {
		ss := NewSessionsList(slimconfig.SignalTraces)
		var wg sync.WaitGroup

		// Concurrent RemoveSessionByID operations
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func(id uint32) {
				defer wg.Done()
				_, _ = ss.RemoveSessionByID(t.Context(), id)
			}(uint32(i)) // #nosec G115
		}

		// Concurrent RemoveSessionByName operations
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func(name string) {
				defer wg.Done()
				_, _ = ss.RemoveSessionByName(t.Context(), name)
			}("session-" + string(rune(i)))
		}

		// Concurrent PublishToAll
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				data := []byte("test data")
				_, _ = ss.PublishToAll(t.Context(), data)
			}()
		}

		// Concurrent ListSessionNames
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = ss.ListSessionNames(t.Context())
			}()
		}

		wg.Wait()
	})

	t.Run("concurrent DeleteAll with nil app", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalMetrics)
		var wg sync.WaitGroup

		// Test that concurrent calls don't cause race conditions or panics
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ss.DeleteAll(t.Context(), nil)
			}()
		}

		wg.Wait()

		// When app is nil, sessions should remain unchanged
		assert.NotNil(t, ss.sessionsByID)
	})

	t.Run("concurrent GetSessionById operations", func(_ *testing.T) {
		ss := NewSessionsList(slimconfig.SignalLogs)
		var wg sync.WaitGroup

		// Concurrent GetSessionById operations
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(id uint32) {
				defer wg.Done()
				_, _ = ss.GetSessionByID(t.Context(), id)
			}(uint32(i)) // #nosec G115
		}

		wg.Wait()
	})

	t.Run("concurrent GetSessionByName operations", func(_ *testing.T) {
		ss := NewSessionsList(slimconfig.SignalTraces)
		var wg sync.WaitGroup

		// Concurrent GetSessionByName operations
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(name string) {
				defer wg.Done()
				_, _ = ss.GetSessionByName(t.Context(), name)
			}("session-" + string(rune(i)))
		}

		wg.Wait()
	})
}

// TestSessionsList_AddOrReplaceLocked tests replacing a stale session that has
// the same name as a newly received one (peer died and re-created the channel).
// Sessions are opaque pointers here: the map logic never dereferences them.
func TestSessionsList_AddOrReplaceLocked(t *testing.T) {
	const name = "agntcy/host/channel-logs"

	t.Run("no existing session", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalLogs)
		sess := &slim.Session{}

		stale, err := ss.addOrReplaceLocked(1, name, sess)
		require.NoError(t, err)
		assert.Nil(t, stale)
		assert.Same(t, sess, ss.sessionsByID[1])
		assert.Same(t, sess, ss.sessionsByName[name])
	})

	t.Run("same name replaces stale session", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalLogs)
		old, fresh := &slim.Session{}, &slim.Session{}

		require.NoError(t, ss.addLocked(1, name, old))

		// plain add is still rejected
		require.ErrorContains(t, ss.addLocked(2, name, fresh), "already exists")

		stale, err := ss.addOrReplaceLocked(2, name, fresh)
		require.NoError(t, err)
		assert.Same(t, old, stale)

		assert.NotContains(t, ss.sessionsByID, uint32(1))
		assert.NotContains(t, ss.idToName, uint32(1))
		assert.Same(t, fresh, ss.sessionsByID[2])
		assert.Same(t, fresh, ss.sessionsByName[name])
		assert.Equal(t, name, ss.idToName[2])
		assert.Len(t, ss.sessionsByID, 1)
	})

	t.Run("stale cleanup by old id does not remove new session", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalLogs)
		old, fresh := &slim.Session{}, &slim.Session{}
		require.NoError(t, ss.addLocked(1, name, old))
		_, err := ss.addOrReplaceLocked(2, name, fresh)
		require.NoError(t, err)

		_, err = ss.RemoveSessionByID(t.Context(), 1)
		require.Error(t, err)
		assert.Same(t, fresh, ss.sessionsByName[name])
	})

	t.Run("other sessions are untouched", func(t *testing.T) {
		ss := NewSessionsList(slimconfig.SignalLogs)
		other, old, fresh := &slim.Session{}, &slim.Session{}, &slim.Session{}
		require.NoError(t, ss.addLocked(1, "other", other))
		require.NoError(t, ss.addLocked(2, name, old))

		_, err := ss.addOrReplaceLocked(3, name, fresh)
		require.NoError(t, err)
		assert.Same(t, other, ss.sessionsByName["other"])
		assert.Len(t, ss.sessionsByID, 2)
	})

	t.Run("after DeleteAll nil maps", func(t *testing.T) {
		ss := &SessionsList{signalType: slimconfig.SignalLogs}
		fresh := &slim.Session{}

		stale, err := ss.addOrReplaceLocked(1, name, fresh)
		require.NoError(t, err)
		assert.Nil(t, stale)
		assert.Same(t, fresh, ss.sessionsByID[1])
	})
}
