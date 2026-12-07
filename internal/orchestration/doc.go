// Package orchestration belongs to the accountant-integration modular monolith (§5, §15).
//
// Phase P2 compatibility: the legacy P2 event pipeline remains available while
// UFIS event migration completes. New orchestration code should prefer UFIS;
// the P2 path is scheduled for gradual retirement after all event types migrate.
package orchestration
