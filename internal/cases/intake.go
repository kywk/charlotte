package cases

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Intake struct {
	Description   string   `json:"description,omitempty"`
	SystemID      string   `json:"systemId,omitempty"`
	Clues         Clues    `json:"clues,omitzero"`
	Priority      string   `json:"priority,omitempty"`
	Contact       string   `json:"contact,omitempty"`
	AttachmentIDs []string `json:"attachmentIds,omitempty"`
	DraftID       string   `json:"draftId,omitempty"`
	ExternalRef   string   `json:"externalRef,omitempty"`
}

type Clues struct {
	TraceID      string `json:"traceId,omitempty"`
	TracePrefix  string `json:"tracePrefix,omitempty"`
	ErrorCode    string `json:"errorCode,omitempty"`
	CallerAnswer string `json:"callerAnswer,omitempty"`
	Message      string `json:"message,omitempty"`
	OccurredAt   string `json:"occurredAt,omitempty"`
	OriginalTime string `json:"originalTime,omitempty"`
	TimeZone     string `json:"timeZone,omitempty"`
	Screen       string `json:"screen,omitempty"`
	Reference    string `json:"reference,omitempty"`
	Service      string `json:"service,omitempty"`
}

type IntakeText struct {
	Text string `json:"text"`
}

// Value fields otherwise lose the distinction between omitted and explicitly empty.
func decodeIntakeObject(data []byte, dst any) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("expected object")
	}
	for _, raw := range fields {
		if string(raw) == "null" || string(raw) == `""` {
			return errors.New("empty intake field")
		}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func (in *Intake) UnmarshalJSON(data []byte) error {
	type plain Intake
	return decodeIntakeObject(data, (*plain)(in))
}
func (c *Clues) UnmarshalJSON(data []byte) error {
	type plain Clues
	return decodeIntakeObject(data, (*plain)(c))
}

var intakeID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

func validateIntake(in Intake, create bool) error {
	c := in.Clues
	if c.TraceID != "" && !strings.HasPrefix(c.TraceID, c.TracePrefix) {
		return fail(422, "conflicting_trace")
	}
	if create && in.Description == "" && c == (Clues{}) {
		return fail(422, "invalid_intake")
	}
	for _, v := range []string{in.Description, in.Contact, in.ExternalRef, c.TraceID, c.ErrorCode, c.Message, c.CallerAnswer, c.OriginalTime, c.TimeZone, c.Screen, c.Reference, c.Service} {
		if v != "" && strings.TrimSpace(v) == "" {
			return fail(422, "invalid_intake")
		}
	}
	for _, id := range []string{in.SystemID, in.DraftID} {
		if id != "" && !intakeID.MatchString(id) {
			return fail(400, "invalid_id")
		}
	}
	for _, id := range in.AttachmentIDs {
		if !intakeID.MatchString(id) {
			return fail(400, "invalid_id")
		}
	}
	switch in.Priority {
	case "", "P1", "P2", "P3", "P4":
	default:
		return fail(400, "invalid_priority")
	}
	if p := c.TracePrefix; p != "" {
		n := utf8.RuneCountInString(p)
		if (n != 6 && n != 8) || strings.IndexFunc(p, unicode.IsSpace) >= 0 {
			return fail(422, "invalid_clues")
		}
	}
	if c.OccurredAt != "" {
		if _, err := time.Parse(time.RFC3339, c.OccurredAt); err != nil {
			return fail(422, "invalid_clues")
		}
	}
	return nil
}

var (
	intakeTrace = regexp.MustCompile(`(?i)(?:\btrace(?:[ _-]?id|[ _-]?prefix)?\b|追蹤碼)[\s:=：]+([a-z0-9][a-z0-9_.-]*)`)
	intakeCode  = regexp.MustCompile(`(?i)(?:\berror[ _-]?code\b|錯誤碼)[\s:=：]+([a-z0-9][a-z0-9_-]*)|\b(?:err(?:or)?|e)[_-]?[0-9]+\b`)
	intakeTime  = regexp.MustCompile(`\b(?:[0-9]{4}-[0-9]{2}-[0-9]{2}[T ])?(?:[01][0-9]|2[0-3]):[0-5][0-9](?::[0-5][0-9](?:\.[0-9]+)?)?(Z|[+-][0-9]{2}:[0-9]{2})?\b`)
)

func parseIntake(text string) Clues {
	c := Clues{Message: text}
	if m := intakeTrace.FindStringSubmatch(text); m != nil {
		id := strings.TrimRight(m[1], ".")
		if len(id) == 6 || len(id) == 8 {
			c.TracePrefix = id
		} else {
			c.TraceID = id
		}
	}
	if m := intakeCode.FindStringSubmatch(text); m != nil {
		c.ErrorCode = m[1]
		if c.ErrorCode == "" {
			c.ErrorCode = m[0]
		}
	}
	if m := intakeTime.FindStringSubmatch(text); m != nil {
		c.OriginalTime = m[0]
		c.TimeZone = m[1]
		if c.TimeZone == "Z" {
			c.TimeZone = "UTC"
		}
		// A clock reading alone cannot establish an instant.
		if t, err := time.Parse(time.RFC3339, strings.Replace(m[0], " ", "T", 1)); err == nil {
			c.OccurredAt = t.UTC().Format(time.RFC3339Nano)
		}
	}
	return c
}

func parseIntakeRequest(q *request) (result, error) {
	var in IntakeText
	if err := q.decode(&in); err != nil {
		return result{}, err
	}
	if strings.TrimSpace(in.Text) == "" || utf8.RuneCountInString(in.Text) > 8192 {
		return result{}, fail(400, "invalid_text")
	}
	return result{status: 200, data: parseIntake(in.Text)}, nil
}
