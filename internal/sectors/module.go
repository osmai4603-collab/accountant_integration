package sectors

import (
	"errors"
	"sync"
)

type ValidationPolicy struct {
	RequireLines         bool
	RequireDocument      bool
	RequireCustomer      bool
	ProhibitSupplier     bool
	RequirePositiveTotal bool
}

type UFISRequirements struct {
	Outcome        UFISOutcome
	PostingPolicy  string
	ReversalPolicy string
}

type SectorModule interface {
	SectorID() string
	EventDefinitions() []EventDefinition
	UFISRequirements() map[string]UFISRequirements
}

type ModuleRegistry struct {
	mu      sync.RWMutex
	modules map[string]SectorModule
	events  map[string]EventDefinition
}

func NewModuleRegistry() *ModuleRegistry {
	return &ModuleRegistry{
		modules: make(map[string]SectorModule),
		events:  make(map[string]EventDefinition),
	}
}

func (r *ModuleRegistry) Register(module SectorModule) error {
	if r == nil || module == nil || module.SectorID() == "" {
		return errors.New("sectors: module and sector ID are required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	sectorID := module.SectorID()
	if _, exists := r.modules[sectorID]; exists {
		return errors.New("sectors: module already registered: " + sectorID)
	}
	for _, event := range module.EventDefinitions() {
		if event.EventType == "" {
			return errors.New("sectors: event type is required")
		}
		if _, exists := r.events[event.EventType]; exists {
			return errors.New("sectors: event type already registered: " + event.EventType)
		}
	}
	r.modules[sectorID] = module
	for _, event := range module.EventDefinitions() {
		r.events[event.EventType] = event
	}
	return nil
}

func (r *ModuleRegistry) Lookup(eventType string) (EventDefinition, bool) {
	if r == nil {
		return EventDefinition{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	event, ok := r.events[eventType]
	return event, ok
}

func (r *ModuleRegistry) All() []SectorDefinition {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]SectorDefinition, 0, len(r.modules))
	for sectorID, module := range r.modules {
		result = append(result, SectorDefinition{SectorID: sectorID, Events: module.EventDefinitions()})
	}
	return result
}

func NewDefaultModuleRegistry() (*ModuleRegistry, error) {
	registry := NewModuleRegistry()
	if err := registry.Register(NewSalesModule()); err != nil {
		return nil, err
	}
	return registry, nil
}
