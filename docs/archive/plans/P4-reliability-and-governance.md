# تفاصيل المرحلة `P4` — التوسع بالاعتمادية والرقابة والتحكم الإداري (`P1–P2`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **المرجع الرئيسي:** [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md)
- **هدف المرحلة:** استكمال قدرات الاعتمادية (`Retry`, `DLQ`, `Replay`, `Outbox`) وقدرات الرقابة والحوكمة (`3-Way Reconciliation`, `cmd/admin`, `RBAC/SoD`, `Append-Only Audit`) فوق المسار العمودي المثبت.
- **الاعتماد على المرحلة السابقة:** لا تبدأ أي مهمة في `P4` قبل اعتماد المرحلة `P3` رسمياً.
- **حالة المرحلة:** معتمدة؛ اكتملت المهام `P4-01` إلى `P4-04` بتاريخ 2026-12-02.
- **تقارير التنفيذ:** [تقرير إتمام P4](../../ard/P4-completion-report.md)، وتقارير [P4-01](../../ard/ARD-P4-01.md)، [P4-02](../../ard/ARD-P4-02.md)، [P4-03](../../ard/ARD-P4-03.md)، [P4-04](../../ard/ARD-P4-04.md).

---

## `P4-01` — محرك إعادة المحاولة (`Full Jitter` + `Retry Budget` + `Circuit Breaker`) وطابور العزل (`DLQ`)

- **المشكلة التي تحلها:** عند وقوع خطأ مؤقت (`RETRYABLE_FAILURE`) أو استنفاد المحاولات أو فشل تحقق نهائي، لا توجد حالياً جدولة تدرج زمني عشوائي أو عزل موثق في `dead_letter_events`.
- **الهدف الذي تحققه:** حصر جميع سياسات إعادة المحاولة في `internal/reliability` مع `Full Jitter` وسقف محاولات وميزانية إعادة محاولة، وعزل الإخفاقات النهائية في `DLQ` دون حذف صامت.
- **نطاق المهمة:**
  - *داخل النطاق:*
    - `internal/reliability/retry.go`: حساب `Full Jitter`, `RetryBudget`, وحالة `CircuitBreaker`.
    - `internal/reliability/dlq.go` + `internal/persistence/postgres/dlq_store.go`: حفظ سجل `dead_letter_events` مع تصنيف العطل وسجل المحاولات الكامل.
    - ربط `internal/orchestration` لتوجيه `RETRYABLE_FAILURE` إلى `RETRY_WAIT` والرفض النهائي/استنفاد السقف إلى `DLQ`.
  - *خارج النطاق:* إعادة المحاولة الآلية للرفض المحاسبي النهائي (`ENGINE_REJECTED` — محظورة بـ `BR-REL-01`).
- **خطوات التنفيذ:**
  1. تنفيذ `RetryPolicy` و`RetryBudget` مع اختبارات وحدة للحدود الزمنية العشوائية.
  2. تنفيذ `DLQStore` في `postgres` مع منع الحذف الفيزيائي.
  3. ربط `Processor` في `orchestration` وكتابة اختبار تكامل لاستنفاد المحاولات والانتقال إلى `TERMINAL_FAILED` + `dead_letter_events`.
- **الاعتماديات:** `P3` (معتمدة).
- **الحالة:** منفذة.
- **سجل التنفيذ:** [ARD-P4-01](../../ard/ARD-P4-01.md).
- **معايير القبول:**
  - [x] إثبات عدم إعادة إرسال أي خطأ `ENGINE_REJECTED` أو `VALIDATION_FAILED` آلياً عبر اختبار PostgreSQL تكاملي.
  - [x] حفظ سجل `dead_letter_events` كاملاً مع السبب وسجل المحاولات عند العزل، ومنع الحذف الفيزيائي.
- **ملاحظة التوازي:** متوازية مع `P4-03`؛ تملك `P4-01` تعديل `internal/reliability/*` و`internal/orchestration/*` و`dlq_store.go`.

---

### `P4-02` — إعادة التشغيل المحكومة (`Check-Before-Replay`) وسجل الصادر المعاملاتي (`Transactional Outbox`)

- **المشكلة التي تحلها:** إعادة تشغيل حدث متعثر قد تسبب قيداً مزدوجاً إذا كان المحرك قد رحّله سابقاً، كما أن إرسال إشعارات الحالة للأنظمة الطالبة خارج معاملة قاعدة البيانات يسبب مشكلة `Dual-Write`.
- **الهدف الذي تحققه:** فرض فحص حالة المحرك (`GetStatus`) قبل أي `Replay` مصرح به، وكتابة إشعارات الحالة في `outbox_messages` ضمن نفس معاملة تحديث حالة الحدث ونشرها بموثوقية.
- **نطاق المهمة:**
  - *داخل النطاق:*
    - `internal/reliability/replay.go`: تنفيذ `Check-Before-Replay` عبر `EngineGateway.GetStatus`.
    - `internal/reliability/outbox.go` + `internal/persistence/postgres/ingestion/outbox_store.go`: كتابة ذرية في `outbox_messages` + عامل `OutboxRelay` بـ `SKIP LOCKED` وتوقيع الإشعارات الصادرة.
  - *خارج النطاق:* تعديل أي قيد مرحّل داخل `accountant_engine`.
- **خطوات التنفيذ:**
  1. تنفيذ `ReplayService` بحيث يستدعي `GetStatus` أولاً؛ وإذا كان `POSTED` يحدّث الحالة فوراً دون إعادة إرسال.
  2. ربط إدراج `outbox_messages` داخل نفس معاملة `LifecycleStore.Transition` عند الوصول لحالة طرفية (`POSTED` / `ENGINE_REJECTED` / `TERMINAL_FAILED`).
  3. تنفيذ `OutboxRelay` واختبار تكامل لعدم فقدان الإشعار عند تعطل الشبكة المؤقت.
- **الاعتماديات:** `P4-01`.
- **الحالة:** منفذة.
- **سجل التنفيذ:** [ARD-P4-02](../../ard/ARD-P4-02.md).
- **معايير القبول:**
  - [x] منع إعادة إرسال أي حدث سبق ترحيله في `accountant_engine` أثناء `Replay`؛ يقرأ الخدمة الحالة أولاً ويثبت الحالة `POSTED` مع الإشعار دون استدعاء `Submit`.
  - [x] إثبات ذرية حفظ الحالة وإدراج `outbox_messages` في معاملة واحدة باختبار يجبر إدراج outbox على الفشل.
  - [x] إثبات حفظ إعادة محاولة الإشعار عند عطل شبكة مؤقت ثم إتمام التسليم والتوقيع عند نجاح المحاولة التالية.

---

### `P4-03` — محرك المطابقة ثلاثية الأطراف (`3-Way Reconciliation`)

- **المشكلة التي تحلها:** لا توجد آلية آلية لاكتشاف الفروقات بين ما صدر من النظام القطاعي، وما استُقبل في `inbox_events`، وما تأكد ترحيله في `accountant_engine`.
- **الهدف الذي تحققه:** مقارنة الأطراف الثلاثة على مستوى `(company_id, currency, period)` من حيث العدد والمبلغ والحالة، وتصنيف الفروقات الخمسة (`MISSING`, `DUPLICATE`, `DELAYED`, `REJECTED`, `VALUE_MISMATCH`) مع توثيق التسوية بدليل.
- **نطاق المهمة:**
  - *داخل النطاق:* `internal/reconciliation/*` + `internal/persistence/postgres/reconciliation_store.go` (استخدام جداول `reconciliation_runs` و`reconciliation_items`).
  - *خارج النطاق:* إنشاء قيود عكسية أو تسويات مباشرة داخل قاعدة `accountant_engine`.
- **خطوات التنفيذ:**
  1. تعريف منافذ `ReconciliationEngine` واستيراد ملخصات المصدر والتكامل ومؤكدات `engine_submissions`.
  2. تنفيذ خوارزمية تصنيف الفروقات الخمسة وإدراج `reconciliation_items`.
  3. تنفيذ آلية تسوية موثقة (`ResolveDiscrepancy`) تشترط `actor_id` و`reason` ومرجع إثباتي.
- **الاعتماديات:** `P3` (معتمدة).
- **الحالة:** منفذة.
- **سجل التنفيذ:** [ARD-P4-03](../../ard/ARD-P4-03.md).
- **معايير القبول:**
  - [x] اجتياز اختبارات المطابقة للفئات الخمس (`MISSING`, `DUPLICATE`, `DELAYED`, `REJECTED`, `VALUE_MISMATCH`) مع مقارنة المبلغ المحاسبي المستخرج من القيد المؤكد.
  - [x] رفض إغلاق أي فرق دون `resolved_by` و`resolution_note` ومرجع إثبات.
- **ملاحظة التوازي:** متوازية مع `P4-01`؛ لا تلمس `reliability` أو `orchestration`.

---

### `P4-04` — طبقة التحكم الإداري والأمن والتدقيق (`cmd/admin` + `RBAC/SoD` + `Append-Only Audit`)

- **المشكلة التي تحلها:** `cmd/admin/main.go` حالياً هيكل أولي فقط، ولا توجد طبقة تفويض `RBAC/SoD` أو عزل `Anti-BOLA` إداري أو سجل تدقيق غير قابل للتعديل مع حجب الأسرار والـ `PII`.
- **الهدف الذي تحققه:** تفعيل واجهات `Control Plane` (`GET /admin/v1/events`، `POST /admin/v1/events/{id}/replay`، `POST /admin/v1/reconciliation/runs`، `POST /admin/v1/reconciliation/items/{id}/resolve`) محمية بـ `RBAC/SoD` وعزل المستأجرين، مع `audit_records` (`Append-Only`) وتنقية السجلات (`Log Redaction`).
- **نطاق المهمة:**
  - *داخل النطاق:*
    - `internal/security`: التحقق من `ActorPrincipal`, فصل `READ_ONLY_AUDIT` عن `REPLAY_OPERATOR` و`CONFIG_ADMIN` (`SoD`), عزل `(tenant_id, company_id)`, ومرشح تنقية السجلات (`Redaction` + منع `CWE-117`).
    - `internal/persistence/postgres/audit_store.go`: مخزن `Append-Only` لجدول `audit_records` (مع منع `UPDATE/DELETE`).
    - `cmd/admin/main.go`: ربط المسارات الإدارية مع Middleware الأمن والتدقيق.
  - *خارج النطاق:* استيراد `sdk.Engine` أو تعديل سياسات المحرك المحاسبي.
- **خطوات التنفيذ:**
  1. تنفيذ `internal/security` (`Authorizer`, `TenantGuard`, `LogRedactor`) مع اختبارات وحدة لـ `BOLA` و`BFLA` وحجب الأسرار.
  2. تنفيذ `audit_store.go` وربط كل عملية `Replay` أو تسوية مطابقة بتسجيل تدقيق إلزامي.
  3. ربط `cmd/admin/main.go` وإجراء اختبار تكامل يفصل بين صلاحية العرض وصلاحية `Replay`.
- **الاعتماديات:** `P4-01`، `P4-02`، `P4-03`.
- **الحالة:** منفذة.
- **سجل التنفيذ:** [ARD-P4-04](../../ard/ARD-P4-04.md).
- **معايير القبول:**
  - [x] رفض مستخدم `READ_ONLY_AUDIT` عند محاولة تنفيذ `POST /admin/v1/events/{id}/replay` (`403 Forbidden`) مع تسجيل محاولة الرفض.
  - [x] رفض وصول مشغّل شركة A لبيانات أو `Replay` شركة B (`403 Forbidden` / `Anti-BOLA`) مع تسجيل محاولة الرفض.
  - [x] إثبات تسجيل إجراءات التحكم قبل تنفيذها في `audit_records`؛ يفشل الإجراء مغلقاً إذا تعذر حفظ سجل التدقيق، مع حماية السجل من `UPDATE/DELETE` وحجب الأسرار والـ `PII` والحمولة الخام من السجلات التشغيلية.

## بوابة التحقق والإغلاق

- نجح `go test ./... -count=1` على PostgreSQL محلي مع مخططات اختبار معزولة؛ شمل اختبار P2/P3، اختبارات P4، وهجرة `000003` صعوداً وهبوطاً ثم إعادة تطبيقها.
- نجح `go build ./...` و`git diff --check`.
- لا توجد مهام P4 معلقة؛ مخاطر التشغيل المتبقية وشروط التهيئة موثقة في [تقرير الإتمام](../../ard/P4-completion-report.md).
