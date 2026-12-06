package normalization

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
)

var (
	ErrMissingTransformer         = errors.New("normalization: missing transformer")
	ErrUnsupportedContractVersion = errors.New("normalization: unsupported contract version")
)

type TransformerKey struct {
	SourceSystem  string
	EventType     string
	SchemaVersion string
}

type Normalizer interface {
	Normalize(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error)
}

type Transformer func(context.Context, contracts.EventEnvelope) (contracts.EconomicEvent, error)

type Registry struct {
	mu           sync.RWMutex
	transformers map[TransformerKey]Transformer
}

func NewRegistry() *Registry { return &Registry{transformers: make(map[TransformerKey]Transformer)} }

func NewDefaultRegistry() *Registry {
	return &Registry{transformers: map[TransformerKey]Transformer{
		{SourceSystem: "pos", EventType: "commerce.sale.completed", SchemaVersion: "1.0"}:       normalizeSaleCompleted,
		{SourceSystem: "pos", EventType: "commerce.return.completed", SchemaVersion: "1.0"}:     normalizeReturnCompleted,
		{SourceSystem: "pos", EventType: "commerce.proforma.issued", SchemaVersion: "1.0"}:      normalizeProformaIssued,
		{SourceSystem: "sales", EventType: "sales.order.confirmed", SchemaVersion: "1.0"}:       normalizeSalesSectorEvent,
		{SourceSystem: "sales", EventType: "sales.delivery.completed", SchemaVersion: "1.0"}:    normalizeSalesSectorEvent,
		{SourceSystem: "sales", EventType: "sales.invoice.posted", SchemaVersion: "1.0"}:        normalizeSalesSectorEvent,
		{SourceSystem: "sales", EventType: "sales.credit_note.issued", SchemaVersion: "1.0"}:    normalizeSalesSectorEvent,
		{SourceSystem: "sales", EventType: "sales.debit_note.issued", SchemaVersion: "1.0"}:     normalizeSalesSectorEvent,
		{SourceSystem: "sales", EventType: "sales.advance.received", SchemaVersion: "1.0"}:      normalizeSalesSectorEvent,
		{SourceSystem: "erp", EventType: "procurement.invoice.posted", SchemaVersion: "1.0"}:    normalizeProcurementInvoicePosted,
		{SourceSystem: "wms", EventType: "inventory.movement.posted", SchemaVersion: "1.0"}:     normalizeInventoryMovementPosted,
		{SourceSystem: "mes", EventType: "manufacturing.order.completed", SchemaVersion: "1.0"}: normalizeManufacturingOrderCompleted,
	}}
}

func (r *Registry) Register(key TransformerKey, transformer Transformer) error {
	if r == nil || transformer == nil || key.SourceSystem == "" || key.EventType == "" || key.SchemaVersion == "" {
		return errors.New("normalization: transformer key and implementation are required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.transformers[key]; exists {
		return fmt.Errorf("normalization: transformer already registered for %s/%s/%s", key.SourceSystem, key.EventType, key.SchemaVersion)
	}
	r.transformers[key] = transformer
	return nil
}

func (r *Registry) Normalize(ctx context.Context, envelope contracts.EventEnvelope) (contracts.EconomicEvent, error) {
	if r == nil {
		return contracts.EconomicEvent{}, ErrMissingTransformer
	}
	key := TransformerKey{SourceSystem: envelope.SourceSystem, EventType: envelope.EventType, SchemaVersion: envelope.SchemaVersion}
	r.mu.RLock()
	transformer, ok := r.transformers[key]
	knownType := false
	for registered := range r.transformers {
		if registered.SourceSystem == key.SourceSystem && registered.EventType == key.EventType {
			knownType = true
			break
		}
	}
	r.mu.RUnlock()
	if !ok {
		if knownType {
			return contracts.EconomicEvent{}, ErrUnsupportedContractVersion
		}
		return contracts.EconomicEvent{}, ErrMissingTransformer
	}
	if err := ctx.Err(); err != nil {
		return contracts.EconomicEvent{}, err
	}
	return transformer(ctx, envelope)
}

func cloneMap(source map[string]string) map[string]string {
	if source == nil {
		return nil
	}
	copy := make(map[string]string, len(source))
	for key, value := range source {
		copy[key] = value
	}
	return copy
}
