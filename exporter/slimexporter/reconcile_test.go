// Copyright AGNTCY Contributors (https://github.com/agntcy)
// SPDX-License-Identifier: Apache-2.0

package slimexporter

import (
	"errors"
	"strings"
	"testing"

	slim "github.com/agntcy/slim-bindings-go/v3"
)

type fakeSession struct {
	members   []slim.ParticipantInfo
	listErr   error
	inviteErr map[string]error
	removeErr error
	// the participant stays in the group when the removal fails
	removeFails bool
	calls       []string
}

func (f *fakeSession) ParticipantsList() ([]slim.ParticipantInfo, error) {
	return f.members, f.listErr
}

func (f *fakeSession) InviteAndWait(p *slim.Name) error {
	f.calls = append(f.calls, "invite "+p.String())
	return f.inviteErr[p.String()]
}

func (f *fakeSession) RemoveAndWait(p *slim.Name) error {
	f.calls = append(f.calls, "remove "+p.String())
	if !f.removeFails {
		// the participant is removed even when the call reports an error
		kept := f.members[:0:0]
		for _, m := range f.members {
			if m.Name.String() != p.String() {
				kept = append(kept, m)
			}
		}
		f.members = kept
	}
	return f.removeErr
}

func member(id string, status slim.ParticipantStatus) slim.ParticipantInfo {
	parts := strings.Split(id, "/")
	return slim.ParticipantInfo{Name: slim.NewName(parts[0], parts[1], parts[2]), Status: status}
}

func TestReconcileChannel(t *testing.T) {
	const (
		online  = slim.ParticipantStatusOnline
		offline = slim.ParticipantStatusOffline
	)
	noRoute := func(*slim.Name) error { return nil }

	tests := []struct {
		name         string
		session      *fakeSession
		participants []string
		setRoute     func(*slim.Name) error
		want         []string
	}{
		{
			name: "online member is left alone",
			session: &fakeSession{members: []slim.ParticipantInfo{
				member("org/ns/moderator", online), member("org/ns/a", online)}},
			participants: []string{"org/ns/a"},
			want:         nil,
		},
		{
			name:         "missing participant is invited",
			session:      &fakeSession{members: []slim.ParticipantInfo{member("org/ns/moderator", online)}},
			participants: []string{"org/ns/a"},
			want:         []string{"invite org/ns/a"},
		},
		{
			name:         "offline participant is removed then invited",
			session:      &fakeSession{members: []slim.ParticipantInfo{member("org/ns/a", offline)}},
			participants: []string{"org/ns/a"},
			want:         []string{"remove org/ns/a", "invite org/ns/a"},
		},
		{
			name: "error removing an offline participant does not prevent the invite",
			session: &fakeSession{
				members:   []slim.ParticipantInfo{member("org/ns/a", offline)},
				removeErr: errors.New("message send retries exhausted"),
			},
			participants: []string{"org/ns/a"},
			want:         []string{"remove org/ns/a", "invite org/ns/a"},
		},
		{
			name: "participant that cannot be removed is not invited",
			session: &fakeSession{
				members:     []slim.ParticipantInfo{member("org/ns/a", offline)},
				removeErr:   errors.New("remove failed"),
				removeFails: true,
			},
			participants: []string{"org/ns/a"},
			want:         []string{"remove org/ns/a"},
		},
		{
			name: "failed invite does not stop the other participants",
			session: &fakeSession{
				members:   []slim.ParticipantInfo{member("org/ns/c", online)},
				inviteErr: map[string]error{"org/ns/a": errors.New("unreachable")},
			},
			participants: []string{"org/ns/a", "org/ns/b", "org/ns/c"},
			want:         []string{"invite org/ns/a", "invite org/ns/b"},
		},
		{
			name:         "route failure skips the invite",
			session:      &fakeSession{},
			participants: []string{"org/ns/a"},
			setRoute:     func(*slim.Name) error { return errors.New("no route") },
			want:         nil,
		},
		{
			name:         "list failure does nothing",
			session:      &fakeSession{listErr: errors.New("boom")},
			participants: []string{"org/ns/a"},
			want:         nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRoute := tt.setRoute
			if setRoute == nil {
				setRoute = noRoute
			}
			reconcileChannel(t.Context(), managedChannel{
				session: tt.session,
				config:  ChannelsConfig{ChannelName: "org/ns/chan", Participants: tt.participants},
			}, setRoute)

			if strings.Join(tt.session.calls, ",") != strings.Join(tt.want, ",") {
				t.Errorf("calls = %v, want %v", tt.session.calls, tt.want)
			}
		})
	}
}
