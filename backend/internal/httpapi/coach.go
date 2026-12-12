package httpapi

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"cold-call-assist/backend/internal/model"
	"cold-call-assist/backend/internal/telnyx"
)

func (s *Server) RunCoach(ctx context.Context) {
	if s.phone.AssistModel == "" || s.phone.APIKey == "" {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			var calls []model.Call
			if err := s.db.WithContext(ctx).Where("assist_after <= ? AND status IN ?", now, []string{"connected", "ended"}).Order("assist_after").Limit(8).Find(&calls).Error; err != nil {
				slog.Warn("could not load coaching work", "error", err)
				continue
			}
			for _, call := range calls {
				s.coachCall(ctx, call)
			}
		}
	}
}

func (s *Server) coachCall(ctx context.Context, call model.Call) {
	db := s.db.WithContext(ctx)
	limit := 12
	if call.Status == "ended" {
		limit = 200
	}
	var segments []model.TranscriptSegment
	if err := db.Where("call_id = ?", call.ID).Order("heard_at DESC, id DESC").Limit(limit).Find(&segments).Error; err != nil {
		return
	}
	update := map[string]any{"assist_after": nil}
	if len(segments) > 0 {
		var conversation strings.Builder
		conversation.WriteString("Call objective: " + call.Objective + "\nTranscript:\n")
		for index := len(segments) - 1; index >= 0; index-- {
			segment := segments[index]
			conversation.WriteString(segment.Speaker + ": " + truncate(segment.Text, 400) + "\n")
		}
		output, err := s.phone.Coach(ctx, conversation.String(), call.Status == "ended")
		if err != nil {
			slog.Warn("inference unavailable, retaining call playbook", "error", err)
		} else {
			applyCompletion(update, call, segments[0], output, s.phone.AssistModel)
		}
	}
	if err := db.Model(&call).Where("status = ? AND assist_after = ?", call.Status, call.AssistAfter).Updates(update).Error; err != nil {
		slog.Warn("could not store coaching result", "error", err)
	}
}

func applyCompletion(update map[string]any, call model.Call, source model.TranscriptSegment, result telnyx.Completion, model string) {
	if call.Status == "connected" && strings.TrimSpace(result.Suggestion) != "" {
		update["suggestion"], update["suggestion_id"], update["suggestion_by"] = truncate(result.Suggestion, 340), source.ID, model
	}
	if call.Status == "ended" && strings.TrimSpace(result.Recap) != "" {
		update["recap"], update["next_step"] = truncate(result.Recap, 900), truncate(result.NextStep, 400)
	}
}

func truncate(text string, length int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > length {
		return string(runes[:length]) + "…"
	}
	return string(runes)
}
