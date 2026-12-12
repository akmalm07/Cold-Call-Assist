package httpapi_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cold-call-assist/backend/internal/auth"
	"cold-call-assist/backend/internal/database"
	"cold-call-assist/backend/internal/httpapi"
	"cold-call-assist/backend/internal/model"
	gormstore "cold-call-assist/backend/internal/store/gorm"
	"cold-call-assist/backend/internal/telnyx"
)

func TestCallWorkflow(t *testing.T) {
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL integration test")
	}
	admin, err := database.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("call_test_%d", time.Now().UnixNano())
	if err := admin.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = admin.Exec("DROP SCHEMA " + schema + " CASCADE").Error
		conn, _ := admin.DB()
		_ = conn.Close()
	})
	address, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	query := address.Query()
	query.Set("search_path", schema)
	address.RawQuery = query.Encode()
	db, err := database.Open(address.String())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var dialed, recordings, texts atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/telephony_credentials/browser-credential/token":
			fmt.Fprint(w, "fake.jwt.token")
		case "/calls":
			dialed.Add(1)
			if r.Header.Get("Idempotency-Key") == "" {
				t.Error("missing dial idempotency key")
			}
			fmt.Fprint(w, `{"data":{"call_control_id":"pstn-control","call_leg_id":"pstn-leg"}}`)
		case "/calls/pstn-control/actions/record_start":
			recordings.Add(1)
			fmt.Fprint(w, `{"data":{"result":"ok"}}`)
		case "/calls/pstn-control/actions/transcription_start", "/calls/pstn-control/actions/record_stop", "/calls/pstn-control/actions/transcription_stop", "/calls/browser-leg/actions/hangup", "/calls/pstn-control/actions/hangup":
			fmt.Fprint(w, `{"data":{"result":"ok"}}`)
		case "/recordings":
			if r.URL.Query().Get("filter[call_leg_id]") != "pstn-leg" {
				t.Error("missing recording leg filter")
			}
			fmt.Fprint(w, `{"data":[{"id":"recording-id","call_leg_id":"pstn-leg","download_urls":{"mp3":"https://example.org/audio.mp3"}}]}`)
		case "/messages":
			texts.Add(1)
			if r.Header.Get("Idempotency-Key") == "" {
				t.Error("missing SMS idempotency key")
			}
			fmt.Fprint(w, `{"data":{"id":"provider-sms","to":[{"status":"queued"}]}}`)
		case "/ai/chat/completions":
			var input struct{ Messages []struct{ Content string } }
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Messages) != 2 || !strings.Contains(input.Messages[1].Content, "Prospect: Can you send me details?") {
				t.Error("inference request is missing the conversation")
				http.Error(w, "bad inference request", 400)
				return
			}
			if strings.HasPrefix(input.Messages[0].Content, "Summarize") {
				fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"recap\":\"The prospect requested details.\"}"}}]}`)
			} else {
				fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"suggestion\":\"Which details would be most useful to include?\"}"}}]}`)
			}
		default:
			t.Errorf("unexpected Telnyx request: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(provider.Close)
	phone := &telnyx.Client{APIKey: "test", Number: "+14155550128", BrowserConnection: "browser", Credential: "browser-credential", VoiceApplication: "voice", MessagingProfile: "sms", PublicKey: public, BaseURL: provider.URL, AssistModel: "test-model"}
	server := httpapi.NewServer(gormstore.NewUserStore(db), auth.NewSessionManager("test-secret", "test-issuer", "web", false), db, phone, map[string]bool{"agent@example.org": true}, "")
	app := server.Routes()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() { defer close(finished); server.RunCoach(ctx) }()
	t.Cleanup(func() { cancel(); <-finished })
	request := func(method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
		encoded, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(encoded))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w
	}
	register := func(email string) *http.Cookie {
		t.Helper()
		result := request("POST", "/auth/register", map[string]string{"name": "Sample User", "email": email, "password": "sample-passphrase-86"}, nil)
		checkStatus(t, result, 201)
		return result.Result().Cookies()[0]
	}
	agent := register("agent@example.org")
	other := register("other@example.org")
	result := request("POST", "/calls", map[string]string{"name": "Morgan", "number": "+14155550136", "objective": "Learn about follow-ups"}, agent)
	checkStatus(t, result, 201)
	var opened struct {
		Call  model.Call
		Token string
	}
	if err := json.Unmarshal(result.Body.Bytes(), &opened); err != nil || opened.Token != "fake.jwt.token" {
		t.Fatalf("unexpected dial response: %s", result.Body)
	}
	path := "/calls/" + opened.Call.ID
	checkStatus(t, request("GET", path, nil, other), 404)
	checkStatus(t, request("POST", "/calls", map[string]string{"number": "+14155550136"}, agent), 409)
	webhook := func(key, kind string, payload map[string]any, valid bool) {
		t.Helper()
		stamp := fmt.Sprint(time.Now().Unix())
		body, _ := json.Marshal(map[string]any{"data": map[string]any{"id": key, "event_type": kind, "occurred_at": time.Now().UTC(), "payload": payload}})
		r := httptest.NewRequest("POST", "/api/v1/telnyx/webhook", bytes.NewReader(body))
		r.Header.Set("telnyx-timestamp", stamp)
		signature := ed25519.Sign(private, append([]byte(stamp+"|"), body...))
		status := 204
		if !valid {
			signature[0] ^= 1
			status = 401
		}
		r.Header.Set("telnyx-signature-ed25519", base64.StdEncoding.EncodeToString(signature))
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		checkStatus(t, w, status)
	}
	parked := map[string]any{"call_control_id": "browser-leg", "connection_id": "browser", "direction": "outgoing", "state": "parked", "to": opened.Call.Number, "custom_headers": []map[string]string{{"header_name": "X-Call-Assist-ID", "header_value": opened.Call.ID}}}
	webhook("parked", "call.initiated", parked, false)
	webhook("parked", "call.initiated", parked, true)
	webhook("parked", "call.initiated", parked, true)
	if dialed.Load() != 1 {
		t.Fatalf("expected exactly one PSTN dial, got %d", dialed.Load())
	}
	webhook("bridge", "call.bridged", map[string]any{"call_control_id": "pstn-control"}, true)
	checkStatus(t, request("POST", path+"/capture", map[string]bool{"enabled": true}, agent), 400)
	line := map[string]any{"call_control_id": "pstn-control", "transcription_data": map[string]any{"is_final": true, "transcription_track": "inbound", "transcript": "Can you send me details?"}}
	webhook("before-consent", "call.transcription", line, true)
	checkStatus(t, request("POST", path+"/capture", map[string]bool{"enabled": true, "confirmed": true}, agent), 204)
	webhook("after-consent", "call.transcription", line, true)
	webhook("after-consent", "call.transcription", line, true)
	if recordings.Load() != 1 {
		t.Fatalf("expected one recording command, got %d", recordings.Load())
	}
	waitForResponse(t, func() string { return request("GET", path, nil, agent).Body.String() }, `"suggestionBy":"test-model"`)
	checkStatus(t, request("POST", path+"/capture", map[string]bool{"enabled": false}, agent), 204)
	webhook("after-stop", "call.transcription", line, true)
	webhook("recorded", "call.recording.saved", map[string]any{"call_leg_id": "pstn-leg", "recording_urls": map[string]string{"mp3": "https://example.org/expired.mp3"}}, true)
	result = request("GET", path+"/recording", nil, agent)
	checkStatus(t, result, 307)
	if result.Header().Get("Location") != "https://example.org/audio.mp3" {
		t.Fatal("expected a refreshed recording URL")
	}
	checkStatus(t, request("POST", path+"/end", nil, agent), 204)
	checkStatus(t, request("POST", path+"/review", map[string]string{"outcome": "Callback", "notes": "Send the overview."}, agent), 204)
	sms := map[string]any{"id": "12345678-1234-4321-8765-123456789abc", "confirmed": true, "text": "Here is the overview."}
	checkStatus(t, request("POST", path+"/sms", sms, agent), 201)
	checkStatus(t, request("POST", path+"/sms", sms, agent), 200)
	if texts.Load() != 1 {
		t.Fatalf("expected one SMS, got %d", texts.Load())
	}
	webhook("delivered", "message.finalized", map[string]any{"id": "provider-sms", "to": []map[string]string{{"status": "delivered"}}}, true)
	waitForResponse(t, func() string { return request("GET", path, nil, agent).Body.String() }, `"recap":"The prospect requested details."`)
	result = request("GET", path, nil, agent)
	checkStatus(t, result, 200)
	var detail struct {
		Call       model.Call
		Transcript []model.TranscriptSegment
		Messages   []model.FollowUp
	}
	if err := json.Unmarshal(result.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail.Transcript) != 1 || detail.Transcript[0].Speaker != "Prospect" || !strings.Contains(detail.Call.Suggestion, "include") || !detail.Call.HasRecording || detail.Call.Outcome != "Callback" || len(detail.Messages) != 1 || detail.Messages[0].Status != "delivered" {
		t.Fatalf("unexpected final call detail: %s", result.Body)
	}
}

func waitForResponse(t *testing.T, response func() string, expected string) {
	t.Helper()
	deadline := time.Now().Add(7 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(response(), expected) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("could not find %s in %s", expected, response())
}

func checkStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("status %d, wanted %d: %s", w.Code, want, w.Body)
	}
}
