package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const maximum int64 = 120 * 60 * 1000
const minute int64 = 60000

var validID = regexp.MustCompile("^[a-f0-9]{32}$")

type Session struct {
	ID     string `json:"id"`
	Start  int64  `json:"start"`
	End    int64  `json:"end"`
	Source string `json:"source"`
}
type State struct {
	Version  int     `json:"version"`
	Device   string  `json:"device"`
	Revision int64   `json:"revision"`
	Barrier  int64   `json:"barrier"`
	Session  Session `json:"session"`
}
type Command struct {
	Protocol  string `json:"protocol"`
	Platform  string `json:"platform"`
	Device    string `json:"device"`
	Revision  int64  `json:"revision"`
	Action    string `json:"action"`
	SessionID string `json:"sessionId"`
	Issued    int64  `json:"issued"`
	DeliverBy int64  `json:"deliverBy"`
	End       int64  `json:"end,omitempty"`
}
type Status struct {
	Available bool   `json:"available"`
	Active    bool   `json:"active"`
	ID        string `json:"id,omitempty"`
	Start     int64  `json:"start,omitempty"`
	End       int64  `json:"end,omitempty"`
	Device    string `json:"device,omitempty"`
	Revision  int64  `json:"revision,omitempty"`
}

func identifier() (string, error) {
	var raw [16]byte
	_, err := rand.Read(raw[:])
	return hex.EncodeToString(raw[:]), err
}
func nowMs() int64 { return time.Now().UnixMilli() }
func (s Session) active(now int64) bool {
	return validID.MatchString(s.ID) && (s.Source == "local" || s.Source == "mock") &&
		s.Start > 0 && s.Start <= now && s.End > s.Start && s.End-s.Start <= maximum && now < s.End
}
func strict(data []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}
func smallFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 8193))
	if len(b) > 8192 {
		return nil, errors.New("record too large")
	}
	return b, err
}
func readState(dir string) (State, error) {
	var s State
	b, err := smallFile(filepath.Join(dir, "state.json"))
	if err != nil {
		return s, err
	}
	if err = strict(b, &s); err != nil {
		return State{}, err
	}
	if s.Version != 1 || !validID.MatchString(s.Device) || s.Revision < 0 || s.Barrier < 0 {
		return State{}, errors.New("invalid state")
	}
	return s, nil
}
func status(dir string, now int64) Status {
	s, err := readState(dir)
	if errors.Is(err, os.ErrNotExist) {
		return Status{Available: true}
	}
	if err != nil {
		return Status{}
	}
	r := Status{Available: true, Device: s.Device, Revision: s.Revision}
	if s.Session.active(now) {
		r.Active = true
		r.ID = s.Session.ID
		r.Start = s.Session.Start
		r.End = s.Session.End
	}
	return r
}
func save(dir string, s State) error {
	f, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, "state.json"))
}

// The file lock covers the entire read / validate / replace transaction.
func change(dir string, action func(*State, int64) error) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "state.lock"), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = lock(f); err != nil {
		return err
	}
	s, err := readState(dir)
	if errors.Is(err, os.ErrNotExist) {
		id, e := identifier()
		if e != nil {
			return e
		}
		s = State{Version: 1, Device: id}
	} else if err != nil {
		return fmt.Errorf("state unreadable; see recovery in START-HERE.md: %w", err)
	}
	if err = action(&s, nowMs()); err != nil {
		return err
	}
	return save(dir, s)
}
func local(s *State, minutes int64, now int64) error {
	if minutes < 0 || minutes > 120 {
		return errors.New("duration must be 1 to 120 minutes")
	}
	s.Barrier = now
	s.Session = Session{}
	if minutes == 0 {
		return nil
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	s.Session = Session{id, now, now + minutes*minute, "local"}
	return nil
}
func apply(s *State, c Command, now int64) error {
	if c.Protocol != "focusrelay.mock.v1" || c.Platform != "windows" || c.Device != s.Device {
		return errors.New("wrong protocol, platform or device")
	}
	if c.Revision <= s.Revision || c.Issued <= s.Barrier || c.Issued > now || c.Issued <= 0 || c.DeliverBy <= now || c.DeliverBy <= c.Issued || c.DeliverBy-c.Issued > minute {
		return errors.New("stale, replayed or future command")
	}
	if !validID.MatchString(c.SessionID) {
		return errors.New("invalid session ID")
	}
	switch c.Action {
	case "start":
		if s.Session.active(now) {
			return errors.New("a session is already active")
		}
		candidate := Session{c.SessionID, c.Issued, c.End, "mock"}
		if !candidate.active(now) {
			return errors.New("invalid or expired deadline")
		}
		s.Session = candidate
	case "stop":
		if c.End != 0 || !s.Session.active(now) || s.Session.Source != "mock" || s.Session.ID != c.SessionID {
			return errors.New("no matching active mock session")
		}
		s.Session = Session{}
	default:
		return errors.New("unsupported action")
	}
	s.Revision = c.Revision
	return nil
}
