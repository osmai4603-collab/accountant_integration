# الخطة التنفيذية الشاملة — المسار العمودي الأول والتوسع (`vertical_slice`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **نوع الخطة:** `vertical_slice`
- **الغرض:** نقل مشروع `accountant_integration` من التوثيق المعماري والهيكلة الأولية إلى تنفيذ فعلي آمن ومختبر عبر 4 مراحل: تثبيت النواة الصفرية (`P1`)، وبناء المسار العمودي الأول (`P2`)، وإثبات اختبارات التكامل الحرجة (`P3`)، ثم التوسع بالاعتمادية والرقابة (`P4`).
- **المرجع:**
  - [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)
  - [تحليل المكونات بـ DDD](../../analysis/ddd-components/README.md)
  - [INTEGRATION_AND_ENGINE_ANALYSIS_AR.md](../../archive/analysis/INTEGRATION_AND_ENGINE_ANALYSIS_AR.md)
  - حزمة مهارتَي التخطيط وسلامة التنفيذ: `.agent/skills/execution_plan_safety/`
- **تاريخ الإنشاء:** 2026-12-02
- **آخر تحديث:** 2026-12-02

---

## 1. المراحل

| المرحلة | الهدف القابل للتحقق | المهام | الاعتماديات | ملف التفاصيل |
| :--- | :--- | :--- | :--- | :--- |
| **`P1`** | تثبيت النواة الصفرية (`internal/contracts`) بكائن القيمة `Money` وآلة الحالة `FSM` ومواءمة مخطط قاعدة البيانات. | `P1-01`، `P1-02`، `P1-03` | لا شيء | [P1-contracts-and-schema.md](./P1-contracts-and-schema.md) |
| **`P2`** | تشغيل «المسار العمودي الأول» (`MVP End-to-End`) لحدث `commerce.sale.completed` من `cmd/api` حتى `accountant_engine` عبر `cmd/worker`. | `P2-01`، `P2-02`، `P2-03`، `P2-04` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | [P2-vertical-slice-mvp.md](./P2-vertical-slice-mvp.md) |
| **`P3`** | إثبات سلامة المسار العمودي عبر 3 اختبارات تكامل إلزامية (`E2E`، `Idempotency`، `Anti-BOLA + Timeout/GetStatus`) قبل أي توسع. | `P3-01`، `P3-02`، `P3-03` | `P2` (اكتمال جميع مهامها واعتماد المرحلة) | [P3-critical-integration-tests.md](./P3-critical-integration-tests.md) |
| **`P4`** | إضافة قدرات الاعتمادية (`Retry`, `DLQ`, `Replay`, `Outbox`) والرقابة والتحكم الإداري (`3-Way Reconciliation`, `cmd/admin`, `Audit`). | `P4-01`، `P4-02`، `P4-03`، `P4-04` | `P3` (اكتمال جميع مهامها واعتماد المرحلة) | [P4-reliability-and-governance.md](./P4-reliability-and-governance.md) |

---

## 2. جدول حالة المهام

> **الحالات المسموحة فقط:** `معلقة`، `قيد التنفيذ`، `محجوبة`، `منفذة`. لا تُنقل أي مهمة إلى `منفذة` إلا بعد تحقق جميع معايير القبول وإنشاء تقرير `docs/ard/ARD-<task-id>.md`.

| المهمة | المرحلة | الحالة | الاعتماديات | سبب الحجب/الإجراء المطلوب | ملف ARD |
| :--- | :---: | :---: | :--- | :--- | :---: |
| `P1-01` | `P1` | منفذة | لا شيء | — | [ARD-P1-01.md](../../ard/ARD-P1-01.md) |
| `P1-02` | `P1` | منفذة | لا شيء | — | [ARD-P1-02.md](../../ard/ARD-P1-02.md) |
| `P1-03` | `P1` | منفذة | `P1-02` | — | [ARD-P1-03.md](../../ard/ARD-P1-03.md) |
| `P2-01` | `P2` | منفذة | `P1` (معتمدة) | — | [ARD-P2-01.md](../../ard/ARD-P2-01.md) |
| `P2-02` | `P2` | منفذة | `P1` (معتمدة) | — | [ARD-P2-02.md](../../ard/ARD-P2-02.md) |
| `P2-03` | `P2` | منفذة | `P1` (معتمدة) | — | [ARD-P2-03.md](../../ard/ARD-P2-03.md) |
| `P2-04` | `P2` | منفذة | `P2-01`، `P2-02`، `P2-03` | أُعيد فتحها بسبب خلل حسم النتيجة الملتبسة، ثم أُعيد اعتمادها بعد `CHG-004` و`CHG-005` وإعادة تشغيل بوابة P2. | [ARD-P2-04.md](../../ard/ARD-P2-04.md) |
| `P3-01` | `P3` | منفذة | `P2` (معتمدة) | تحقق E2E عبر عمليتي API والعامل الحقيقيتين مع قيد متوازن وأبعاد محفوظة. | [ARD-P3-01.md](../../ard/ARD-P3-01.md) |
| `P3-02` | `P3` | منفذة | `P2` (معتمدة) | تحقق تكرار HTTP والمحرك المتزامن، و409 عند اختلاف الحمولة، وقيد محاسبي واحد. | [ARD-P3-02.md](../../ard/ARD-P3-02.md) |
| `P3-03` | `P3` | منفذة | `P2` (معتمدة) | تحقق رفض الربط قبل بوابة المحرك وحسم النتيجة بعد حفظ `RECONCILIATION_REQUIRED` عبر `GetStatus`. | [ARD-P3-03.md](../../ard/ARD-P3-03.md) |
| `P4-01` | `P4` | منفذة | `P3` (معتمدة) | اجتازت retry/DLQ، ومنع إعادة المحاولة للرفض المحاسبي وفشل التحقق، وحفظ سجل المحاولات ومنع حذف DLQ. | [ARD-P4-01.md](../../ard/ARD-P4-01.md) |
| `P4-02` | `P4` | منفذة | `P4-01` | اجتازت Check-Before-Replay، ذرية outbox، إعادة محاولة تسليم الإشعار والتوقيع. | [ARD-P4-02.md](../../ard/ARD-P4-02.md) |
| `P4-03` | `P4` | منفذة | `P3` (معتمدة) | اجتازت فئات الفروقات الخمس، واستخرج مبلغ المحرك من القيد المؤكد، واشترطت دليلاً للتسوية. | [ARD-P4-03.md](../../ard/ARD-P4-03.md) |
| `P4-04` | `P4` | منفذة | `P4-01`، `P4-02`، `P4-03` | اجتازت RBAC/SoD وAnti-BOLA والتدقيق append-only وتنقية السجلات. | [ARD-P4-04.md](../../ard/ARD-P4-04.md) |

> **ملاحظة `CHG-003`:** نُفذت مهام دورة حياة السرفر `L1`–`L4` خارج تسلسل `P2`/`P4` كبنية أساسية إلزامية، مع تقرير [ARD-L1-L4.md](../../ard/ARD-L1-L4.md). لا تغيّر هذه المهام حالة أي مهمة من `P1`–`P4`.

---

## 3. الاعتماديات والتوازي

### 3.1 خريطة الاعتماديات

| المهمة | تعتمد على |
| :--- | :--- |
| `P1-01` | لا شيء |
| `P1-02` | لا شيء |
| `P1-03` | `P1-02` (لتطابق حالات `EventStatus` في `FSM` مع قيود وفهارس SQL) |
| `P2-01` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P2-02` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P2-03` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P2-04` | `P2-01`، `P2-02`، `P2-03` |
| `P3-01` | `P2` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P3-02` | `P2` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P3-03` | `P2` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P4-01` | `P3` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P4-02` | `P4-01` |
| `P4-03` | `P3` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P4-04` | `P4-01`، `P4-02`، `P4-03` |

### 3.2 مجموعات التنفيذ المتوازي المرشحة

| المجموعة | المهام | اعتمادياتها | التداخل والقيود | حالة السماح بالتوازي |
| :---: | :--- | :--- | :--- | :--- |
| **A** | `P1-01`، `P1-02` | لا توجد علاقة اعتماد | كلاهما داخل `internal/contracts` بملكية ملفات منفصلة؛ `P1-01` يملك نقل تعريف `Money` من `economic_event.go` وفق `CHG-002`، و`P1-02` لا يعدّل `envelope.go`. | **مسموح بعد فصل الملكية** |
| **B** | `P2-01`، `P2-02`، `P2-03` | تعتمد جميعها على `P1` | تشترك `P2-01` و`P2-03` في `internal/persistence/postgres/` على مستوى ملفات مختلفة، وتملك `P2-01` وحدها `go.mod` وإضافة `pgx/v5`. | **مسموح للمهام الثلاث مع فصل الملفات: `P2-02` مستقلة بالكامل؛ منطق `P2-03` يتوازى مع `P2-01` وملف `mapping_store.go` منفصل بعد توفر pgx. تبدأ `P2-04` بعد إتمام الثلاث.** |
| **C** | `P3-01`، `P3-02`، `P3-03` | تعتمد جميعها على اعتماد `P2`؛ تنشأ أدوات `tests/testsupport/` المشتركة أولاً ويملكها المنسق | بعد تثبيت أدوات الدعم، يقرأها كل اختبار دون تعديل؛ لكل اختبار `CompanyID` و`TenantID` ومخططا PostgreSQL فريدان، ولكل خادم API منفذ محلي مستقل. | **مسموح بالتوازي بعد اعتماد P2 وتثبيت أداة الدعم المشتركة** |
| **D** | `P4-01`، `P4-03` | تعتمدان على `P3` | `P4-01` تعدّل `reliability` + `orchestration`، و`P4-03` تعدّل `reconciliation`؛ ملفات المخازن منفصلة. تعديلات الهجرة وFSM وأدوات fixtures المشتركة يملكها المنسق وتُدمج بعد العمل المتوازي. | **مسموح بالتوازي بعد فصل الملكية؛ نُفذت هذه المرة بتنسيق متسلسل** |
| **E** | `P4-02` | تعتمد على `P4-01` | تبني replay/outbox فوق lifecycle وDLQ؛ لا تبدأ قبل استقرار انتقالات P4-01 وحقول الهجرة المشتركة. | **تبدأ بعد D أو بعد اكتمال P4-01 منفردة** |
| **F** | `P4-04` | تعتمد على `P4-01`، `P4-02`، `P4-03` | ربط واجهات control plane ومخازن audit مع واجهات replay والمطابقة المستقرة. | **تبدأ بعد اكتمال D وE؛ لا تتوازى مع تغييرات العقود المشتركة** |

### 3.3 ملكية الملفات والتنسيق والدمج

| المهمة | الملفات/الحزم التي تملك حق تعديلها | الملفات المشتركة المحظور تعديلها دون تنسيق | مسؤول التنسيق/الدمج |
| :--- | :--- | :--- | :--- |
| `P1-01` | `internal/contracts/money.go`, `internal/contracts/money_test.go`, نقل تعريف `Money` فقط من `internal/contracts/economic_event.go` | بقية حقول وسلوك `EconomicEvent` | منسق التنفيذ |
| `P1-02` | `internal/contracts/lifecycle_fsm.go`, `internal/contracts/lifecycle_fsm_test.go` | `internal/contracts/envelope.go` | منسق التنفيذ |
| `P1-03` | `migrations/000002_*` (أو تحديث `000001_*` بموافقة صريحة) | `internal/contracts/envelope.go` | منسق التنفيذ |
| `P2-01` | `internal/connectors/*`, `internal/ingestion/*`, `internal/persistence/postgres/inbox_store.go`, `cmd/api/*`, `go.mod` | `internal/contracts/*` | مالك `P2-01` لـ `go.mod` |
| `P2-02` | `internal/normalization/*`, `internal/validation/*` | `internal/contracts/*` | منسق التنفيذ |
| `P2-03` | `internal/identity/*`, `internal/routing/*`, `internal/mapping/*`, `internal/persistence/postgres/orchestration/mapping_store.go` | `internal/engine/gateway/*`, `go.mod` | منسق التنفيذ |
| `P2-04` | `internal/orchestration/*`, `internal/persistence/postgres/ingestion/lifecycle_store.go`, `cmd/worker/*` | `internal/engine/gateway/gateway.go`, `internal/contracts/*` | منسق التنفيذ |
| `P3-01..03` | `tests/e2e/*`, `tests/integration/*`, `tests/testsupport/*` (يملكها المنسق وتقرأها الاختبارات) | ملفات المجال والبوابة داخل `internal/*`؛ الاستثناءان الموثقان `CHG-004` و`CHG-005` فقط | منسق التنفيذ |
| `P4-01` | `internal/reliability/*`, `internal/orchestration/*`, `internal/persistence/postgres/dlq_store.go`, `internal/persistence/postgres/ingestion/lifecycle_store.go` | الهجرة و`internal/contracts/*` وfixtures المشتركة ينسقها المنسق | منسق التنفيذ |
| `P4-02` | `internal/reliability/replay.go`, `internal/reliability/outbox.go`, `internal/persistence/postgres/replay_store.go`, `internal/persistence/postgres/ingestion/outbox_store.go`, `cmd/worker/*` | lifecycle transition ومخطط outbox المشتركان ينسقهما المنسق | منسق التنفيذ |
| `P4-03` | `internal/reconciliation/*`, `internal/persistence/postgres/reconciliation_store.go` | migration/schema وfixtures المشتركة ينسقها المنسق | منسق التنفيذ |
| `P4-04` | `internal/security/*`, `internal/admin/*`, `internal/persistence/postgres/admin/admin_store.go`, `internal/persistence/postgres/audit_store.go`, `cmd/admin/*`, `internal/observability/*` | عقود P4 والهجرة المشتركة ينسقها المنسق | منسق التنفيذ |
| `CHG-006..007` | `internal/engine/gateway/gateway.go` واختباراته وحقول نتيجة الإرسال في `internal/persistence/postgres/ingestion/lifecycle_store.go` | يبقى تعديل `accountant_engine` خارج النطاق؛ التنسيق مع P3/P4 لازم | منسق التنفيذ |
| `CHG-003` (`L1`–`L4`) | `internal/server/*`, `internal/config/config.go`, `cmd/api/*`, `cmd/admin/*`, `cmd/worker/*` (حدود دورة الحياة فقط) | `internal/contracts/*`, `internal/engine/gateway/*`, `go.mod` | منسق التنفيذ |
| `CHG-004` (`P2-04` / `P3-03`) | `internal/orchestration/processor.go`, `internal/orchestration/processor_test.go` | بقية `internal/*` والمخطط | منسق التنفيذ |
| `CHG-005` (`P3-02`) | `internal/engine/gateway/gateway.go`, `internal/engine/gateway/gateway_test.go` | بقية `internal/*` والمخطط | منسق التنفيذ |

> **`CHG-003`:** أُضيفت حزمة `internal/server` كمرجع وحيد لدورة حياة HTTP (مهلات، فحوص صحة، `Drain`، `Shutdown`، `Cleanup`). تُعد هذه الحزمة أساساً إلزامياً لمهام `P2-01` و`P2-04` و`P4-04`: يُمنع إعادة تعريف دورة الحياة داخل `cmd/*`، ويُكتفى بربط الموارد (`pgxpool`, `sdk.Engine`, `SDKGateway`) عبر `ReadinessCheck` وخطاطيف `Cleanup` بترتيب الإنشاء.

---

## 4. بوابات اعتماد المراحل وإدارة التغييرات

### 4.1 معايير اعتماد كل مرحلة

| المرحلة | معايير الاعتماد الإلزامية | الدليل المطلوب |
| :--- | :--- | :--- |
| **`P1`** | 1. اجتياز اختبارات `internal/contracts` (`Money` + `FSM`) بنسبة 100%.<br>2. إثبات عدم استيراد `contracts` لأي حزمة داخلية أو `accountant_engine`، وعدم استخدام `float32/float64`.<br>3. تطبيق هجرة قاعدة البيانات صعوداً وهبوطاً (`up`/`down`) بنجاح وتطابقها مع الحالات الـ11.<br>4. رفض قاعدة البيانات لكل انتقال غير قانوني والسماح بتكرار الحالة idempotent، مع تطابقها مع FSM في Go. | `go test -v ./internal/contracts/... -count=1` + `go list -f '{{.Imports}}'` + فحص float + PostgreSQL 18.6 (جميع 121 زوجاً، `SQLSTATE 23514`، rollback آمن) + تقارير `ARD-P1-01..03`. |
| **`P2`** | 1. بناء جميع الثنائيات (`cmd/api`, `cmd/worker`, `cmd/admin`) دون أخطاء.<br>2. عزل `cmd/api` عن `sdk.Engine` وعزل `engine/gateway` كـ ACL وحيد.<br>3. تشغيل المسار الكامل لحدث `commerce.sale.completed` من الطلب إلى الترحيل. | مخرجات `go build ./...` + `go test ./...` + فحص `go list` للتبعيات + تقارير `ARD-P2-01..04`. |
| **`P3`** | 1. نجاح الاختبارات الثلاثة الإلزامية (`E2E`، `Idempotency`، `Anti-BOLA + Timeout/GetStatus`) دون تخطي أي تأكيد (`Assertion`).<br>2. التحقق من عدم وجود قيود مزدوجة في `accountant_engine`. | مخرجات `go test ./tests/... -v -count=1` و`go test ./... -count=1` على PostgreSQL فعلي + بناء `go build ./...` + تقارير `ARD-P3-01..03`. |
| **`P4`** | 1. نجاح اختبارات `Retry/DLQ/Replay/Outbox` و`3-Way Reconciliation` و`RBAC/SoD/Audit`.<br>2. إثبات منع `UPDATE/DELETE` على `audit_records` وحجب الأسرار والـ `PII` في السجلات. | اجتازت `go test ./... -count=1` على PostgreSQL فعلياً، و`go build ./...`، و`git diff --check`؛ التقارير [ARD-P4-01](../../ard/ARD-P4-01.md)، [ARD-P4-02](../../ard/ARD-P4-02.md)، [ARD-P4-03](../../ard/ARD-P4-03.md)، [ARD-P4-04](../../ard/ARD-P4-04.md)، و[تقرير الإتمام](../../ard/P4-completion-report.md). |

### 4.2 سجل اعتماد المراحل

| المرحلة | الحالة | تاريخ التحقق | الأدلة والنتائج | النواقص/المخاطر |
| :---: | :---: | :---: | :--- | :--- |
| `P1` | معتمدة | 2026-12-02 | اجتازت العقود والفحوص الساكنة؛ طُبق `000002` ثم تراجع بنجاح على PostgreSQL 18.6، واختُبرت أزواج الحالات الـ121 وحارس rollback؛ تقارير `ARD-P1-01..03` و[P1-completion-report.md](../../ard/P1-completion-report.md). | بايتات الطلب الأصلية للسجلات السابقة غير قابلة للاسترجاع من JSONB؛ يُرفض down إذا وُجدت بيانات تشغيلية جديدة غير قابلة للاستعادة. |
| `P2` | معتمدة | 2026-12-02 | أُعيد فتح `P2-04` بعد كشف `P3-03` فجوة حسم النتيجة الملتبسة، ثم عولجت بـ`CHG-004`؛ ثُبتت إعادة محاولات `SDKGateway` بـ`CHG-005`. أعيد تشغيل اختبار المسار `TestP2VerticalSlicePostsSignedSaleThroughSDK` و`go test ./... -count=1` و`go build ./...`؛ الأدلة في ملحق [ARD-P2-04](../../ard/ARD-P2-04.md). | لا نواقص في بوابة P2؛ يظل التعامل الإداري اللاحق مع نتيجة غير معروفة بالكامل ضمن P4. |
| `P3` | معتمدة | 2026-12-02 | نجحت اختبارات `TestSaleCompletedE2E` و`TestIdempotency` و`TestTenantIsolationAndAmbiguousOutcome` على PostgreSQL 18.6، دون تخطٍ، وأثبتت قيداً واحداً مع حسم النتيجة الملتبسة؛ تقارير `ARD-P3-01..03` و[P3-completion-report.md](../../ard/P3-completion-report.md). | لا نواقص في معايير P3. التوسع في `Retry/DLQ/Replay/Outbox` ما زال ضمن P4. |
| `P4` | معتمدة | 2026-12-02 | اجتازت المهام `P4-01..04`، و`go test ./... -count=1` على PostgreSQL 18.6 بمخططات معزولة، واختبار rollback/reapply للهجرة `000003`، و`go build ./...` و`git diff --check`. التقارير [ARD-P4-01](../../ard/ARD-P4-01.md)، [ARD-P4-02](../../ard/ARD-P4-02.md)، [ARD-P4-03](../../ard/ARD-P4-03.md)، [ARD-P4-04](../../ard/ARD-P4-04.md)، و[تقرير الإتمام](../../ard/P4-completion-report.md). | يتطلب تشغيل relay ضبط `OUTBOX_HMAC_SECRET` ووجهات `notification_url`، وتتطلب واجهات الإدارة سر JWT؛ ميزانية retry وقاطع الدائرة محليان لكل عملية عامل. |

### 4.3 سجل تغييرات الخطة

| المعرّف | التاريخ | التغيير وسببه | الأثر على النطاق/الاعتماديات/التوازي/المخاطر | الموافقة | الحالة |
| :---: | :---: | :--- | :--- | :---: | :---: |
| `CHG-001` | 2026-12-02 | إنشاء الخطة الأولية مقسمة في `docs/plans/` استناداً إلى `execute-plan-lifecycle` و`execution-safety`. | يغطي المراحل `P1`–`P4` والمهام `P1-01`–`P4-04`. | معتمدة من المستخدم بطلب الخطة | مطبق |
| `CHG-002` | 2026-12-02 | تغليف `Money` بحقول خاصة مع `MarshalJSON`/`UnmarshalJSON` حفاظاً على عقد JSON، وتوسيع `P1-03` ليضيف trigger انتقالات دورة الحياة وفق `TECH-CONC-01`. | `P1-01` يملك نقل تعريف `Money` فقط من `economic_event.go`؛ `P1-03` يكرر خريطة الانتقالات في SQL، ويجب مزامنتها مع Go واختبار up/down وكل الأزواج القانونية/المرفوضة. | معتمدة من المستخدم في جلسة التنفيذ | مطبق |
| `CHG-003` | 2026-12-02 | تنفيذ دورة حياة السرفر القياسية (`L1`–`L4`) عبر حزمة `internal/server` مشتركة، وتوسيع `internal/config` بمهلات HTTP و`DrainDelay`، وربط `cmd/api` و`cmd/admin` و`cmd/worker` بها مع `WaitGroup` و`Cleanup` بترتيب عكسي. | لا يمس نطاق `P1`. يصبح `internal/server` أساساً إلزامياً لـ `P2-01` (ReadinessCheck لـ PostgreSQL) و`P2-04` (WaitGroup/Cleanup لموارد العامل) و`P4-04` (مسارات إدارية فوق نفس المكوّن). لا تغيير على `go.mod` أو `internal/contracts`. | معتمدة من المستخدم بطلب التنفيذ الكامل | مطبق |
| `CHG-004` | 2026-12-02 | عند انتهاء مهلة `Submit` كان `Processor` يحفظ `RECONCILIATION_REQUIRED` ثم ينهي الدورة دون استعلام `GetStatus`؛ أضيف حفظ الحالة أولاً ثم استعلام المحرك، وتطبيق النتيجة المؤكدة على الحالة المحفوظة مع حفظ بيانات نسخة الربط. | يعيد فتح `P2-04` مؤقتاً؛ يمس `internal/orchestration/processor.go` واختبار وحدته. لا تغيير في FSM أو مخطط البيانات أو إعادة محاولة تلقائية؛ إذا بقيت النتيجة مجهولة تظل في `RECONCILIATION_REQUIRED`. | معتمدة ضمن طلب المستخدم تنفيذ P3 بالكامل وإغلاق أي خلل يمنع معاييرها | مطبق؛ أعيد اعتماد P2 |
| `CHG-005` | 2026-12-02 | كانت `SDKGateway` تولد UUID عشوائياً للقيد ولكل سطر عند كل إرسال؛ يتغير `JournalDraft` وبصمة المحرك فيرفض إعادة الأمر نفسه كتعارض. أصبحت المعرفات حتمية بحسب الشركة والدفتر والمصدر ومفتاح idempotency ومعرف الحدث، ومعرف السطر بحسب ترتيبه. | يضمن أن إعادة الإرسال المطابقة تحمل بصمة ثابتة وتعيد القيد نفسه؛ لا يغير محتوى القيد أو سياسات المحاسبة، واختباره يثبت الثبات والتكامل يثبت وجود قيد واحد. يمس `internal/engine/gateway/*` فقط. | معتمدة ضمن طلب المستخدم تنفيذ P3 بالكامل وإغلاق أي خلل يمنع معاييرها | مطبق |
| `CHG-006` | 2026-12-02 | كشفت إعادة بوابة P3 مع PostgreSQL تنافساً بين أوامر `Submit` المتزامنة للمفتاح نفسه؛ أضيفت أقفال مجزأة حسب هوية الشركة/الدفتر/المصدر/المفتاح في `SDKGateway`. | يحافظ على idempotency ضمن عملية العامل ويمنع سباقاً محلياً دون تعديل `accountant_engine` أو تغيير بصمة القيد. اختبار `TestIdempotency` يثبت وجود قيد واحد مع التوازي. | معتمدة ضمن طلب المستخدم تنفيذ P4 بالكامل وإبقاء بوابات المراحل السابقة ناجحة | مطبق |
| `CHG-007` | 2026-12-02 | أضاف `EngineResult` المبلغ والعملة المستخرجين من القيد المنشور الذي يرجعه المحرك أو من snapshot حالة idempotency العامة؛ تحفظهما `engine_submissions` وتستخدمهما المطابقة مستقلاً عن المبلغ المعياري. | يسد فجوة مقارنة مبلغ طرف المحرك مع المصدر والتكامل في `P4-03`؛ لا يعدل مخطط أو سياسة داخل `accountant_engine`. اختبار تكامل P4 يثبت قراءة مبلغ القيد المؤكد. | معتمدة ضمن طلب المستخدم تنفيذ P4 بالكامل | مطبق |

---

## 5. ضوابط سلامة التنفيذ (`Execution Safety Protocol`)

قبل تنفيذ أي مهمة في هذه الخطة، يُلزم المنفذ بتطبيق قواعد `.agent/skills/execution_plan_safety/execution_safety.md`:

1. **فحص ما قبل التنفيذ (`Preflight`):** تشغيل `git status --short --branch` و`git diff`، وتحديد خط أساس الاختبارات (`go test ./... -count=1`)، وعدم المساس بتعديلات غير مرتبطة بالمهمة.
2. **حماية التغييرات والأسرار:** حظر `git reset --hard` و`git clean -fd` و`git add -A`، وحظر وضع مفاتيح HMAC أو بيانات اعتماد PostgreSQL في الكود أو السجلات.
3. **نقاط الاستعادة والتعافي:** للمهام الطويلة أو الترحيلات (`P1-03`, `P2-01`, `P2-04`, `P4-02`)، يُنشأ سجل متابعة مؤقت `docs/execution/EXEC-<task-id>.md` عند توقع الانقطاع، ويُطبّق بروتوكول الاستعادة قبل استئناف أي مهمة متوقفة.
4. **إغلاق المهمة بتقرير ARD:** لا تُعد أي مهمة `منفذة` إلا بإنشاء `docs/ard/ARD-<task-id>.md` مدعوماً بأدلة فعلية (أوامر ونتائج حقيقية دون اختراع).
