package connectors

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrFileAlreadyImported  = errors.New("connectors: file has already been imported")
	ErrFileImportInProgress = errors.New("connectors: file import is already in progress")
)

type FileImportStore interface {
	Claim(context.Context, uuid.UUID, string, time.Duration) (uuid.UUID, error)
	Complete(context.Context, uuid.UUID, string, uuid.UUID) error
	Release(context.Context, uuid.UUID, string, uuid.UUID) error
}

type FileRecordMapper func(json.RawMessage) (InboundRecord, error)
type CSVRecordMapper func([]string) (InboundRecord, error)

type BatchFileImporter struct {
	systemID uuid.UUID
	store    FileImportStore
	accept   AcceptFunc
	maxBytes int64
}

func NewBatchFileImporter(systemID uuid.UUID, store FileImportStore, accept AcceptFunc, maxBytes int64) (*BatchFileImporter, error) {
	if systemID == uuid.Nil || store == nil || accept == nil || maxBytes <= 0 {
		return nil, errors.New("connectors: batch importer requires system, store, acceptor, and positive size limit")
	}
	return &BatchFileImporter{systemID: systemID, store: store, accept: accept, maxBytes: maxBytes}, nil
}

func (i *BatchFileImporter) ImportJSONL(ctx context.Context, reader io.Reader, mapper FileRecordMapper) (int, error) {
	if mapper == nil {
		return 0, errors.New("connectors: JSONL mapper is required")
	}
	content, checksum, err := i.readAndCheck(ctx, reader)
	if err != nil {
		return 0, err
	}
	token, err := i.claim(ctx, checksum)
	if err != nil {
		return 0, err
	}
	scanner := bufio.NewScanner(strings.NewReader(string(content)))
	scanner.Buffer(make([]byte, 64*1024), 4<<20)
	records := make([]InboundRecord, 0)
	for line := 1; scanner.Scan(); line++ {
		if ctx.Err() != nil {
			return 0, i.releaseAfterFailure(ctx, checksum, token, ctx.Err())
		}
		raw := json.RawMessage(strings.TrimSpace(scanner.Text()))
		if len(raw) == 0 {
			continue
		}
		if !json.Valid(raw) {
			return 0, i.releaseAfterFailure(ctx, checksum, token, fmt.Errorf("connectors: JSONL line %d is invalid JSON", line))
		}
		record, err := mapper(raw)
		if err != nil {
			return 0, i.releaseAfterFailure(ctx, checksum, token, fmt.Errorf("connectors: map JSONL line %d: %w", line, err))
		}
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil {
		return 0, i.releaseAfterFailure(ctx, checksum, token, fmt.Errorf("connectors: read JSONL file: %w", err))
	}
	return i.acceptFile(ctx, checksum, token, records)
}

func (i *BatchFileImporter) ImportCSV(ctx context.Context, reader io.Reader, mapper CSVRecordMapper) (int, error) {
	if mapper == nil {
		return 0, errors.New("connectors: CSV mapper is required")
	}
	content, checksum, err := i.readAndCheck(ctx, reader)
	if err != nil {
		return 0, err
	}
	token, err := i.claim(ctx, checksum)
	if err != nil {
		return 0, err
	}
	readerCSV := csv.NewReader(strings.NewReader(string(content)))
	readerCSV.FieldsPerRecord = -1
	records := make([]InboundRecord, 0)
	for line := 1; ; line++ {
		if err := ctx.Err(); err != nil {
			return 0, i.releaseAfterFailure(ctx, checksum, token, err)
		}
		fields, err := readerCSV.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, i.releaseAfterFailure(ctx, checksum, token, fmt.Errorf("connectors: read CSV line %d: %w", line, err))
		}
		record, err := mapper(fields)
		if err != nil {
			return 0, i.releaseAfterFailure(ctx, checksum, token, fmt.Errorf("connectors: map CSV line %d: %w", line, err))
		}
		records = append(records, record)
	}
	return i.acceptFile(ctx, checksum, token, records)
}

func (i *BatchFileImporter) readAndCheck(ctx context.Context, reader io.Reader) ([]byte, string, error) {
	if i == nil || i.store == nil || reader == nil {
		return nil, "", errors.New("connectors: batch importer is not configured")
	}
	content, err := io.ReadAll(io.LimitReader(contextReader{ctx: ctx, reader: reader}, i.maxBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("connectors: read import file: %w", err)
	}
	if int64(len(content)) > i.maxBytes {
		return nil, "", errors.New("connectors: import file exceeds configured size limit")
	}
	digest := sha256.Sum256(content)
	return content, hex.EncodeToString(digest[:]), nil
}

func (i *BatchFileImporter) acceptFile(ctx context.Context, checksum string, token uuid.UUID, records []InboundRecord) (int, error) {
	for index, record := range records {
		if strings.TrimSpace(record.Message.SourceSystem) == "" || len(record.Message.Body) == 0 ||
			strings.TrimSpace(record.IdempotencyKey) == "" {
			return index, i.releaseAfterFailure(ctx, checksum, token, fmt.Errorf("connectors: import record %d is incomplete", index))
		}
		if err := i.accept(ctx, record.Message, record.IdempotencyKey); err != nil {
			return index, i.releaseAfterFailure(ctx, checksum, token, fmt.Errorf("connectors: accept import record %d: %w", index, err))
		}
	}
	if err := i.store.Complete(ctx, i.systemID, checksum, token); err != nil {
		return len(records), i.releaseAfterFailure(ctx, checksum, token, fmt.Errorf("connectors: complete file import: %w", err))
	}
	return len(records), nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}

func (i *BatchFileImporter) claim(ctx context.Context, checksum string) (uuid.UUID, error) {
	token, err := i.store.Claim(ctx, i.systemID, checksum, 30*time.Minute)
	if errors.Is(err, ErrFileAlreadyImported) || errors.Is(err, ErrFileImportInProgress) {
		return uuid.Nil, err
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("connectors: claim file checksum: %w", err)
	}
	return token, nil
}

func (i *BatchFileImporter) releaseAfterFailure(ctx context.Context, checksum string, token uuid.UUID, cause error) error {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := i.store.Release(releaseCtx, i.systemID, checksum, token); err != nil {
		return errors.Join(cause, fmt.Errorf("connectors: release failed file claim: %w", err))
	}
	return cause
}
