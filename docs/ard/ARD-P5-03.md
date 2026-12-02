# `ARD-P5-03` — توسيع العقود وحالات `FSM` لدعم `0 / 1 / N`

- **المهمة:** `P5-03`
- **المرحلة:** `P5`
- **تاريخ الإتمام:** 2026-12-03
- **الحالة عند الإغلاق:** منفذة
- **Commit:** غير متاح؛ لم يُنشأ commit ضمن طلب التنفيذ.
- **الفرع/بيئة التنفيذ:** `main`، Go `1.26.3`، PostgreSQL 18.6 محلياً.
- **الاعتماد:** `P5-01`، `P5-02`، و`ADQ-02/ADQ-07`.

## 1. ملخص التنفيذ وحدوده

- **الالتزام بنطاق المهمة:** وُسّعت `internal/contracts` بعقود `DerivedFinancialEvent` و`DerivationDecision` و`DerivedEventStatus` والهوية الدلالية، وأُضيفت حالات `NO_FINANCIAL_IMPACT` و`PARTIALLY_POSTED` إلى `EventStatus` و`FSM`.
- **حدود المهمة:** لم تُعدَّل ملفات `migrations/*` ضمن المهمة؛ الهجرة نُفذت في `P5-04`. لم يُضف أي اعتماد على `pgx` أو `sdk.Engine` أو حزم داخلية.
- **التنسيق:** اعتمدت المهمة على مواصفة `P5-02`، ومهّدت لـ`P5-04` عبر مطابقة أسماء الحالات والانتقالات.

## 2. التغييرات

### 2.1 حالات الحدث الأب (`internal/contracts/envelope.go`)

| الحالة | الدلالة | طرفية |
| :--- | :--- | :---: |
| `NO_FINANCIAL_IMPACT` | قرار موثق بعدم وجود أثر مالي | نعم |
| `PARTIALLY_POSTED` | بعض المشتقات المستقلة رُحّلت | لا |

### 2.2 آلة الحالة (`internal/contracts/lifecycle_fsm.go`)

أُضيفت الانتقالات التالية مع الحفاظ على كل الانتقالات السابقة:

- `PROCESSING → NO_FINANCIAL_IMPACT`
- `PROCESSING → PARTIALLY_POSTED`
- `SUBMITTED → PARTIALLY_POSTED`
- `RECONCILIATION_REQUIRED → PARTIALLY_POSTED`
- `PARTIALLY_POSTED → POSTED | RETRY_WAIT | TERMINAL_FAILED | RECONCILIATION_REQUIRED`

`NO_FINANCIAL_IMPACT` طرفية، و`PARTIALLY_POSTED` غير طرفية. الحالات السابقة لم تتغير، ما يحافظ على توافق `P1/P2`.

### 2.3 الهوية الدلالية (`internal/contracts/derived_event.go`)

- `ComputeSubIdempotencyKey` تبني `canonical_json` بإصدار صيغة `ufis-sub-idempotency-v1` ثم `SHA-256` hexadecimal.
- الحقول: `parent_idempotency_key`, `financial_event_code`, `source_line_key`, `semantic_target_key`, `business_discriminator`.
- `DerivedSeq` غير موجود في الصيغة.
- `ValidateDerivedIdentities` تُرجع `ErrDerivationIdentityCollision` عند التكرار، دون إصلاح صامت.

### 2.4 قرار الاشتقاق

- `DerivationOutcome`: `NO_FINANCIAL_IMPACT` / `SINGLE_DERIVATION` / `MULTIPLE_DERIVATIONS`.
- `DerivationDecision.Validate` يفرض:
  - `RuleID` و`RuleVersion` و`ReasonCode` و`KnowledgeReleaseID` غير فارغة.
  - `NO_FINANCIAL_IMPACT` مع `DerivedCount = 0` و`SubIdempotencyKey` فارغ.
  - `SINGLE_DERIVATION` مع `DerivedCount = 1` ومفتاح فرعي غير فارغ.
  - `MULTIPLE_DERIVATIONS` مع `DerivedCount >= 2`.
- `DerivedFinancialEvent.Validate` يفرض تطابق `SubIdempotencyKey` مع الصيغة، ووجود الإصدارات الخمسة ومراجع القاعدة والقرار، وعدم فراغ الحقول الدلالية (`FinancialEventCode`, `SourceLineKey`, `SemanticTargetKey`)، وتطابق `Currency` مع عملة `Amount`، وصحة دقة المبلغ، وعدم صفرية `OccurredAt`/`EffectiveAt`، ومنع العكس الذاتي. وتفرض قاعدة البيانات القيود المكافئة في `000004`.

## 3. أدلة القبول

| المعيار | الدليل | النتيجة |
| :--- | :--- | :--- |
| نجاح `go test ./internal/contracts/...` | `ok github.com/osmai4603-collab/accountant_integration/internal/contracts` | ناجح |
| ثبات الهوية عند تغيّر الترتيب | `TestDerivedIdentityIsStableAcrossOrder` و`TestComputeSubIdempotencyKeyIgnoresDerivedSeq` | ناجح |
| فشل التصادم المغلق | `TestDerivedIdentityCollisionFailsClosed` | `ErrDerivationIdentityCollision` |
| منع `NO_FINANCIAL_IMPACT` بلا دليل | `TestDerivationDecisionRequiresEvidenceForNoImpact` | مرفوض |
| صحة cardinality | `TestDerivationDecisionCardinality` | مرفوض/مقبول حسب الشكل |
| انتقالات `FSM` الجديدة | `TestUFISLifecycleStates` | ناجح |
| بقاء اختبارات `P1/P2` | `TestLifecycleTransitions`, `TestLifecycleRejectsUnknownStatuses`, `TestLifecycleTerminalStatuses`, واختبارات `Money` | ناجحة |
| خلو العقود من تبعيات البنية التحتية | `go list -deps ./internal/contracts` لا يُظهر `pgx` أو `sdk.Engine` أو حزماً داخلية؛ الاعتماد الخارجي الوحيد هو `shopspring/decimal` الموروث من `P1` | متحقق |
| تطابق الحالات مع SQL | أسماء الحالات والانتقالات مطابقة لهجرة `000004` (اختُبرت في `P5-04`) | متحقق |

## 4. الملفات

- `internal/contracts/envelope.go` (حالات جديدة).
- `internal/contracts/lifecycle_fsm.go` (انتقالات جديدة).
- `internal/contracts/lifecycle_fsm_test.go` (اختبارات الحالات الجديدة).
- `internal/contracts/derived_event.go` (عقود وهوية وتحقق — جديد).
- `internal/contracts/derived_event_test.go` (اختبارات — جديد).

## 5. ملاحظات

- لم يُغيَّر أي توقيع عام قائم؛ التوسيع إضافي (`Backward Transitive`).
- `DerivedEventStatus` منفصل عن `EventStatus` حتى لا تُحمَّل حالة الأب معاني المشتق.
- لا توجد أسرار أو مفاتيح في الكود أو الاختبارات.
