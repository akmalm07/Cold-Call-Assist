package httpapi

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"cold-call-assist/backend/internal/model"
	"cold-call-assist/backend/internal/store"
	gormstore "cold-call-assist/backend/internal/store/gorm"
	"cold-call-assist/backend/internal/telnyx"
	"cold-call-assist/backend/internal/user"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var phoneNumber = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
var callIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type workspace struct {
	User user.User
	ID   string
}

func (s *Server) workspace(w http.ResponseWriter, r *http.Request) (workspace, bool) {
	id, ok := s.sessions.UserID(r)
	if !ok {
		errorResponse(w, 401, "sign in to continue")
		return workspace{}, false
	}
	u, err := s.users.FindByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		errorResponse(w, 401, "sign in to continue")
		return workspace{}, false
	}
	if err != nil {
		internalError(w, err)
		return workspace{}, false
	}
	org, err := gormstore.Workspace(s.db.WithContext(r.Context()), u)
	if err != nil {
		internalError(w, err)
		return workspace{}, false
	}
	w.Header().Set("Cache-Control", "no-store")
	return workspace{User: u, ID: org}, true
}

func internalError(w http.ResponseWriter, err error) {
	slog.Error("workspace request failed", "error", err)
	errorResponse(w, 500, "could not complete the workspace request")
}

func (s *Server) allowed(ws workspace) bool { return s.phoneUsers[ws.User.Email] }

func (s *Server) callingStatus(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.workspace(w, r)
	if !ok {
		return
	}
	allowed := s.allowed(ws)
	var number string
	if allowed {
		number = s.phone.Number
	}
	respondJSON(w, 200, map[string]any{"voice": allowed && s.phone.VoiceReady(), "sms": allowed && s.phone.SMSReady(), "number": number, "ai": allowed && s.phone.AssistModel != ""})
}

func (s *Server) listCalls(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.workspace(w, r)
	if !ok {
		return
	}
	calls := []model.Call{}
	if err := s.db.WithContext(r.Context()).Where("organization_id = ?", ws.ID).Order("created_at DESC").Limit(100).Find(&calls).Error; err != nil {
		internalError(w, err)
		return
	}
	respondJSON(w, 200, calls)
}

func (s *Server) createCall(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.workspace(w, r)
	if !ok {
		return
	}
	if !s.allowed(ws) || !s.phone.VoiceReady() {
		errorResponse(w, 503, "live calling is unavailable for this account")
		return
	}
	var input struct{ Name, Number, Objective string }
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Name, input.Number, input.Objective = strings.TrimSpace(input.Name), strings.TrimSpace(input.Number), strings.TrimSpace(input.Objective)
	if !phoneNumber.MatchString(input.Number) || len(input.Name) > 120 || len(input.Objective) > 1200 {
		errorResponse(w, 400, "enter an international number like +14155550123 and check the field lengths")
		return
	}
	var entropy [24]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		internalError(w, err)
		return
	}
	call := model.Call{ID: telnyx.CommandID(string(entropy[:]), "call"), OrganizationID: ws.ID, AgentID: ws.User.ID, Name: input.Name, Number: input.Number, Objective: input.Objective, Status: "dialing", Capture: "off", Suggestion: opener(input.Name), SuggestionBy: "playbook"}
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var org model.Organization
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&org, "id = ?", ws.ID).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Call{}).Where("organization_id = ? AND status = 'dialing' AND created_at < ? AND browser_leg IS NULL", ws.ID, time.Now().Add(-2*time.Minute)).Updates(map[string]any{"status": "failed", "ended_at": time.Now(), "issue": "Browser did not connect."}).Error; err != nil {
			return err
		}
		var active int64
		if err := tx.Model(&model.Call{}).Where("organization_id = ? AND status IN ?", ws.ID, []string{"dialing", "connected"}).Count(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return errActiveCall
		}
		return tx.Create(&call).Error
	})
	if errors.Is(err, errActiveCall) {
		errorResponse(w, 409, "end your active call before starting another")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	token, err := s.phone.Token(r.Context())
	if err != nil {
		_ = s.db.WithContext(context.WithoutCancel(r.Context())).Model(&call).Updates(map[string]any{"status": "failed", "ended_at": time.Now(), "issue": "Telnyx could not authorize the browser."}).Error
		errorResponse(w, 502, "Telnyx could not authorize the browser")
		return
	}
	respondJSON(w, 201, map[string]any{"call": call, "token": token, "from": s.phone.Number})
}

var errActiveCall = errors.New("active call exists")

func (s *Server) ownedCall(w http.ResponseWriter, r *http.Request) (model.Call, bool) {
	ws, ok := s.workspace(w, r)
	if !ok {
		return model.Call{}, false
	}
	var call model.Call
	err := s.db.WithContext(r.Context()).First(&call, "id = ? AND organization_id = ?", r.PathValue("id"), ws.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		errorResponse(w, 404, "call not found")
		return call, false
	}
	if err != nil {
		internalError(w, err)
		return call, false
	}
	return call, true
}

func (s *Server) getCall(w http.ResponseWriter, r *http.Request) {
	call, ok := s.ownedCall(w, r)
	if !ok {
		return
	}
	db := s.db.WithContext(r.Context())
	segments := []model.TranscriptSegment{}
	if err := db.Where("call_id = ?", call.ID).Order("heard_at, id").Find(&segments).Error; err != nil {
		internalError(w, err)
		return
	}
	messages := []model.FollowUp{}
	if err := db.Where("call_id = ?", call.ID).Order("created_at DESC").Find(&messages).Error; err != nil {
		internalError(w, err)
		return
	}
	respondJSON(w, 200, map[string]any{"call": call, "transcript": segments, "messages": messages})
}

func (s *Server) reviewCall(w http.ResponseWriter, r *http.Request) {
	call, ok := s.ownedCall(w, r)
	if !ok {
		return
	}
	var input struct{ Outcome, Notes string }
	if !decodeJSON(w, r, &input) {
		return
	}
	switch input.Outcome {
	case "", "Qualified", "Callback", "Not interested", "No answer", "Voicemail", "Other":
	default:
		errorResponse(w, 400, "select an available outcome")
		return
	}
	if len(input.Notes) > 12000 {
		errorResponse(w, 400, "keep your notes under 12,000 bytes")
		return
	}
	if err := s.db.WithContext(r.Context()).Model(&call).Updates(map[string]any{"outcome": input.Outcome, "notes": strings.TrimSpace(input.Notes)}).Error; err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *Server) captureCall(w http.ResponseWriter, r *http.Request) {
	call, ok := s.ownedCall(w, r)
	if !ok {
		return
	}
	var input struct{ Enabled, Confirmed bool }
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Enabled && !input.Confirmed {
		errorResponse(w, 400, "confirm permission to record and transcribe")
		return
	}
	var conflict bool
	var providerError error
	db := s.db.WithContext(r.Context())
	if input.Enabled {
		result := db.Model(&call).Where("status = 'connected' AND capture = 'off' AND phone_leg IS NOT NULL").Updates(map[string]any{"capture": "starting", "consent_at": time.Now().UTC()})
		if result.Error != nil {
			internalError(w, result.Error)
			return
		}
		if result.RowsAffected == 0 {
			errorResponse(w, 409, "recording can only start once on a connected call")
			return
		}
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&call, "id = ? AND organization_id = ?", call.ID, call.OrganizationID).Error; err != nil {
			return err
		}
		if call.PhoneLeg == nil || call.Status != "connected" || (input.Enabled && call.Capture != "starting") || (!input.Enabled && (call.Capture == "off" || call.Capture == "stopped")) {
			conflict = true
			return nil
		}
		updates := map[string]any{"capture": "stopped"}
		if input.Enabled {
			providerError = s.startCapture(r.Context(), call)
			if providerError == nil {
				updates["capture"] = "recording"
			}
		} else {
			updates["capture_end_at"] = time.Now().UTC()
			providerError = s.stopCapture(r.Context(), call)
		}
		if providerError != nil {
			updates["capture"] = "error"
			updates["issue"] = "Telnyx could not complete the recording change. Stop capture or end the call."
		} else {
			updates["issue"] = ""
		}
		return tx.Model(&call).Updates(updates).Error
	})
	if err != nil {
		internalError(w, err)
		return
	}
	if conflict {
		errorResponse(w, 409, "recording is unavailable at this stage of the call")
		return
	}
	if providerError != nil {
		errorResponse(w, 502, "Telnyx could not complete the recording change")
		return
	}
	w.WriteHeader(204)
}

func (s *Server) startCapture(ctx context.Context, call model.Call) error {
	recordErr := s.phone.Action(ctx, *call.PhoneLeg, telnyx.CommandID(call.ID, "record_start"), "record_start", map[string]any{"format": "mp3", "channels": "dual", "recording_track": "both"})
	if recordErr != nil {
		return recordErr
	}
	return s.phone.Action(ctx, *call.PhoneLeg, telnyx.CommandID(call.ID, "transcription_start"), "transcription_start", map[string]any{
		"transcription_engine": "Deepgram", "transcription_tracks": "both",
		"transcription_engine_config": map[string]any{"transcription_engine": "Deepgram", "language": "en", "interim_results": false, "transcription_model": "deepgram/nova-3"},
	})
}

func (s *Server) stopCapture(ctx context.Context, call model.Call) error {
	recordErr := s.phone.Action(ctx, *call.PhoneLeg, telnyx.CommandID(call.ID, "record_stop"), "record_stop", nil)
	transcriptErr := s.phone.Action(ctx, *call.PhoneLeg, telnyx.CommandID(call.ID, "transcription_stop"), "transcription_stop", nil)
	return errors.Join(recordErr, transcriptErr)
}

func (s *Server) endCall(w http.ResponseWriter, r *http.Request) {
	call, ok := s.ownedCall(w, r)
	if !ok {
		return
	}
	if err := s.finishCall(s.db.WithContext(r.Context()), call, time.Now().UTC(), ""); err != nil {
		internalError(w, err)
		return
	}
	if err := s.hangup(r.Context(), call, call.BrowserLeg, call.PhoneLeg); err != nil {
		errorResponse(w, 502, "Telnyx did not confirm hangup. Retry ending the call.")
		return
	}
	w.WriteHeader(204)
}

func (s *Server) finishCall(db *gorm.DB, call model.Call, when time.Time, issue string) error {
	changes := map[string]any{"status": "ended", "ended_at": when, "capture": gorm.Expr("CASE WHEN consent_at IS NULL THEN 'off' ELSE 'stopped' END"), "assist_after": time.Now().Add(2 * time.Second)}
	if issue != "" {
		changes["status"], changes["issue"] = "failed", issue
	}
	return db.Model(&call).Where("status IN ?", []string{"dialing", "connected"}).Updates(changes).Error
}

func (s *Server) hangup(ctx context.Context, call model.Call, legs ...*string) error {
	var failure error
	for _, leg := range legs {
		if leg == nil {
			continue
		}
		err := s.phone.Action(ctx, *leg, telnyx.CommandID(call.ID, *leg+":hangup"), "hangup", nil)
		var status *telnyx.APIError
		if err != nil && !(errors.As(err, &status) && (status.Status == 404 || status.Status == 422)) {
			failure = errors.Join(failure, err)
		}
	}
	return failure
}

func (s *Server) followUp(w http.ResponseWriter, r *http.Request) {
	call, ok := s.ownedCall(w, r)
	if !ok {
		return
	}
	u, err := s.users.FindByID(r.Context(), call.AgentID)
	if err != nil {
		internalError(w, err)
		return
	}
	if !s.phoneUsers[u.Email] || !s.phone.SMSReady() {
		errorResponse(w, 503, "Telnyx messaging is unavailable for this account")
		return
	}
	var input struct {
		ID, Text  string
		Confirmed bool
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Text = strings.TrimSpace(input.Text)
	if !input.Confirmed || !callIDPattern.MatchString(input.ID) || input.Text == "" || len(input.Text) > 1600 {
		errorResponse(w, 400, "enter a message and confirm permission to text this contact")
		return
	}
	if call.Status != "ended" {
		errorResponse(w, 409, "finish the call before sending a follow-up")
		return
	}
	db := s.db.WithContext(context.WithoutCancel(r.Context()))
	msg := model.FollowUp{ID: input.ID, CallID: call.ID, Text: input.Text, Status: "sending"}
	result := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&msg)
	if result.Error != nil {
		internalError(w, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		if err := db.First(&msg, "id = ? AND call_id = ?", input.ID, call.ID).Error; err != nil {
			errorResponse(w, 409, "message ID has already been used")
			return
		}
		respondJSON(w, 200, msg)
		return
	}
	response, err := s.phone.Send(db.Statement.Context, msg.ID, call.Number, input.Text)
	if err != nil {
		status := "unknown"
		var apiError *telnyx.APIError
		if errors.As(err, &apiError) && apiError.Status < 500 {
			status = "failed"
		}
		if saveErr := db.Model(&msg).Update("status", status).Error; saveErr != nil {
			internalError(w, saveErr)
			return
		}
		errorResponse(w, 502, "Telnyx did not confirm the message. Check its status before retrying.")
		return
	}
	status := "queued"
	if len(response.To) > 0 && response.To[0].Status != "" {
		status = response.To[0].Status
	}
	if err := db.Model(&msg).Updates(map[string]any{"provider_id": response.ID, "status": status}).Error; err != nil {
		internalError(w, err)
		return
	}
	respondJSON(w, 201, msg)
}

func (s *Server) recording(w http.ResponseWriter, r *http.Request) {
	call, ok := s.ownedCall(w, r)
	if !ok {
		return
	}
	if !call.HasRecording {
		errorResponse(w, 404, "recording is not available")
		return
	}
	link := call.RecordingURL
	if call.RecordingID != "" {
		if fresh, err := s.phone.Recording(r.Context(), call.RecordingID); err == nil && fresh != "" {
			link = fresh
		}
	} else if call.PhoneLegID != nil {
		if id, fresh, err := s.phone.RecordingForLeg(r.Context(), *call.PhoneLegID); err == nil && fresh != "" {
			link = fresh
			if id != "" {
				_ = s.db.WithContext(r.Context()).Model(&call).Update("recording_id", id).Error
			}
		}
	}
	parsed, err := url.Parse(link)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		errorResponse(w, 502, "the recording link is unavailable")
		return
	}
	http.Redirect(w, r, parsed.String(), http.StatusTemporaryRedirect)
}
