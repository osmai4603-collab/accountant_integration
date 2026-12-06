# سجل القرار والتنفيذ — `P4-01`

- **المهمة:** `P4-01` — إعادة المحاولة و`DLQ`
- **المرحلة:** `P4`
- **تاريخ الإتمام:** 2026-12-02
- **الحالة عند الإغلاق:** منفذة
- **البيئة:** PostgreSQL محلي مع مخططات اختبار معزولة.

## التنفيذ

- نُفذت سياسة exponential `Full Jitter` بسقف زمني وعدد محاولات، وميزانية إعادة محاولة وقاطع دائرة آمن للتزامن داخل `internal/reliability`.
- رُبط `Processor` بتوجيه الإخفاقات العابرة إلى `RETRY_WAIT`، وإخفاقات التحقق والرفض المحاسبي إلى حالات نهائية دون إعادة إرسال آلي.
- تُسجل محاولات المعالجة وبيانات الفشل وسجل المحاولات في `dead_letter_events` ضمن معاملة انتقال الحالة. يمنع trigger الحذف الفيزيائي لسجل DLQ.
- فصل عداد المحاولات الإجمالي عن `retry_attempt` لضبط سياسة إعادة المحاولة بدقة.

## أدلة القبول

| المعيار | الدليل | النتيجة |
| --- | --- | --- |
| حدود Full Jitter والتدرج والسقف | `TestRetryPolicyFullJitterAndCaps` | محقق |
| حد ميزانية retry وسلامة التزامن | `TestRetryBudgetLimitsRetriesPerWindow` و`TestRetryBudgetIsConcurrencySafe` | محقق |
| فتح Circuit Breaker ثم half-open probe وحيد | `TestCircuitBreakerOpensAndAllowsSingleHalfOpenProbe` | محقق |
| العزل بعد استنفاد المحاولات مع تاريخ المحاولات | `TestP4RetryExhaustionWritesCompleteDLQAndTransactionalOutbox` | محقق على PostgreSQL |
| لا إعادة آلية لـ `VALIDATION_FAILED` أو `ENGINE_REJECTED` | `TestP4ValidationAndEngineRejectionNeverRetryAutomatically` | محقق على PostgreSQL |
| منع حذف DLQ | محاولة `DELETE` داخل اختبار P4 التكاملي | مرفوضة من قاعدة البيانات |

## الملفات والتنفيذ

- `internal/reliability/retry.go`, `internal/reliability/dlq.go`
- `internal/orchestration/processor.go`
- `internal/persistence/postgres/ingestion/lifecycle_store.go`, `internal/persistence/postgres/dlq_store.go`
- `migrations/000003_p4_reliability_governance.up.sql` ونسخة التراجع.

نجح `go test ./... -count=1` مع DSNs PostgreSQL ونجح `go build ./...`.

## حدود التشغيل

`RetryBudget` و`CircuitBreaker` يحتفظان بالحالة داخل كل عملية عامل؛ لا يتشاركان العداد بين نسخ العامل. سجل المحاولات وعدادات الحدث نفسها دائمة في PostgreSQL.
