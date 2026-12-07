# الخطة التنفيذية الشاملة لمعالجة المشكلة المعمارية `ARCH-006`

> [!NOTE]
> **وثيقة مؤرشفة:** خطة تاريخية لمعالجة `ARCH-006`. لا تمثل دليل إغلاق أو حالة تنفيذ قيد التشغيل؛ انظر [سجلات ARD](../../ard/) و[حالة المشروع](../../../CURRENT_PROJECT_STATUS.md).

> **المشكلة المستهدفة:** `ARCH-006` — اختلاط مسؤولية النقل (`net/http`) مع حزمة `internal/reliability` وارتفاع الترابط الصادر والتشابك الداخلي في `internal/orchestration`  
> **المرجع:** [ARCHITECTURE_AUDIT_REPORT_AR.md](./ARCHITECTURE_AUDIT_REPORT_AR.md) (القسم 7 — `ARCH-006`، والقسم 6 و9 و16)  
> **الوثيقة المعمارية المرجعية:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)  
> **التنسيق مع الخطط السابقة:** [ARCH-001](./ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md)..[ARCH-005](./ARCH_005_REMEDIATION_EXECUTION_PLAN_AR.md)  
> **المراجعة المرجعية للشيفرة:** الالتزام `20d7588` (فرع `main`)  
> **تاريخ الإعداد:** `2026-12-07`  
> **النطاق:** معالجة `ARCH-006` حصراً مع الحفاظ التام على التوافق مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وخطط `ARCH-001`..`ARCH-005`.

---

## 1. تشخيص المشكلة وحصر الدليل في الشيفرة

ينقسم `ARCH-006` إلى **شقين متمايزين**:

1. **اختلاط مسؤولية النقل (`net/http`) وSSRF في `internal/reliability`:**
   - في `internal/reliability/outbox.go:47-94`، يعتمد `OutboxRelay` على الواجهتين المجردتين `OutboxPublisher` و`OutboxSigner` ولا يحتاج إلى `net/http` أو `netguard`.
   - لكن الأسطر `96-211` من نفس الملف تضع التنفيذ المادي `SigningPublisher` (الذي يستورد `net/http`, `net/netip`, `net/url`, `io`, `crypto/hmac`, `internal/netguard`) داخل حزمة `internal/reliability`.
   - المستدعون الفعليون: `cmd/worker/bootstrap.go:157-164`، و`internal/reliability/outbox_test.go:57-165`، و`tests/integration/p4_reliability_governance_test.go:289`.
2. **التشابك الداخلي بين مساري `P2` و`UFIS (P6)` في `internal/orchestration` (`Ce = 11`, `I = 0.73`):**
   - تصف مواصفة `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` (§2.9، سطر `191`) ارتفاع `Ce = 11` في `orchestration` بأنه **اقتران صادر مقصود (Intentional High Fan-Out)** لكونه المنسّق المركزي.
   - غير أن الفحص الفعلي يظهر أن `Processor` (`internal/orchestration/processor.go:81-82,174-182`) يتشابك مباشرةً مع النوع الملموس `*UFISProcessor`، ما يربط مسار `P2` القديم ومسار `UFIS` معاً داخل بنية واحدة ويصعّب عزل أو إزالة مسار `P2` مستقبلاً.

---

## 2. التوافق مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وخطط `ARCH-001`..`ARCH-005`

| الموضع / المكون | علاقته بـ `ARCH-001`..`ARCH-005` | تصميم `ARCH-006` المتوافق | التوافق مع المواصفة المعمارية |
| --- | --- | --- | --- |
| `internal/reliability` | `ARCH-001` و`ARCH-002` يعدلان `replay.go` فقط (لا يمسان `outbox.go`) | إخراج `SigningPublisher` من `internal/reliability` إلى محوّل نقل خارجي `internal/outboxhttp` (المستوى 4) | ينخفض `Ce` لـ `reliability` من `4` إلى `3` (تخرج `netguard` و`net/http`)، ونحدّث §2.11 و§5 في المواصفة |
| `cmd/worker/bootstrap.go` | `ARCH-001` يبقي `gateway.OpenRuntime`؛ `ARCH-002` يمر عبر `ClaimPolicy`/نية الآثار | تغيير سطر `157` لاستيراد `outboxhttp.NewSigningPublisherWithPolicy` | يطابق `§2.13` (`cmd/worker` نقطة تركيب المستوى 4) |
| `internal/orchestration` | `ARCH-002` و`ARCH-005` يتعاملان مع `EventTransition` و`ClaimPolicy` | فصل `Processor` عن `*UFISProcessor` عبر واجهة `UFISPipeline` (استراتيجية حقن تبعية داخلية) دون تغيير العقود الخارجية مع `LifecycleStore` | يحافظ على `§2.9` دون كسر `ARCH-002` أو `ARCH-005` |
| `tests/contract/architecture_boundaries_test.go` | قواعد `ARCH-001`..`ARCH-005` | إضافة قاعدة تمنع `internal/reliability` من استيراد `net/http` أو `internal/netguard` | متكامل في نفس جدول القواعد |

---

## 3. خارطة التنفيذ المرحلية (Phased Execution Plan)

---

### المرحلة 1: فصل محوّل النقل HTTP (`SigningPublisher`) عن `internal/reliability`

- **الجهد التقديري:** `XS`
- **المخاطر:** منخفضة جداً (تغيير مسار الحزمة فقط دون تغيير منطق التوقيع أو SSRF)

#### الخطوات التنفيذية

1. **إنشاء محوّل النقل `internal/outboxhttp/publisher.go` (المستوى 4):**
   - نقل `SigningPublisher`, `SigningPublisherPolicy`, `NewSigningPublisher`, `NewSigningPublisherWithPolicy`, `normalizeAllowedHost` من `internal/reliability/outbox.go:96-211` إلى `internal/outboxhttp/publisher.go`.
   - تتولى `internal/outboxhttp` تنفيذ واجهتي `reliability.OutboxPublisher` و`reliability.OutboxSigner` المعرفتين في `internal/reliability/outbox.go:39-45`.
   - نقل اختبارات `SigningPublisher` من `internal/reliability/outbox_test.go:54-180` إلى `internal/outboxhttp/publisher_test.go`، مع إبقاء اختبارات `OutboxRelay` النقية في `internal/reliability/outbox_test.go`.
2. **تحديث المستدعين:**
   - في `cmd/worker/bootstrap.go:157-164`: استبدال `reliability.NewSigningPublisherWithPolicy` و`reliability.SigningPublisherPolicy` بـ `outboxhttp.NewSigningPublisherWithPolicy` و`outboxhttp.Policy` (أو `SigningPublisherPolicy`).
   - في `tests/integration/p4_reliability_governance_test.go:289`: تحديث الاستيراد إلى `outboxhttp.NewSigningPublisher`.
3. **تنظيف `internal/reliability/outbox.go`:**
   - إزالة استيرادات `net/http`, `net/netip`, `net/url`, `io`, `crypto/hmac`, `crypto/sha256`, `encoding/hex`, `internal/netguard` من `internal/reliability/outbox.go`.

#### معيار التحقق للمرحلة 1

- خلو `internal/reliability` تماماً من استيراد `net/http` و`internal/netguard`.
- نجاح `go test -race -count=1 ./internal/reliability ./internal/outboxhttp ./cmd/worker ./tests/integration`.

---

### المرحلة 2: فك التشابك الداخلي بين `Processor` و`UFISProcessor` في `internal/orchestration`

- **الجهد التقديري:** `S`
- **المخاطر:** منخفضة (تحسين داخلي داخل `internal/orchestration` مع الإبقاء على `ProcessorOptions` متوافقاً)

#### الخطوات التنفيذية

1. **تعريف واجهة `ClaimedPipeline` (أو `UFISHandler`) داخل `internal/orchestration`:**
   - بدلاً من ربط `Processor` بالمؤشر الملموس `*UFISProcessor` (`processor.go:81,92`)، يُعرَّف عقد صغير:

     ```go
     type UFISHandler interface {
         ShouldProcess(ctx context.Context, item WorkItem, eventTypes map[string]struct{}) (bool, error)
         ProcessClaimed(ctx context.Context, item WorkItem) error
     }
     ```

   - يتيح ذلك استبدال أو اختبار `Processor` بمعزل تام عن مسار `UFIS` (وإيقاف مسار `P2` مستقبلاً دون تعديل `UFISProcessor`).
2. **توحيد آلية `CircuitBreaker` / `RetryBudget` المشتركة:**
   - استخراج دالة/بنية مساعدة داخلية موحدة لتسجيل قرارات `RetryBudget` و`CircuitBreaker` بين `processor_engine.go` و`ufis_posting.go` لإزالة التكرار وتسهيل القراءة.

#### معيار التحقق للمرحلة 2

- نجاح `go test -race -count=1 ./internal/orchestration/...` دون أي تغيير في سلوك `Processor` أو `UFISProcessor`.

---

### المرحلة 3: تحديث المواصفة المعمارية وتثبيت الحدود في CI

- **الجهد التقديري:** `XS`
- **المخاطر:** منخفضة

#### الخطوات التنفيذية

1. **تحديث `docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md`:**
   - في **§2.11 (`internal/reliability`، سطر `232`)** و**§5 (سطر `403`)**: إزالة `internal/netguard` من اعتماديات `internal/reliability` (لتقتصر على `contracts`, `engine/port`, `tracecontext`).
   - في **§2.13** و**§5**: إضافة `internal/outboxhttp` ضمن محوّلات المستوى 4 المسؤولة عن تسليم HTTP الموقَّع والمحمي بـ `netguard`.
2. **تحديث `tests/contract/architecture_boundaries_test.go`:**
   - إضافة قاعدة تمنع `internal/reliability` من استيراد `net/http` أو `internal/netguard` (متكاملة مع قواعد `ARCH-001`..`ARCH-005`).

#### قائمة التحقق النهائية (Verification Checklist)

- [ ] `go vet ./...` و`go build ./...`
- [ ] `go test -race -count=1 ./internal/reliability ./internal/outboxhttp ./internal/orchestration ./cmd/worker ./tests/contract`
- [ ] `go test -race -count=1 ./tests/integration` (مع PostgreSQL 16)
- [ ] `python3 scripts/check_docs_links.py`
- [ ] التحقق عبر `go list -json ./cmd/... ./internal/...` من انخفاض `Ce` لحزمة `internal/reliability` إلى `3`.
