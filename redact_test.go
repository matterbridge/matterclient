package matterclient

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/sirupsen/logrus"
)

func TestSetRedactMessageLogsParsing(t *testing.T) {
	var nilClient *Client
	nilClient.SetRedactMessageLogs("all")

	var buf bytes.Buffer

	mc := New(testUsername, "pass", "team", "localhost", "")
	mc.rootLogger.SetOutput(&buf)
	mc.rootLogger.SetLevel(logrus.WarnLevel)

	cases := []struct {
		in      string
		want    int32
		wantWrn bool
	}{
		{"", redactLevelOff, false},
		{"off", redactLevelOff, false},
		{"FALSE", redactLevelOff, false},
		{"content", redactLevelContent, false},
		{" true ", redactLevelContent, false},
		{"users", redactLevelUsers, false},
		{"ALL", redactLevelAll, false},
		{"bogus-level", redactLevelAll, true},
	}

	for _, tc := range cases {
		buf.Reset()
		mc.SetRedactMessageLogs(tc.in)

		if got := mc.redactLevel(); got != tc.want {
			t.Fatalf("SetRedactMessageLogs(%q): got %d, want %d", tc.in, got, tc.want)
		}

		hasWarn := strings.Contains(buf.String(), "Failed to parse specified redact-message-logs level")
		if hasWarn != tc.wantWrn {
			t.Fatalf("SetRedactMessageLogs(%q): warning=%v, want %v (log=%q)", tc.in, hasWarn, tc.wantWrn, buf.String())
		}
	}
}

func TestRedactWsEventAndResponseLevels(t *testing.T) {
	const (
		privateMsg = "confidential-ws-post-body"
		privateUsr = "alice_example"
	)

	var buf bytes.Buffer

	mc := New(testUsername, "pass", "team", "localhost", "")
	mc.rootLogger.SetOutput(&buf)
	mc.rootLogger.SetLevel(logrus.DebugLevel)

	ev := model.NewWebSocketEvent(model.WebsocketEventPosted, "team-1", "ch-1", "u-1", nil, "")
	ev.Add("post", `{"id":"p-1","message":"`+privateMsg+`"}`)
	ev.Add("user", &model.User{Id: "u-1", Username: privateUsr})

	resp := &model.WebSocketResponse{
		Status:   model.StatusFail,
		SeqReply: 7,
		Data:     map[string]any{"body": privateMsg},
		Error:    model.NewAppError("ws", "err.id", nil, privateMsg, http.StatusBadRequest),
	}

	// "off": raw event and response dumped.
	mc.SetRedactMessageLogs("off")
	buf.Reset()
	mc.logWsEvent(ev, logrus.DebugLevel)
	mc.logWsResponse(resp, false)

	if !strings.Contains(buf.String(), privateMsg) || !strings.Contains(buf.String(), privateUsr) {
		t.Fatalf("off level should retain payload and username: %s", buf.String())
	}

	// "content": message body & error redacted, username kept.
	mc.SetRedactMessageLogs("content")
	buf.Reset()
	mc.logWsEvent(ev, logrus.DebugLevel)
	mc.logWsResponse(resp, false)

	out := buf.String()
	if strings.Contains(out, privateMsg) {
		t.Fatalf("content level leaked private message: %s", out)
	}

	if !strings.Contains(out, privateUsr) || !strings.Contains(out, "event=posted channel=ch-1") {
		t.Fatalf("content level should retain username and metadata: %s", out)
	}

	// "users": both message body and username redacted, ID kept.
	mc.SetRedactMessageLogs("users")
	buf.Reset()
	mc.logWsEvent(ev, logrus.DebugLevel)

	out = buf.String()
	if strings.Contains(out, privateMsg) || strings.Contains(out, privateUsr) {
		t.Fatalf("users level leaked content or username: %s", out)
	}

	if !strings.Contains(out, "[UserID: u-1]") {
		t.Fatalf("users level should preserve opaque user ID: %s", out)
	}
}

func TestRedactTimedTransportPathsAndErrors(t *testing.T) {
	const (
		emojiName = "private_custom_emoji"
		userName  = "alice_smith"
		chanName  = "project-apollo"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	var apiBuf bytes.Buffer

	mc := New(testUsername, "pass", "team", strings.TrimPrefix(srv.URL, "http://"), "")
	mc.NoTLS = true
	mc.rootAPILogger.SetOutput(&apiBuf)
	mc.SetLogAPICalls("warn")
	mc.Client = mc.newAPIv4Client(false)

	issueRequests := func() string {
		apiBuf.Reset()

		paths := []string{
			"/api/v4/users/u-1/posts/p-1/reactions/" + emojiName,
			"/api/v4/users/username/" + userName,
			"/api/v4/teams/t-1/channels/name/" + chanName,
		}
		for _, p := range paths {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+p, nil)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}

			resp, err := mc.Client.HTTPClient.Do(req)
			if err != nil {
				t.Fatalf("do request %s: %v", p, err)
			}

			resp.Body.Close()
		}

		return apiBuf.String()
	}

	cases := []struct {
		level     string
		wantSub   []string
		forbidSub []string
	}{
		{
			level:   "off",
			wantSub: []string{emojiName, userName, chanName},
		},
		{
			level:     "content",
			wantSub:   []string{"/reactions/[redacted]", userName, chanName},
			forbidSub: []string{emojiName},
		},
		{
			level:     "users",
			wantSub:   []string{"/reactions/[redacted]", "/users/username/[redacted]", chanName},
			forbidSub: []string{emojiName, userName},
		},
		{
			level:     "all",
			wantSub:   []string{"/reactions/[redacted]", "/users/username/[redacted]", "/channels/name/[redacted]"},
			forbidSub: []string{emojiName, userName, chanName},
		},
	}

	for _, tc := range cases {
		mc.SetRedactMessageLogs(tc.level)

		out := issueRequests()
		for _, want := range tc.wantSub {
			if !strings.Contains(out, want) {
				t.Fatalf("level %q missing %q:\n%s", tc.level, want, out)
			}
		}

		for _, forbid := range tc.forbidSub {
			if strings.Contains(out, forbid) {
				t.Fatalf("level %q leaked %q:\n%s", tc.level, forbid, out)
			}
		}
	}

	// Verify transport error redaction.
	apiBuf.Reset()

	tr := &timedTransport{
		base:       roundTripFunc(func(_ *http.Request) (*http.Response, error) { return nil, errors.New("sensitive-proxy-error-detail") }),
		logger:     mc.apiLogger,
		redactLogs: &mc.redactLogs,
	}

	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.test/api/v4/posts", nil)

	resp, _ := tr.RoundTrip(req)
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}

	if strings.Contains(apiBuf.String(), "sensitive-proxy-error-detail") || !strings.Contains(apiBuf.String(), "[redacted,") {
		t.Fatalf("transport error was not redacted:\n%s", apiBuf.String())
	}
}

func TestRedactChannelHeaderUsersAndAllLevels(t *testing.T) {
	const (
		privateTopic = "confidential-channel-topic"
		privateUser  = "bob_peer"
		privateChan  = "project-omega"
		privateErr   = "server-echoed-secret-detail"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"id":"err","message":"` + privateErr + `","status_code":400}`))
	}))
	defer srv.Close()

	mc, logBuf, apiBuf := newLogTestClient(t, srv.URL)
	mc.Users.channelData["ch-pub"] = &model.Channel{Id: "ch-pub", Name: privateChan, Type: model.ChannelTypeOpen}
	mc.Users.channelData["ch-dm"] = &model.Channel{Id: "ch-dm", Name: "me-1__u-bob", Type: model.ChannelTypeDirect}
	mc.Users.users["u-bob"] = &model.User{Id: "u-bob", Username: privateUser}

	// "content": topic & error redacted; normal channel name & DM peer username preserved.
	mc.SetRedactMessageLogs("content")
	mc.UpdateChannelHeader(t.Context(), "ch-pub", privateTopic)

	combined := logBuf.String() + apiBuf.String()
	if strings.Contains(combined, privateTopic) || strings.Contains(combined, privateErr) {
		t.Fatalf("content level leaked topic or error:\n%s", combined)
	}

	if !strings.Contains(combined, privateChan) {
		t.Fatalf("content level should preserve public channel name:\n%s", combined)
	}

	// "users": DM channel name (peer username) redacted; public channel name kept.
	mc.SetRedactMessageLogs("users")

	if got := mc.redactChannelName("ch-dm", privateUser); got != redactedMarker {
		t.Fatalf("users level should redact DM channel name, got %q", got)
	}

	if got := mc.redactChannelName("ch-pub", privateChan); got != privateChan {
		t.Fatalf("users level should preserve public channel name, got %q", got)
	}

	// "all": public channel name redacted too.
	logBuf.Reset()
	apiBuf.Reset()
	mc.SetRedactMessageLogs("all")
	mc.UpdateChannelHeader(t.Context(), "ch-pub", privateTopic)

	combined = logBuf.String() + apiBuf.String()
	if strings.Contains(combined, privateChan) || strings.Contains(combined, privateTopic) || strings.Contains(combined, privateErr) {
		t.Fatalf("all level leaked channel/topic/error:\n%s", combined)
	}

	if !strings.Contains(combined, "ch-pub") {
		t.Fatalf("all level should preserve opaque channel ID:\n%s", combined)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
