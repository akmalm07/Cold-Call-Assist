package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"cold-call-assist/backend/internal/model"
	"cold-call-assist/backend/internal/telnyx"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type telnyxEvent struct {
	ID      string    `json:"id"`
	Type    string    `json:"event_type"`
	When    time.Time `json:"occurred_at"`
	Payload struct {
		Leg              string            `json:"call_control_id"`
		LegID            string            `json:"call_leg_id"`
		Connection       string            `json:"connection_id"`
		State            string            `json:"state"`
		ClientState      string            `json:"client_state"`
		Direction        string            `json:"direction"`
		To               json.RawMessage   `json:"to"`
		ID               string            `json:"id"`
		RecordingID      string            `json:"recording_id"`
		RecordingURLs    map[string]string `json:"recording_urls"`
		MessagingProfile string            `json:"messaging_profile_id"`
		Headers          []struct {
			Name  string `json:"header_name"`
			Value string `json:"header_value"`
		} `json:"custom_headers"`
		Transcript struct {
			Text  string `json:"transcript"`
			Track string `json:"transcription_track"`
			Final bool   `json:"is_final"`
		} `json:"transcription_data"`
	} `json:"payload"`
}

func (s *Server) telnyxWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxJSONBodySize))
	if err != nil {
		errorResponse(w, 400, "invalid webhook body")
		return
	}
	if !s.phone.Verify(r.Header.Get("telnyx-timestamp"), r.Header.Get("telnyx-signature-ed25519"), body, time.Now()) {
		errorResponse(w, 401, "invalid webhook signature")
		return
	}
	var envelope struct {
		Data telnyxEvent `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Data.ID == "" {
		errorResponse(w, 400, "invalid webhook event")
		return
	}
	event := envelope.Data
	if event.When.IsZero() {
		event.When = time.Now().UTC()
	}
	if err := s.applyTelnyxEvent(s.db.WithContext(r.Context()), event); err != nil {
		slog.Warn("Telnyx event will retry", "type", event.Type, "error", err)
		errorResponse(w, 503, "could not process webhook yet")
		return
	}
	w.WriteHeader(204)
}

func (s *Server) applyTelnyxEvent(db *gorm.DB, event telnyxEvent) error {
	p := event.Payload
	if event.Type == "message.sent" || event.Type == "message.finalized" {
		var recipients []struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(p.To, &recipients) != nil || len(recipients) == 0 || recipients[0].Status == "" || p.ID == "" {
			return nil
		}
		query := db.Model(&model.FollowUp{}).Where("provider_id = ?", p.ID)
		if event.Type == "message.sent" {
			query = query.Where("status IN ?", []string{"sending", "queued"})
		}
		result := query.Update("status", recipients[0].Status)
		if result.Error == nil && result.RowsAffected == 0 && event.Type == "message.finalized" && p.MessagingProfile != "" && p.MessagingProfile == s.phone.MessagingProfile {
			// The delivery can arrive before the send request saves the provider ID.
			return errors.New("message receipt arrived before send confirmation")
		}
		return result.Error
	}
	if !strings.HasPrefix(event.Type, "call.") || (p.Leg == "" && p.LegID == "") {
		return nil
	}
	if event.Type == "call.initiated" && p.Connection == s.phone.BrowserConnection && p.Direction == "outgoing" && p.State == "parked" {
		return s.dialParkedCall(db, event)
	}
	var call model.Call
	err := db.First(&call, "browser_leg = ? OR phone_leg = ? OR phone_leg_id = ?", p.Leg, p.Leg, p.LegID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) && p.Connection == s.phone.VoiceApplication && p.Leg != "" {
		state, _ := base64.StdEncoding.DecodeString(p.ClientState)
		if callIDPattern.Match(state) {
			if err = db.First(&call, "id = ? AND browser_leg IS NOT NULL", string(state)).Error; err == nil {
				legs := map[string]any{"phone_leg": p.Leg}
				if p.LegID != "" {
					legs["phone_leg_id"] = p.LegID
				}
				result := db.Model(&call).Where("phone_leg IS NULL OR phone_leg = ?", p.Leg).Updates(legs)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return nil
				}
				call.PhoneLeg = &p.Leg
			}
		}
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	isPhoneLeg := (call.PhoneLeg != nil && *call.PhoneLeg == p.Leg) || (call.PhoneLegID != nil && *call.PhoneLegID == p.LegID)
	if (call.Status == "ended" || call.Status == "failed") && event.Type == "call.initiated" {
		return s.hangup(db.Statement.Context, call, &p.Leg)
	}
	switch event.Type {
	case "call.bridged":
		return db.Model(&call).Where("status = 'dialing'").Updates(map[string]any{"status": "connected", "connected_at": event.When}).Error
	case "call.hangup":
		if err := s.finishCall(db, call, event.When, ""); err != nil {
			return err
		}
		if call.BrowserLeg != nil && p.Leg == *call.BrowserLeg {
			return s.hangup(db.Statement.Context, call, call.PhoneLeg)
		}
		return s.hangup(db.Statement.Context, call, call.BrowserLeg)
	case "call.transcription":
		if isPhoneLeg {
			return saveTranscript(db, call, event)
		}
	case "call.recording.saved":
		if call.ConsentAt != nil && isPhoneLeg && (p.RecordingID != "" || p.RecordingURLs["mp3"] != "") {
			return db.Model(&call).Updates(map[string]any{"recording_id": p.RecordingID, "recording_url": p.RecordingURLs["mp3"], "has_recording": true}).Error
		}
	case "call.recording.error":
		if isPhoneLeg {
			return db.Model(&call).Update("issue", "Telnyx reported an error saving this recording.").Error
		}
	}
	return nil
}

func (s *Server) dialParkedCall(db *gorm.DB, event telnyxEvent) error {
	p := event.Payload
	var call model.Call
	var id string
	for _, header := range p.Headers {
		if strings.EqualFold(header.Name, "X-Call-Assist-ID") {
			id = header.Value
			break
		}
	}
	var to string
	_ = json.Unmarshal(p.To, &to)
	to, _, _ = strings.Cut(strings.TrimPrefix(to, "sip:"), "@")
	if !callIDPattern.MatchString(id) || !phoneNumber.MatchString(to) {
		return s.hangup(db.Statement.Context, call, &p.Leg)
	}
	err := db.First(&call, "id = ? AND number = ?", id, to).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.hangup(db.Statement.Context, call, &p.Leg)
	}
	if err != nil {
		return err
	}
	if call.BrowserLeg != nil && *call.BrowserLeg == p.Leg && call.PhoneLeg != nil {
		return nil
	}
	result := db.Model(&call).Where("status = 'dialing' AND created_at >= ? AND (browser_leg IS NULL OR browser_leg = ?)", time.Now().Add(-2*time.Minute), p.Leg).Update("browser_leg", p.Leg)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return s.hangup(db.Statement.Context, call, &p.Leg)
	}
	leg, err := s.phone.Dial(db.Statement.Context, call.Number, p.Leg, call.ID)
	if err != nil {
		var rejected *telnyx.APIError
		if errors.As(err, &rejected) && rejected.Status >= 400 && rejected.Status < 500 && rejected.Status != 429 && rejected.Status != 409 {
			if err := s.finishCall(db, call, event.When, "Telnyx refused the outbound call."); err != nil {
				return err
			}
			return s.hangup(db.Statement.Context, call, &p.Leg)
		}
		return err
	}
	legs := map[string]any{"phone_leg": leg.ControlID}
	if leg.ID != "" {
		legs["phone_leg_id"] = leg.ID
	}
	if err := db.Model(&call).Where("phone_leg IS NULL OR phone_leg = ?", leg.ControlID).Updates(legs).Error; err != nil {
		return err
	}
	if err := db.First(&call, "id = ?", call.ID).Error; err != nil {
		return err
	}
	if call.Status == "ended" || call.Status == "failed" {
		return s.hangup(db.Statement.Context, call, &leg.ControlID)
	}
	return nil
}

func saveTranscript(db *gorm.DB, call model.Call, event telnyxEvent) error {
	p := event.Payload.Transcript
	text := strings.TrimSpace(p.Text)
	if !p.Final || text == "" {
		return nil
	}
	speaker := "Unknown"
	switch p.Track {
	case "inbound":
		speaker = "Prospect"
	case "outbound":
		speaker = "You"
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&call, "id = ?", call.ID).Error; err != nil {
			return err
		}
		if call.ConsentAt == nil || event.When.Before(*call.ConsentAt) || (call.CaptureEndAt != nil && event.When.After(*call.CaptureEndAt)) {
			return nil
		}
		segment := model.TranscriptSegment{ID: event.ID, CallID: call.ID, Speaker: speaker, Text: text, HeardAt: event.When}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&segment)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		updates := map[string]any{"assist_after": time.Now().Add(1200 * time.Millisecond)}
		if speaker != "You" {
			var latest model.TranscriptSegment
			if err := tx.Where("call_id = ? AND speaker <> ?", call.ID, "You").Order("heard_at DESC,id DESC").First(&latest).Error; err != nil {
				return err
			}
			updates["recap"] = latest.Text
			if call.Status == "connected" {
				updates["suggestion"], updates["suggestion_by"], updates["suggestion_id"] = liveSuggestion(latest.Text), "playbook", latest.ID
			}
		}
		return tx.Model(&call).Updates(updates).Error
	})
}

func opener(name string) string {
	first, _, _ := strings.Cut(name, " ")
	if first == "" {
		return "Hi there, did I catch you with 30 seconds? I’d like to see if this is relevant for your team."
	}
	return "Hi " + first + ", did I catch you with 30 seconds? I’d like to see if this is relevant for your team."
}

func liveSuggestion(utterance string) string {
	words := strings.ToLower(utterance)
	switch {
	case mentions(words, "do not call", "don't call", "not interested", "remove me", "stop calling"):
		return "Understood. Thank you for your time."
	case mentions(words, "busy", "bad time", "call back", "call me later", "in a meeting"):
		return "Of course. Is there a better time to call, or would you prefer I leave it here?"
	case mentions(words, "send", "email", "information", "details"):
		return "Happy to. What would be most useful for me to include?"
	case mentions(words, "budget", "expensive", "price", "cost"):
		return "That makes sense. What would make this worth evaluating for your team?"
	case mentions(words, "already", "current", "using", "existing"):
		return "What’s working well with your current setup, and where does it still slow you down?"
	default:
		return "Could you tell me a little more about that? I’d like to understand what matters most to your team."
	}
}

func mentions(text string, phrases ...string) bool {
	for _, phrase := range phrases {
		if strings.Contains(text, phrase) {
			return true
		}
	}
	return false
}
