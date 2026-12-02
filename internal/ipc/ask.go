package ipc

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const MaxAskBytes = 128 * 1024
const MaxAskTimeout = 30 * time.Minute

var paneIDPattern = regexp.MustCompile(`^%[0-9]+$`)
var requestIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type AskRequest struct {
	ID        string `json:"id"`
	Pane      string `json:"pane"`
	Text      string `json:"text"`
	TimeoutMS int64  `json:"timeoutMs"`
	Detach    bool   `json:"detach,omitempty"`
}

type AskError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type AskReply struct {
	ID    string    `json:"id"`
	Text     *string   `json:"text,omitempty"`
	Accepted bool      `json:"accepted,omitempty"`
	Error    *AskError `json:"error,omitempty"`
}

func BridgePath(daemonSocket, paneID string) (string, error) {
	if !paneIDPattern.MatchString(paneID) {
		return "", fmt.Errorf("invalid pane ID")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(daemonSocket))
	return filepath.Join(home, ".agents", "run", "agency", fmt.Sprintf("%x", hash[:8]), paneID[1:]+".sock"), nil
}

// SessionPath is where a Pi pane's bridge writes the path of its session file.
func SessionPath(daemonSocket, paneID string) (string, error) {
	path, err := BridgePath(daemonSocket, paneID)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(path, ".sock") + ".session", nil
}

// Exactly one of text, accepted, or error.
func (r AskReply) valid() bool {
	count := 0
	if r.Text != nil {
		count++
	}
	if r.Accepted {
		count++
	}
	if r.Error != nil {
		count++
	}
	return count == 1
}

// Ask uses one LF-delimited request and reply per connection. Closing cancels it.
func Ask(ctx context.Context, socket string, request AskRequest) (AskReply, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return AskReply{}, fmt.Errorf("bridge not listening: the pane's Pi is still starting, or it needs /reload")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	data, err := json.Marshal(request)
	if err != nil {
		return AskReply{}, err
	}
	if len(data)+5 > MaxAskBytes {
		return AskReply{}, fmt.Errorf("request exceeds %d bytes", MaxAskBytes)
	}
	if _, err := fmt.Fprintf(conn, "ask:%s\n", data); err != nil {
		return AskReply{}, err
	}
	reader := bufio.NewScanner(conn)
	reader.Buffer(make([]byte, 4096), 8*1024*1024)
	if !reader.Scan() {
		if ctx.Err() != nil {
			return AskReply{}, ctx.Err()
		}
		return AskReply{}, fmt.Errorf("bridge disconnected before replying")
	}
	var reply AskReply
	if err := json.Unmarshal(reader.Bytes(), &reply); err != nil || reply.ID != request.ID || !reply.valid() {
		return AskReply{}, fmt.Errorf("invalid bridge reply")
	}
	return reply, nil
}

type CommandRequest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Command runs a slash command in an idle Pi pane. Pi refuses busy panes and
// every command but handoff-cloud.
func Command(ctx context.Context, socket string, request CommandRequest) (AskReply, error) {
	return exchange(ctx, socket, "command", request.ID, request)
}

type SendRequest struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// ErrNoBridge means the pane has no Pi bridge listening, so it got nothing.
var ErrNoBridge = errors.New("no Pi bridge")

// BridgeRefusal is a bridge's explicit no, such as an old Pi without send.
type BridgeRefusal struct{ AskError }

func (r *BridgeRefusal) Error() string { return r.Code + ": " + r.Message }

// Send hands text to a Pi pane as a user message without touching its editor:
// it starts a turn when the pane is idle and follows the running turn otherwise.
// ErrNoBridge and *BridgeRefusal mean Pi never took the text; any other error
// comes after the bridge received it.
func Send(ctx context.Context, socket string, request SendRequest) error {
	reply, err := exchange(ctx, socket, "send", request.ID, request)
	if err != nil {
		return err
	}
	if reply.Error != nil {
		return &BridgeRefusal{*reply.Error}
	}
	return nil
}

// exchange sends one kind-prefixed request and reads an accepted or error
// reply. An error reply may lack the id: Pi rejects unparseable requests that way.
func exchange(ctx context.Context, socket, kind, id string, request any) (AskReply, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return AskReply{}, ErrNoBridge
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	data, err := json.Marshal(request)
	if err != nil {
		return AskReply{}, err
	}
	if _, err := fmt.Fprintf(conn, "%s:%s\n", kind, data); err != nil {
		return AskReply{}, ErrNoBridge
	}
	reader := bufio.NewScanner(conn)
	if !reader.Scan() {
		if ctx.Err() != nil {
			return AskReply{}, fmt.Errorf("bridge did not reply: %w", ctx.Err())
		}
		return AskReply{}, fmt.Errorf("bridge disconnected before replying")
	}
	var reply AskReply
	if err := json.Unmarshal(reader.Bytes(), &reply); err != nil || reply.ID != id && (reply.ID != "" || reply.Error == nil) || reply.Text != nil || reply.Accepted == (reply.Error != nil) {
		return AskReply{}, fmt.Errorf("invalid bridge reply")
	}
	return reply, nil
}

type TranscriptRequest struct {
	ID    string `json:"id"`
	Limit int    `json:"limit"`
}

type TranscriptReply struct {
	ID      string            `json:"id"`
	Entries []json.RawMessage `json:"entries"`
	Queued  []string          `json:"queued,omitempty"`
	Error   *AskError         `json:"error,omitempty"`
}

func Transcript(ctx context.Context, socket string, request TranscriptRequest) (TranscriptReply, error) {
	if !requestIDPattern.MatchString(request.ID) || request.Limit < 1 || request.Limit > 500 {
		return TranscriptReply{}, fmt.Errorf("invalid transcript ID or limit (1..500)")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return TranscriptReply{}, fmt.Errorf("bridge not listening: the pane's Pi is still starting, or it needs /reload")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	data, err := json.Marshal(request)
	if err != nil {
		return TranscriptReply{}, err
	}
	if _, err := fmt.Fprintf(conn, "transcript:%s\n", data); err != nil {
		return TranscriptReply{}, err
	}
	reader := bufio.NewScanner(conn)
	reader.Buffer(make([]byte, 4096), 16*1024*1024)
	if !reader.Scan() {
		if ctx.Err() != nil {
			return TranscriptReply{}, ctx.Err()
		}
		if reader.Err() != nil {
			return TranscriptReply{}, reader.Err()
		}
		return TranscriptReply{}, fmt.Errorf("bridge disconnected before replying")
	}
	var reply TranscriptReply
	if err := json.Unmarshal(reader.Bytes(), &reply); err != nil || reply.ID != request.ID || (reply.Entries == nil) == (reply.Error == nil) {
		return TranscriptReply{}, fmt.Errorf("invalid bridge reply")
	}
	return reply, nil
}

type ModelRequest struct {
	ID  string `json:"id"`
	Set string `json:"set,omitempty"`
}

type ModelReply struct {
	ID       string    `json:"id"`
	Model    string    `json:"model,omitempty"`
	Answered *string   `json:"answered,omitempty"` // provider/model of the latest answer; absent from older bridges
	Thinking string    `json:"thinking,omitempty"`
	Models   []string  `json:"models,omitempty"`
	Error    *AskError `json:"error,omitempty"`
}

var modelPattern = regexp.MustCompile(`^[\w.-]+/[\w.:-]+$`)

// Model reads a Pi pane's model and the models it can switch to. Set (provider/id[:thinking]) switches first.
func Model(ctx context.Context, socket string, request ModelRequest) (ModelReply, error) {
	if !requestIDPattern.MatchString(request.ID) || (request.Set != "" && !modelPattern.MatchString(request.Set)) {
		return ModelReply{}, fmt.Errorf("invalid model request")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return ModelReply{}, fmt.Errorf("bridge not listening: the pane's Pi is still starting, or it needs /reload")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	data, err := json.Marshal(request)
	if err != nil {
		return ModelReply{}, err
	}
	if _, err := fmt.Fprintf(conn, "model:%s\n", data); err != nil {
		return ModelReply{}, err
	}
	reader := bufio.NewScanner(conn)
	if !reader.Scan() {
		if ctx.Err() != nil {
			return ModelReply{}, ctx.Err()
		}
		return ModelReply{}, fmt.Errorf("bridge disconnected before replying")
	}
	var reply ModelReply
	if err := json.Unmarshal(reader.Bytes(), &reply); err != nil || reply.ID != request.ID || (reply.Model == "") == (reply.Error == nil) {
		return ModelReply{}, fmt.Errorf("invalid bridge reply")
	}
	return reply, nil
}

func (s *Server) handleAsk(conn net.Conn, reader io.Reader, payload string) {
	var request AskRequest
	if err := json.Unmarshal([]byte(payload), &request); err != nil {
		json.NewEncoder(replyWriter{conn}).Encode(AskReply{Error: &AskError{Code: "invalid_request", Message: "invalid ask request"}})
		return
	}
	reply := AskReply{ID: request.ID}
	fail := func(code, message string) {
		reply.Error = &AskError{Code: code, Message: message}
		json.NewEncoder(replyWriter{conn}).Encode(reply)
	}
	if !requestIDPattern.MatchString(request.ID) || !paneIDPattern.MatchString(request.Pane) || strings.TrimSpace(request.Text) == "" || request.TimeoutMS <= 0 || request.TimeoutMS > MaxAskTimeout.Milliseconds() {
		fail("invalid_request", "invalid ask ID, pane, text, or timeout (maximum 30m)")
		return
	}
	requester, err := s.requester(peerPIDForConn(conn))
	if err != nil {
		fail("unauthorized", err.Error())
		return
	}
	if requester.PaneID == request.Pane && !requester.Human {
		fail("busy", "a pane cannot ask itself")
		return
	}
	if !requester.Human {
		request.Text = requester.From() + " " + request.Text
	}
	path, err := BridgePath(s.path, request.Pane)
	if err != nil {
		fail("invalid_request", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, time.Duration(request.TimeoutMS)*time.Millisecond)
	defer cancel()
	go func() {
		io.Copy(io.Discard, reader)
		cancel()
	}()
	reply, err = Ask(ctx, path, request)
	if err != nil {
		reply.ID = request.ID
		code := "unavailable"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			code = "timeout"
		} else if ctx.Err() != nil {
			code = "canceled"
		}
		fail(code, err.Error())
		return
	}
	json.NewEncoder(replyWriter{conn}).Encode(reply)
}
