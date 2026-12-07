package orchestration

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/osmai4603-collab/accountant_integration/internal/contracts"
	"github.com/osmai4603-collab/accountant_integration/internal/rules"
)

func (p *UFISProcessor) fail(ctx context.Context, item WorkItem, code, class, message string) error {
	_, err := p.lifecycle.Transition(ctx, EventTransition{EventID: item.Envelope.EventID, From: item.Status,
		To: contracts.StatusTerminalFailed, ExpectedVersion: item.Version, FencingToken: item.FencingToken,
		AttemptCount: item.AttemptCount, FailureCode: code, FailureClass: class, FailureMessage: message,
		RecordAttempt: false, RecordSubmission: false})
	return err
}

func (p *UFISProcessor) transition(ctx context.Context, item WorkItem, to contracts.EventStatus, code, class, message string) error {
	_, err := p.lifecycle.Transition(ctx, EventTransition{EventID: item.Envelope.EventID, From: item.Status, To: to,
		ExpectedVersion: item.Version, FencingToken: item.FencingToken, AttemptCount: item.AttemptCount,
		FailureCode: code, FailureClass: class, FailureMessage: message,
		RecordAttempt: false, RecordSubmission: false})
	return err
}

func ruleEvaluationContract(event contracts.DerivedFinancialEvent, evaluation rules.Evaluation) (contracts.RuleEvaluation, error) {
	if !evaluation.Outcome.Valid() || strings.TrimSpace(evaluation.RuleID) == "" || strings.TrimSpace(evaluation.RuleVersion) == "" ||
		strings.TrimSpace(evaluation.KnowledgeReleaseID) == "" || evaluation.RuleID != event.RuleID ||
		evaluation.RuleVersion != event.RuleVersion || evaluation.KnowledgeReleaseID != event.KnowledgeReleaseID {
		return contracts.RuleEvaluation{}, errors.New("orchestration: rule evaluator returned incomplete pinned evidence")
	}
	return contracts.RuleEvaluation{ID: uuid.NewSHA1(uuid.NameSpaceURL, []byte("ufis-rule-evaluation-v1:"+event.DerivedEventID)).String(),
		DerivedEventID: event.DerivedEventID, Outcome: string(evaluation.Outcome), ReasonCode: evaluation.ReasonCode,
		RuleID: evaluation.RuleID, RuleVersion: evaluation.RuleVersion, KnowledgeReleaseID: evaluation.KnowledgeReleaseID,
		EventDictionaryVersion: evaluation.EventDictionaryVersion, DataDictionaryVersion: evaluation.DataDictionaryVersion,
		FinancialRulesVersion: evaluation.FinancialRulesVersion, AccountingMappingVersion: evaluation.AccountingMappingVersion,
		ContractSchemaVersion: evaluation.ContractSchemaVersion, MeasuredAmount: evaluation.MeasuredAmount,
		EvaluatedAt: event.EffectiveAt.UTC()}, nil
}

func rulesEvaluationFromContract(event contracts.DerivedFinancialEvent, saved contracts.RuleEvaluation) (rules.Evaluation, error) {
	var evaluation rules.Evaluation
	evaluation.Outcome = rules.Outcome(saved.Outcome)
	if !evaluation.Outcome.Valid() || saved.RuleID == "" || saved.RuleVersion == "" || saved.KnowledgeReleaseID == "" ||
		saved.RuleID != event.RuleID || saved.RuleVersion != event.RuleVersion || saved.KnowledgeReleaseID != event.KnowledgeReleaseID {
		return rules.Evaluation{}, errors.New("orchestration: saved rule evaluation is incomplete")
	}
	evaluation.ReasonCode, evaluation.RuleID, evaluation.RuleVersion = saved.ReasonCode, saved.RuleID, saved.RuleVersion
	evaluation.KnowledgeReleaseID = saved.KnowledgeReleaseID
	evaluation.EventDictionaryVersion, evaluation.DataDictionaryVersion = saved.EventDictionaryVersion, saved.DataDictionaryVersion
	evaluation.FinancialRulesVersion, evaluation.AccountingMappingVersion = saved.FinancialRulesVersion, saved.AccountingMappingVersion
	evaluation.ContractSchemaVersion, evaluation.MeasuredAmount = saved.ContractSchemaVersion, saved.MeasuredAmount
	return evaluation, nil
}

func hasMemberStatus(members []UFISPostingMember, status string) bool {
	for _, member := range members {
		if member.Status == status {
			return true
		}
	}
	return false
}

func nonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func clonePostingSet(set UFISPostingSet) UFISPostingSet {
	set.Members = append([]UFISPostingMember(nil), set.Members...)
	return set
}
