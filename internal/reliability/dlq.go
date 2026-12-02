package reliability

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var ErrInvalidDeadLetter = errors.New("reliability: invalid dead-letter record")

type Attempt struct {
	AttemptNo int       `json:"attempt_no"`
	Stage     string    `json:"stage"`
	Outcome   string    `json:"outcome"`
	Code      string    `json:"code,omitempty"`
	Class     string    `json:"class,omitempty"`
	At        time.Time `json:"at"`
}

type DeadLetterRecord struct {
	ID             string
	EventID        string
	FailureClass   string
	FailureCode    string
	FailureMessage string
	AttemptCount   int
	AttemptHistory []Attempt
	CreatedAt      time.Time
}

type DeadLetterStore interface {
	Save(context.Context, DeadLetterRecord) error
}

func (r DeadLetterRecord) Validate() error {
	if r.ID == "" || r.EventID == "" || r.FailureClass == "" || r.FailureCode == "" || r.AttemptCount < 0 {
		return ErrInvalidDeadLetter
	}
	if _, err := json.Marshal(r.AttemptHistory); err != nil {
		return ErrInvalidDeadLetter
	}
	return nil
}
