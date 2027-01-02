package matterclient

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/sirupsen/logrus"
)

const (
	redactLevelOff     int32 = 0
	redactLevelContent int32 = 1
	redactLevelUsers   int32 = 2
	redactLevelAll     int32 = 3

	redactedMarker = "[redacted]"
)

func parseRedactLogLevel(level string) (int32, bool) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "", "off", "false":
		return redactLevelOff, true
	case "content", "true":
		return redactLevelContent, true
	case "users":
		return redactLevelUsers, true
	case "all":
		return redactLevelAll, true
	default:
		// Fail safe to strictest level so a typo never leaks more than intended.
		return redactLevelAll, false
	}
}

func redactLevelFromAtomic(a *atomic.Int32) int32 {
	if a == nil {
		return redactLevelOff
	}

	return a.Load()
}

func redactPayloadBytes(n int) string {
	if n < 0 {
		n = 0
	}

	return "[redacted, " + strconv.Itoa(n) + "B]"
}

func redactContentValue(level int32, s string) string {
	if level < redactLevelContent || s == "" {
		return s
	}

	return redactPayloadBytes(len(s))
}

func redactUserValue(level int32, s string) string {
	if level < redactLevelUsers || s == "" {
		return s
	}

	return redactedMarker
}

func redactChannelValue(level int32, s string) string {
	if level < redactLevelAll || s == "" {
		return s
	}

	return redactedMarker
}

func redactErrValue(level int32, err error) error {
	if level < redactLevelContent || err == nil {
		return err
	}

	return errors.New(redactPayloadBytes(len(err.Error())))
}

// redactAPIPath sanitizes sensitive Mattermost REST path segments according to
// level while preserving opaque IDs and endpoint templates:
//   - >= content: /reactions/<emoji_name>
//   - >= users:   /users/username/<username>, /users/email/<email>
//   - >= all:     /channels/name/<name>, /teams/name/<name>
func redactAPIPath(level int32, path string) string {
	if level < redactLevelContent || path == "" {
		return path
	}

	if idx := strings.Index(path, "/reactions/"); idx >= 0 {
		path = redactPathSegmentAfter(path, idx+len("/reactions/"))
	}

	if level >= redactLevelUsers {
		if idx := strings.Index(path, "/users/username/"); idx >= 0 {
			path = redactPathSegmentAfter(path, idx+len("/users/username/"))
		}

		if idx := strings.Index(path, "/users/email/"); idx >= 0 {
			path = redactPathSegmentAfter(path, idx+len("/users/email/"))
		}
	}

	if level >= redactLevelAll {
		if idx := strings.Index(path, "/channels/name/"); idx >= 0 {
			path = redactPathSegmentAfter(path, idx+len("/channels/name/"))
		}

		if idx := strings.Index(path, "/teams/name/"); idx >= 0 {
			path = redactPathSegmentAfter(path, idx+len("/teams/name/"))
		}
	}

	return path
}

func redactPathSegmentAfter(path string, start int) string {
	if start >= len(path) {
		return path
	}

	end := strings.IndexByte(path[start:], '/')
	if end < 0 {
		return path[:start] + redactedMarker
	}

	return path[:start] + redactedMarker + path[start+end:]
}

func (m *Client) redactLevel() int32 {
	if m == nil {
		return redactLevelOff
	}

	return m.redactLogs.Load()
}

func (m *Client) redactContent(s string) string {
	return redactContentValue(m.redactLevel(), s)
}

func (m *Client) redactUser(s string) string {
	return redactUserValue(m.redactLevel(), s)
}

func (m *Client) redactTeam(s string) string {
	return redactChannelValue(m.redactLevel(), s)
}

func (m *Client) redactChannelName(channelID, name string) string {
	level := m.redactLevel()
	if level < redactLevelUsers || name == "" {
		return name
	}

	if level >= redactLevelAll {
		return redactedMarker
	}

	// At "users" level, DM/GM channel names contain member usernames.
	if ch := m.GetCachedChannel(channelID); ch != nil &&
		(ch.Type == model.ChannelTypeDirect || ch.Type == model.ChannelTypeGroup) {
		return redactedMarker
	}

	return name
}

func (m *Client) redactErr(err error) error {
	return redactErrValue(m.redactLevel(), err)
}

// SetRedactMessageLogs configures sensitive log redaction ("off", "content",
// "users", "all"; boolean aliases "false"/"true" are also accepted). Invalid
// non-empty values log a warning and fail safe to "all".
func (m *Client) SetRedactMessageLogs(level string) {
	if m == nil {
		return
	}

	parsed, ok := parseRedactLogLevel(level)
	m.redactLogs.Store(parsed)

	if !ok && m.logger != nil {
		m.logger.Warnf("Failed to parse specified redact-message-logs level '%s': defaulting to 'all'", level)
	}
}

func (m *Client) logWsEvent(event *model.WebSocketEvent, logLevel logrus.Level) {
	if m.rootLogger == nil || !m.rootLogger.IsLevelEnabled(logLevel) {
		return
	}

	level := m.redactLevel()
	userInfo := formatWsEventUserInfo(level, event.GetData())

	if level >= redactLevelContent {
		broadcast := event.GetBroadcast()

		var channelID, userID, teamID string
		if broadcast != nil {
			channelID = broadcast.ChannelId
			userID = broadcast.UserId
			teamID = broadcast.TeamId
		}

		if logLevel == logrus.TraceLevel {
			m.logger.Tracef("WsReceiver event%s: event=%s channel=%s user=%s team=%s seq=%d %s",
				userInfo, event.EventType(), channelID, userID, teamID, event.GetSequence(), redactedMarker)
		} else {
			m.logger.Debugf("WsReceiver event%s: event=%s channel=%s user=%s team=%s seq=%d %s",
				userInfo, event.EventType(), channelID, userID, teamID, event.GetSequence(), redactedMarker)
		}

		return
	}

	if logLevel == logrus.TraceLevel {
		m.logger.Tracef("WsReceiver event%s: %#v", userInfo, event)
	} else {
		m.logger.Debugf("WsReceiver event%s: %#v", userInfo, event)
	}
}

func formatWsEventUserInfo(level int32, data map[string]any) string {
	if userPtr, ok := data["user"].(*model.User); ok && userPtr != nil {
		if userPtr.Username != "" {
			if level >= redactLevelUsers {
				return " [UserID: " + userPtr.Id + "]"
			}

			return " [User: " + userPtr.Username + " (ID: " + userPtr.Id + ")]"
		}

		return ""
	}

	if userStr, ok := data["user"].(string); ok && userStr != "" {
		var summary UserSummary

		_ = json.Unmarshal([]byte(userStr), &summary)
		if summary.Username != "" {
			if level >= redactLevelUsers {
				return " [UserID: " + summary.Id + "]"
			}

			return " [User: " + summary.Username + " (ID: " + summary.Id + ")]"
		}

		return ""
	}

	if userID, ok := data["user_id"].(string); ok && userID != "" {
		return " [UserID: " + userID + "]"
	}

	return ""
}

func (m *Client) logWsResponse(response *model.WebSocketResponse, isPong bool) {
	logLevel := logrus.DebugLevel
	if isPong {
		logLevel = logrus.TraceLevel
	}

	if m.rootLogger == nil || !m.rootLogger.IsLevelEnabled(logLevel) {
		return
	}

	level := m.redactLevel()
	if level >= redactLevelContent {
		var errVal any
		if response.Error != nil {
			errVal = redactErrValue(level, response.Error)
		}

		if isPong {
			m.logger.Tracef("WsReceiver response: status=%s seq_reply=%d data_keys=%d err=%v %s",
				response.Status, response.SeqReply, len(response.Data), errVal, redactedMarker)
		} else {
			m.logger.Debugf("WsReceiver response: status=%s seq_reply=%d data_keys=%d err=%v %s",
				response.Status, response.SeqReply, len(response.Data), errVal, redactedMarker)
		}

		return
	}

	if isPong {
		m.logger.Tracef("WsReceiver response: %#v", response)
	} else {
		m.logger.Debugf("WsReceiver response: %#v", response)
	}
}
