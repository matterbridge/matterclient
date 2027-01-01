package matterclient

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/sirupsen/logrus"
)

func newLogTestClient(t *testing.T, serverURL string) (*Client, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()

	var logBuf, apiBuf bytes.Buffer

	mc := New(testUsername, "pass", "team", strings.TrimPrefix(serverURL, "http://"), "")
	mc.NoTLS = true
	mc.Client = model.NewAPIv4Client(serverURL)
	mc.Team = &Team{ID: "team-1", Team: &model.Team{Id: "team-1", Name: "team"}}
	mc.User = &model.User{Id: "me-1", Username: testUsername}
	mc.rootLogger.SetOutput(&logBuf)
	mc.rootLogger.SetLevel(logrus.DebugLevel)
	mc.rootAPILogger.SetOutput(&apiBuf)
	mc.rootAPILogger.SetLevel(logrus.DebugLevel)

	return mc, &logBuf, &apiBuf
}

func TestParseActionPostUnknownUserLogsMetadataOnly(t *testing.T) {
	const (
		privateBody = "confidential-post-body-must-not-log"
		privateProp = "confidential-prop-value"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	mc, logBuf, _ := newLogTestClient(t, srv.URL)
	mc.rootLogger.SetLevel(logrus.InfoLevel)

	rawEv := model.NewWebSocketEvent(model.WebsocketEventPosted, "team-1", "ch-1", "", nil, "")
	rawEv.Add("post", &model.Post{
		Id:        "post-1",
		ChannelId: "ch-1",
		UserId:    "missing-u1",
		Type:      "custom_type",
		Message:   privateBody,
		Props:     model.StringInterface{"note": privateProp},
	})

	mc.parseActionPost(t.Context(), &Message{Raw: rawEv})

	out := logBuf.String()
	if strings.Contains(out, privateBody) || strings.Contains(out, privateProp) {
		t.Fatalf("unknown-user INFO log leaked post content: %s", out)
	}

	want := "User 'missing-u1' is not known, ignoring post id=post-1 channel=ch-1 type=custom_type"
	if !strings.Contains(out, want) {
		t.Fatalf("expected metadata log %q, got %s", want, out)
	}
}

func TestMatterclientAPILogsOmitSensitiveContent(t *testing.T) {
	const (
		privateQuery    = "confidential-search-query"
		privateDM       = "confidential-dm-plaintext"
		privateEmoji    = "confidential_custom_emoji"
		privateFilename = "confidential-payroll.pdf"
		privateUserTerm = "confidential-person-lookup"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	mc, logBuf, apiBuf := newLogTestClient(t, srv.URL)

	_ = mc.SearchPosts(t.Context(), privateQuery)
	_ = mc.SendDirectMessageProps(t.Context(), "peer-1", privateDM, "", nil)
	_, _ = mc.SaveReaction(t.Context(), &model.Reaction{PostId: "post-1", UserId: "me-1", EmojiName: privateEmoji})
	_ = mc.DeleteReaction(t.Context(), &model.Reaction{PostId: "post-1", UserId: "me-1", EmojiName: privateEmoji})
	_, _ = mc.UploadFile(t.Context(), []byte("payload"), "ch-1", privateFilename)
	_, _ = mc.SearchUsers(t.Context(), &model.UserSearch{Term: privateUserTerm})

	combined := logBuf.String() + apiBuf.String()

	for _, sensitive := range []string{privateQuery, privateDM, privateEmoji, privateFilename, privateUserTerm} {
		if strings.Contains(combined, sensitive) {
			t.Fatalf("logs leaked sensitive value %q:\n%s", sensitive, combined)
		}
	}

	for _, want := range []string{
		"SearchPosts: query_len=25 #0",
		"SendDirectMessage to peer-1 (len=25)",
		"SaveReaction: PostID: post-1 #0",
		"SaveReaction failed for post-1:",
		"DeleteReaction: PostID: post-1 #0",
		"DeleteReaction failed for post-1:",
		"UploadFile: Channel:  (ch-1), size=7B #0",
		"UploadFile failed for channel  (ch-1):",
		"SearchUsers: term_len=26 #0",
		"SearchUsers failed (term_len=26):",
	} {
		if !strings.Contains(combined, want) {
			t.Fatalf("expected metadata %q in logs:\n%s", want, combined)
		}
	}
}
