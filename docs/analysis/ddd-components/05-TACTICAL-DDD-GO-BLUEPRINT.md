# المخطط التنفيذي لـ DDD التكتيكي الانتقائي بلغة Go (`20–30% Tactical DDD`)

توضح هذه الوثيقة كيفية ترجمة التصميم الاستراتيجي (100%) إلى شيفرة Go نظيفة ومباشرة بالاعتماد على **20–30% فقط من DDD التكتيكي**:

1. **كائنات القيمة (`Value Objects`)**
2. **آلة الحالة المنضبطة لدورة حياة الحدث (`Disciplined State Machine`)**
3. **المنافذ والمحولات (`Ports & Adapters`)**
مع كتابة بقية التدفقات بأسلوب **Go المباشر والواضح** (`struct` + دوال واضحة + إرجاع `error` صريح) دون أي تعقيد مصطنع.

---

## 1. ما الذي نأخذه وما الذي نتركه في Go؟

| النمط التكتيكي (من `ddd-study-ar.md`) | القرار في `accountant_integration` | السبب الهندسي في Go |
| :--- | :---: | :--- |
| **Value Objects** | **مُعتمد (أساسي)** | يمنع *Primitive Obsession* (`float64` للنقود، `string` سائب للعملة أو مفتاح الترتيب أو رمز التسييج) ويحصر ثوابت التحقق في نوع غير قابل للتعديل. |
| **State Machine (FSM)** | **مُعتمد (أساسي)** | يضبط دورة حياة الحدث ويمنع القفز على الحالات أو الكتابة الفوقية المتزامنة (`CAS + FencingToken`). |
| **Ports & Adapters (Hexagonal)** | **مُعتمد (أساسي)** | يعزل `contracts` ومنطق التأهيل والتنسيق عن PostgreSQL وHTTP و`accountant_engine/pkg/sdk`. |
| **Aggregates & Aggregate Roots** | **مبسط جداً (بدون هرميات)** | الحدث الموحد وبيانات `Inbox` تُدار كسجلات واضحة بتحديث شرطي (`CAS`)؛ لا حاجة لعناقيد كائنات معقدة في الذاكرة. |
| **Domain Event Bus (In-Process)** | **مرفوض (غير مبرر)** | التدفق داخل `cmd/worker` خطي ومحكوم عبر `Process Manager` صريح؛ استخدام Event Bus داخلي يشتت التتبع بلا فائدة. |
| **Abstract Factories / Generic Repo** | **مرفوض (مبالغة)** | استبدالها بدوال `New...(...)` ومنافذ مخازن محددة الغرض (`InboxStore`, `LifecycleStore`) واضحة ومباشرة. |

---

## 2. إسقاط السياقات والمكونات على حزم Go الفعلية (`internal/*`)

تتطابق المكونات العشرة مع هيكل حزم `internal/` القائم في المشروع مع فرض **قاعدة الاعتماد للداخل**:

| المكون في المواصفة | السياق الفرعي | الحزمة في `internal/` | ما تملكه الحزمة (المسموح) | المحظور استيراده |
| :--- | :--- | :--- | :--- | :--- |
| `2.3` العقود الموحدة | النواة المشتركة | `internal/contracts` | `Money`, `EventEnvelope`, `EconomicEvent`, `EventStatus`, FSM `CanTransition` | **كل الحزم الأخرى** (صفر تبعيات داخلية) |
| `2.1` الموصلات | الحافة والمداخل | `internal/connectors` | قراءة البايتات الخام، التحقق التشفيري، `RawInboundMessage` | `ingestion`, `normalization`, `engine/gateway`, `postgres` |
| `2.2` الاستيعاب | بوابة الدخول | `internal/ingestion` | `InboundPort`, `InboundMessage`, `InboxStore`, حفظ ذري + منع تكرار + `202` | `connectors`, `normalization`, `validation`, `engine/gateway` |
| `2.4` التطبيع | التأهيل الاقتصادي | `internal/normalization` | `Normalizer` + `TransformerRegistry` بالإصدار | `connectors`, `identity`, `engine/gateway` |
| `2.5` التحقق | التأهيل الاقتصادي | `internal/validation` | `Validator` + `Notification` (`RFC 9457` + `JSON Pointer`) | `engine/gateway`, حالة المحرك أو الدفاتر |
| `2.6` الهوية والتوجيه والربط | التأهيل الاقتصادي | `internal/identity`, `internal/routing`, `internal/mapping` | حل `TenantContext`، `RoutingSlip`، خرائط `Effective-Dated` + تثبيت النسخة؛ يستخدم `mapping` عقد `engine/port` لإخراج أوامر الإرسال | `connectors`, `accounting_engine`, `engine/gateway` |
| `2.7` تنسيق دورة الحياة | التنسيق | `internal/orchestration` | `Worker` / `ProcessManager`، `Lease + FencingToken`، `Sequential Convoy`؛ يستهلك واجهات `engine/port` | `postgres` مباشرة (عبر Port)، `pkg/sdk`, `engine/gateway` |
| `2.8` بوابة المحرك | **ACL الصادر** | `internal/engine/gateway` | تنفذ واجهات `engine/port`؛ **الوحيدة** التي تستورد `accounting_engine/pkg/sdk` و`pkg/api/v1` و`pkg/spi` | منطق `Retry/Backoff` أو التطبيع القطاعي |
| عقد منفذ الإرسال | منفذ المحرك المجرد | `internal/engine/port` | `EngineCommand`, `DraftLine`, `EngineResult`, الحالات، أخطاء المنفذ، `EngineGateway`, `ReversalGateway` | SDK المحرك، تخزين المحرك، `engine/gateway` |
| `2.9` الاعتمادية والاسترداد | الاعتمادية | `internal/reliability` | `Full Jitter`, `RetryBudget`, `DLQ`, `Check-Before-Replay`, `Outbox` عبر عقد `engine/port` | تعديل قيود المحرك أو حذف `DLQ`, `engine/gateway` |
| `2.10` المطابقة والأمن والتحكم | الرقابة (`Control Plane`) | `internal/reconciliation`, `internal/security` | مطابقة ثلاثية، `RBAC/SoD`, `Append-Only Audit`, `Log Redaction` | الاتصال المباشر بالمحرك لتعديل سياساته |
| محول التخزين | البنية التحتية | `internal/persistence/postgres` | تنفيذ منافذ `InboxStore`, `LifecycleStore`, `OutboxStore`, `MappingStore`؛ يقرأ أوامر UFIS المخزنة عبر `engine/port` | أي منطق أعمال أو قواعد محاسبية، `engine/gateway` |

> **حد تحويل عقد الاستقبال:** `internal/connectors` يملك `RawInboundMessage` (بيانات الحافة وسياق التحقق)، و`internal/ingestion` يملك `InboundMessage` (المدخل الثابت بعد التحقق). التحويل بينهما مسؤولية حدود التطبيق في `cmd/api` و`cmd/worker`؛ لذلك تُمنع تبعية `internal/ingestion` على `internal/connectors`، ويبقى `connectors.AcceptFunc` عقداً عاماً في إطار الموصلات لا يعرف حفظ `Inbox`. راجع [ADR-002](../../ard/ADR-002.md).

> **حد عقد إرسال المحرك:** `EngineCommand` و`DraftLine` و`EngineResult` أنواع منفذ إرسال وليست عقود أعمال أو أنواع SDK؛ تملكها `internal/engine/port` مع حالاتها وأخطائها وواجهات الإرسال والتعويض. `internal/contracts` يبقى مالكاً لعقود الأعمال والحدث الموحد فقط. تستورد حزم التطبيق المنفذ، بينما تنفذ `internal/engine/gateway` واجهاته وتحتفظ وحدها باعتماد SDK وتخزين المحرك.

---

## 3. نماذج الشيفرة التكتيكية المختارة (20–30% DDD بأسلوب Go)

### 3.1 كائنات القيمة (`Value Objects`) — مثال `Money` و`OrderingKey`

```go
// internal/contracts/money.go (مبني على الموجود في economic_event.go)
package contracts

import (
 "errors"
 "fmt"
 "strings"

 "github.com/shopspring/decimal"
)

var ErrCurrencyMismatch = errors.New("contracts: currency mismatch")

// NewMoney ينشئ كائن قيمة نقدي غير قابل للتعديل مع التحقق من رمز ISO 4217.
func NewMoney(amount decimal.Decimal, currency string) (Money, error) {
 code := strings.ToUpper(strings.TrimSpace(currency))
 if len(code) != 3 {
  return Money{}, fmt.Errorf("contracts: invalid ISO 4217 currency %q", currency)
 }
 return Money{Amount: amount, Currency: code}, nil
}

// Add تجمع مبلغين من نفس العملة وتمنع خلط العملات صمتاً.
func (m Money) Add(other Money) (Money, error) {
 if m.Currency != other.Currency {
  return Money{}, fmt.Errorf("%w: %s vs %s", ErrCurrencyMismatch, m.Currency, other.Currency)
 }
 return Money{Amount: m.Amount.Add(other.Amount), Currency: m.Currency}, nil
}
```

### 3.2 آلة الحالة المنضبطة (`Disciplined State Machine`) في `contracts`

```go
// internal/contracts/lifecycle_fsm.go
package contracts

import "fmt"

var allowedTransitions = map[EventStatus]map[EventStatus]bool{
 StatusReceived: {
  StatusAccepted: true,
  StatusRejected: true,
 },
 StatusAccepted: {
  StatusQueued: true,
 },
 StatusQueued: {
  StatusProcessing: true,
 },
 StatusProcessing: {
  StatusSubmitted:      true,
  StatusTerminalFailed: true,
 },
 StatusSubmitted: {
  StatusPosted:                 true,
  StatusRetryWait:              true,
  StatusReconciliationRequired: true,
  StatusEngineRejected:         true,
 },
 StatusRetryWait: {
  StatusProcessing:     true,
  StatusTerminalFailed: true,
 },
 StatusReconciliationRequired: {
  StatusPosted:         true,
  StatusRetryWait:      true,
  StatusEngineRejected: true,
 },
 StatusTerminalFailed: {
  StatusQueued: true, // Replay مصرح به فقط
 },
 StatusEngineRejected: {
  StatusQueued: true, // Replay بعد معالجة السبب
 },
}

// CanTransition تتحقق حتمياً من قانونية الانتقال بين حالتين.
func CanTransition(from, to EventStatus) bool {
 if from == to {
  return true // Idempotent transition guard
 }
 next, ok := allowedTransitions[from]
 return ok && next[to]
}

// ValidateTransition تُرجع خطأً صريحاً عند محاولة القفز على مراحل دورة الحياة.
func ValidateTransition(from, to EventStatus) error {
 if !CanTransition(from, to) {
  return fmt.Errorf("contracts: invalid lifecycle transition %s -> %s", from, to)
 }
 return nil
}
```

### 3.3 المنافذ (`Ports`) والتدفق المباشر في Go (`Direct Orchestration Flow`)

بدلاً من بناء هياكل معقدة، يعرّف المنسق منافذه الصغيرة (`Small Go Interfaces`) ويقود التدفق بدالة واضحة ومقروءة:

```go
// internal/orchestration/ports.go
package orchestration

import (
 "context"

 "github.com/osmai4603-collab/accountant_integration/internal/contracts"
 "github.com/osmai4603-collab/accountant_integration/internal/engine/port"
)

type LifecycleStore interface {
 ClaimNext(ctx context.Context, workerID string) (*ClaimedEvent, error)
 Transition(ctx context.Context, cmd TransitionCommand) error // يفرض CAS + FencingToken
}

type Normalizer interface {
 Normalize(ctx context.Context, env contracts.EventEnvelope) (contracts.EconomicEvent, error)
}

type Validator interface {
 Validate(ctx context.Context, ev contracts.EconomicEvent) error // يُرجع Notification report عند الفشل
}

type ContextMapper interface {
 ResolveAndMap(ctx context.Context, ev contracts.EconomicEvent) (port.EngineCommand, error)
}
```

```go
// internal/orchestration/processor.go — أسلوب Go المباشر والواضح دون تعقيد مصطنع
func (p *Processor) ProcessOne(ctx context.Context, item *ClaimedEvent) error {
 ev, err := p.normalizer.Normalize(ctx, item.Envelope)
 if err != nil {
  return p.quarantine(ctx, item, "NORMALIZATION_FAILED", err)
 }

 if err := p.validator.Validate(ctx, ev); err != nil {
  return p.quarantine(ctx, item, "VALIDATION_FAILED", err)
 }

 cmd, err := p.mapper.ResolveAndMap(ctx, ev)
 if err != nil {
  return p.quarantine(ctx, item, "IDENTITY_OR_MAPPING_FAILED", err)
 }

 // 1. تثبيت الانتقال إلى SUBMITTED قبل نداء المحرك (In-Flight)
 if err := p.transition(ctx, item, contracts.StatusSubmitted, ""); err != nil {
  return err
 }

 // 2. تسليم لبوابة المحرك (ACL)
 res, err := p.gateway.Submit(ctx, cmd)
 if err != nil && res.Status == "" {
  // نتيجة مجهولة / انقطاع مهلة -> تبقى بانتظار الاسترجاع (GetStatus)
  return p.transition(ctx, item, contracts.StatusReconciliationRequired, err.Error())
 }

 // 3. تحديث الحالة بالنتيجة المؤكدة المصنفة فقط
 switch res.Status {
 case port.StatusPosted:
  return p.transition(ctx, item, contracts.StatusPosted, res.EntryID)
 case port.StatusEngineRejected:
  return p.transition(ctx, item, contracts.StatusEngineRejected, res.Message)
 case port.StatusRetryableFailure:
  return p.scheduleRetry(ctx, item, res.Message)
 default:
  return p.transition(ctx, item, contracts.StatusReconciliationRequired, res.Message)
 }
}
```

---

## 4. قائمة تحقق الجاهزية قبل كتابة الكود

- [x] **DDD الاستراتيجي (100%):** السياقات المحدودة، خريطة السياقات، `ACL` المزدوج، واللغة المشتركة موثقة ومربوطة بحزم `internal/*`.
- [x] **قواعد العمل لكل نطاق رئيسي وفرعي:** جميع القواعد (`BR-CONN`, `BR-ING`, `BR-CC`, `BR-NORM`, `BR-VAL`, `BR-IRM`, `BR-ORCH`, `BR-GW`, `BR-REL`, `BR-GOV`) مصنفة ومؤصلة.
- [x] **DDD التكتيكي الانتقائي (20–30%):** محصور في `Value Objects` و`State Machine` و`Ports & Adapters` مع تدفق Go مباشر وواضح.
