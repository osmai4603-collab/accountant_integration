package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type checkpointFake struct {
	state json.RawMessage
	saves int
}

func (s *checkpointFake) Load(context.Context, uuid.UUID) (json.RawMessage, error) {
	if len(s.state) == 0 {
		return json.RawMessage(`{}`), nil
	}
	return append(json.RawMessage(nil), s.state...), nil
}

func (s *checkpointFake) Save(_ context.Context, _ uuid.UUID, expected, next json.RawMessage) error {
	if string(s.state) == "" {
		s.state = json.RawMessage(`{}`)
	}
	if string(s.state) != string(expected) {
		return ErrCheckpointConflict
	}
	s.state = append(json.RawMessage(nil), next...)
	s.saves++
	return nil
}

type fakeConnector struct {
	batch Batch
	state json.RawMessage
	err   error
}

func (c fakeConnector) Check(context.Context) error { return nil }
func (c fakeConnector) Pull(context.Context, json.RawMessage) (Batch, json.RawMessage, error) {
	return c.batch, c.state, c.err
}

func TestPullRunnerOnlyAdvancesCheckpointAfterAllRecordsAreAccepted(t *testing.T) {
	systemID := uuid.New()
	store := &checkpointFake{}
	records := []InboundRecord{
		{Message: RawInboundMessage{SourceSystem: "pos", Body: []byte(`{"event":1}`)}, IdempotencyKey: "event-1"},
		{Message: RawInboundMessage{SourceSystem: "pos", Body: []byte(`{"event":2}`)}, IdempotencyKey: "event-2"},
	}
	runner, err := NewPullRunner(systemID, fakeConnector{batch: Batch{Records: records}, state: json.RawMessage(`{"cursor":"next"}`)}, store,
		func(_ context.Context, _ RawInboundMessage, key string) error {
			if key == "event-2" {
				return errors.New("temporary inbox failure")
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if accepted, err := runner.Sync(context.Background()); err == nil || accepted != 1 {
		t.Fatalf("first Sync() = %d, %v; want one accepted and an error", accepted, err)
	}
	if store.saves != 0 || string(store.state) != "" {
		t.Fatalf("checkpoint advanced after partial batch: state=%s saves=%d", store.state, store.saves)
	}

	retryRunner, err := NewPullRunner(systemID, fakeConnector{batch: Batch{Records: records}, state: json.RawMessage(`{"cursor":"next"}`)}, store,
		func(context.Context, RawInboundMessage, string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := retryRunner.Sync(context.Background())
	if err != nil || accepted != len(records) || store.saves != 1 || string(store.state) != `{"cursor":"next"}` {
		t.Fatalf("retry Sync() = %d, %v; state=%s saves=%d", accepted, err, store.state, store.saves)
	}
}

type fakeFileStore struct {
	active   map[string]uuid.UUID
	imported map[string]bool
}

func (s *fakeFileStore) Claim(_ context.Context, _ uuid.UUID, checksum string, _ time.Duration) (uuid.UUID, error) {
	if s.imported[checksum] {
		return uuid.Nil, ErrFileAlreadyImported
	}
	if s.active[checksum] != uuid.Nil {
		return uuid.Nil, ErrFileImportInProgress
	}
	token := uuid.New()
	s.active[checksum] = token
	return token, nil
}
func (s *fakeFileStore) Complete(_ context.Context, _ uuid.UUID, checksum string, token uuid.UUID) error {
	if s.active[checksum] != token {
		return ErrFileImportInProgress
	}
	delete(s.active, checksum)
	s.imported[checksum] = true
	return nil
}
func (s *fakeFileStore) Release(_ context.Context, _ uuid.UUID, checksum string, token uuid.UUID) error {
	if s.active[checksum] == token {
		delete(s.active, checksum)
	}
	return nil
}

func TestBatchFileImporterImportsAndDeduplicatesByChecksum(t *testing.T) {
	systemID := uuid.New()
	store := &fakeFileStore{active: map[string]uuid.UUID{}, imported: map[string]bool{}}
	accepted := 0
	importer, err := NewBatchFileImporter(systemID, store, func(context.Context, RawInboundMessage, string) error {
		accepted++
		return nil
	}, 1024)
	if err != nil {
		t.Fatal(err)
	}
	mapper := func(raw json.RawMessage) (InboundRecord, error) {
		return InboundRecord{Message: RawInboundMessage{SourceSystem: "pos", Body: raw}, IdempotencyKey: "stable-key"}, nil
	}
	file := `{"event":1}` + "\n"
	count, err := importer.ImportJSONL(context.Background(), strings.NewReader(file), mapper)
	if err != nil || count != 1 || accepted != 1 {
		t.Fatalf("ImportJSONL() = %d, %v; accepted=%d", count, err, accepted)
	}
	if _, err := importer.ImportJSONL(context.Background(), strings.NewReader(file), mapper); !errors.Is(err, ErrFileAlreadyImported) {
		t.Fatalf("duplicate import error=%v, want ErrFileAlreadyImported", err)
	}
	if accepted != 1 {
		t.Fatalf("duplicate file was accepted again: accepted=%d", accepted)
	}
	csvCount, err := importer.ImportCSV(context.Background(), strings.NewReader("csv-1,sale\ncsv-2,return\n"),
		func(fields []string) (InboundRecord, error) {
			return InboundRecord{
				Message:        RawInboundMessage{SourceSystem: "pos", Body: []byte(`{"source_event_id":"` + fields[0] + `"}`)},
				IdempotencyKey: fields[0],
			}, nil
		})
	if err != nil || csvCount != 2 || accepted != 3 {
		t.Fatalf("ImportCSV() = %d, %v; accepted=%d", csvCount, err, accepted)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestRESTPullFollowsSafePaginationAndResumesCursor(t *testing.T) {
	requests := make([]string, 0)
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requests = append(requests, request.URL.String())
		body := `{"records":[{"id":"one"}],"next_url":"/page2","cursor":"c1"}`
		if strings.HasSuffix(request.URL.Path, "/page2") {
			body = `{"records":[{"id":"two"}],"cursor":"c2"}`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	connector, err := newRESTPullConnector(RESTPullConfig{
		BaseURL: "https://api.example.test/events", AllowedHosts: []string{"api.example.test"},
		RequireHTTPS: true, Mapper: func(raw json.RawMessage) (InboundRecord, error) {
			return InboundRecord{Message: RawInboundMessage{SourceSystem: "pos", Body: raw}, IdempotencyKey: string(raw)}, nil
		},
	}, client)
	if err != nil {
		t.Fatal(err)
	}
	batch, state, err := connector.Pull(context.Background(), json.RawMessage(`{}`))
	if err != nil || len(batch.Records) != 2 || len(requests) != 2 {
		t.Fatalf("Pull() records=%d requests=%d error=%v", len(batch.Records), len(requests), err)
	}
	if requests[1] != "https://api.example.test/page2" {
		t.Fatalf("second page URL=%q", requests[1])
	}
	var decoded restState
	if err := json.Unmarshal(state, &decoded); err != nil || decoded.NextURL != "" || string(decoded.Cursor) != `"c2"` {
		t.Fatalf("next state=%s error=%v", state, err)
	}
}

func TestRESTPullRejectsUntrustedPaginationHost(t *testing.T) {
	requestCount := 0
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requestCount++
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(
			`{"records":[],"next_url":"http://127.0.0.1/private"}`))}, nil
	})}
	connector, err := newRESTPullConnector(RESTPullConfig{
		BaseURL: "https://api.example.test/events", AllowedHosts: []string{"api.example.test"},
		RequireHTTPS: true, Mapper: func(json.RawMessage) (InboundRecord, error) { return InboundRecord{}, nil },
	}, client)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := connector.Pull(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("Pull() accepted a pagination URL targeting an untrusted host")
	}
	if requestCount != 1 {
		t.Fatalf("request count=%d, want only the configured API request", requestCount)
	}
}

func TestAESGCMTokenCipherAuthenticatesAndEncrypts(t *testing.T) {
	cipher, err := NewAESGCMTokenCipher([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte("secret access token")
	ciphertext, err := cipher.Encrypt(plaintext, []byte("system-1"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ciphertext), string(plaintext)) {
		t.Fatal("ciphertext contains plaintext token")
	}
	decoded, err := cipher.Decrypt(ciphertext, []byte("system-1"))
	if err != nil || string(decoded) != string(plaintext) {
		t.Fatalf("Decrypt() = %q, %v", decoded, err)
	}
	if _, err := cipher.Decrypt(ciphertext, []byte("system-2")); err == nil {
		t.Fatal("cipher accepted incorrect associated data")
	}
}
