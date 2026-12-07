# الخطة التنفيذية — معالجة نتائج التدقيق المعماري (`post_audit_remediation`)

> [!NOTE]
> **وثيقة مؤرشفة:** اكتملت مراحل الخطة واعتمدت. لا تُستخدم كمصدر للحالة الحالية؛ المرجع هو [حالة المشروع المعتمدة](../../../CURRENT_PROJECT_STATUS.md)، وأدلة الإغلاق في سجلات [ARD-PA1](../../ard/) و[ARD-PA2](../../ard/) و[ARD-PA3](../../ard/).

- **نوع الخطة:** `post_audit_remediation`
- **الغرض:** معالجة جميع النتائج المعمارية المرصودة في تقرير التدقيق المعماري المستقل (`ARCH-001` إلى `ARCH-008`) استناداً إلى القياسات الكمية الفعلية في المستودع، وبأسلوب مرحلي آمن متوافق مع حزمة مهارات `execution_plan_safety`.
- **المرجع:** [ARCHITECTURE_AUDIT_REPORT_2026-12-07.md](../analysis_reports/ARCHITECTURE_AUDIT_REPORT_AR.md) (الإيداع `85907dd` على فرع `main`) + حزمة مهارات [execution_plan_safety](../../../.agent/skills/execution_plan_safety/README.md).
- **تاريخ الإنشاء:** 2026-12-07
- **آخر تحديث:** 2026-12-07

---

## ملفات الخطة المقسمة

نظراً لشمولية الخطة عبر عدة طبقات (العامل، طبقة ACL، اختبارات اللياقة، الحافة/التشغيل، وحزمة التخزين)، قُسّمت تفاصيل التنفيذ إلى أربعة ملفات داخل `docs/plans/`:

1. **الملف الرئيسي (هذا الملف):** [post_audit_remediation_impl_plan.md](post_audit_remediation_impl_plan.md) — القياسات الكمية للمشكلات، المراحل، جدول حالة المهام، خريطة الاعتماديات والتوازي، ملكية الملفات، بوابة اعتماد المراحل، وسجل التغييرات.
2. **المرحلة `P1`:** [PA1_worker_concurrency_and_reversal_principal.md](PA1_worker_concurrency_and_reversal_principal.md) — فك اقتران `OutboxRelay` عن `Inbox` وإضافة تزامن محدود للعامل، وتمرير `Principal` في `ReversalGateway.ReverseEntry` (`P1-01`، `P1-02`).
3. **المرحلة `P2`:** [PA2_fitness_gates_edge_rate_limit_and_db_privilege.md](PA2_fitness_gates_edge_rate_limit_and_db_privilege.md) — بوابة اللياقة المعمارية الآلية في CI، مواءمة توثيق `RateLimiter` مع Ingress، وتقييد صلاحيات `ENGINE_DB_DSN` لـ `cmd/admin` (`P2-01`، `P2-02`، `P2-03`).
4. **المرحلة `P3`:** [PA3_type_safety_postgres_decomposition_and_signoff.md](PA3_type_safety_postgres_decomposition_and_signoff.md) — سلامة الأنواع في `prepareClaimed`، تفكيك حزمة `internal/persistence/postgres`، وبوابة التحقق الشاملة (`P3-01`، `P3-02`، `P3-03`).

---

## 0. قياس المشكلات المعمارية (Quantitative Findings Measurement)

قِيست المشكلات الثمانية في التقرير المعماري مباشرةً من الشيفرة المصدرية والـ manifests عند الإيداع `85907dd`:

| معرّف النتيجة | الشدة | القياس الكمي الفعلي في المستودع | الأثر القابل للقياس | المهمة المعالِجة |
| --- | --- | --- | --- | --- |
| `ARCH-001` | High | `cmd/worker/main.go` (179 سطراً): `batchSlot` بسعة `1`؛ `outbox_runner.go` (69 سطراً): `batchSize=50` تسلسلي لـ Inbox ثم Outbox؛ `EngineTimeout=30s`؛ مهلة Outbox `10s` | أسوأ زمن حجب لـ Outbox قبل محاولة أول رسالة = `50 × 30s = 1500s` (25 دقيقة) لكل Pod | `P1-01` |
| `ARCH-002` | Medium | `grep -rn "ReverseEntry"`: 4 مواقع فقط (`port.go:90`, `gateway.go:124,132`, `ufis_posting.go:210`, `ufis_processor_test.go:176`)؛ `0` تمرير لـ `Principal` مقابل `Submit` | خطر فشل التعويض العكسي لـ `100%` من مجموعات UFIS `ATOMIC` إذا فرض المحرك `Principal` | `P1-02` |
| `ARCH-003` | Medium | `internal/server/rate_limit.go` (265 سطراً): `maxBuckets=10_000` محلياً، `20 RPS`؛ `hpa.yaml`: `2..10` نسخ `api`؛ `ingress.yaml` يضبط `limit-rps: "100"` عالمياً | السقف المحلي يتضاعف إلى `40..200 RPS` عبر النسخ؛ غياب توثيق العلاقة بين حد Ingress وحد الـ Pod في `README.md` | `P2-02` |
| `ARCH-004` | Medium | `internal/persistence/postgres`: `25` ملف Go إنتاجياً، `7,733` سطراً إجمالاً، `Ce=14`, `Ca=5`, `Instability=0.74` | أي تعديل في أي من الـ 14 حزمة مجال يعيد ترجمة واختبار `7,733` سطراً في حزمة واحدة | `P3-02` |
| `ARCH-005` | Medium | `cmd/worker` و`cmd/admin` يتصلان مباشرةً بـ `ENGINE_DB_DSN`؛ `cmd/admin` يحتاج القراءة من جدول idempotency فقط عبر `OpenEngineStatusSource` | اقتران صلاحيات وتوافق مخطط بين `admin` وقاعدة `accountant_engine` | `P2-03` |
| `ARCH-006` | Low | `tests/contract/`: `0` اختبارات تفحص `Imports`؛ `.github/workflows/ci.yml` لا يتحقق من قواعد عزل `accountant_engine` أو `contracts` | احتمالية تسرب استيراد محظور دون كشف آلي في CI = `100%` اعتماداً على المراجعة اليدوية | `P2-01` |
| `ARCH-007` | Low | `internal/orchestration/prepare.go` (74 سطراً): معامل `canonicalStore interface{}` مع تحويل نوع وقت التشغيل `.(CanonicalEventStore)` | أخطاء تمرير مخزن ناقص لا تُكتشف وقت الترجمة (`compile-time`) | `P3-01` |
| `ARCH-008` | Informational | `cmd/worker/bootstrap.go`: `RetryBudget` و`CircuitBreaker` محليان لكل نسخة؛ موثقان في `README.md:88` | مقايضة مقبولة وموثقة؛ تُراجع ضمن توثيق الحافة في `P2-02` | `P2-02` |

---

## 1. المراحل

| المرحلة | الهدف | المهام | الاعتماديات |
| --- | --- | --- | --- |
| `P1` | إزالة حجب رأس الطابور في `cmd/worker` وضمان تمرير `Principal` في `ReversalGateway.ReverseEntry` | `P1-01`، `P1-02` | لا شيء |
| `P2` | فرض حدود الاستيراد المعمارية آلياً في CI، وتوثيق تحجيم الحافة، وتقييد صلاحيات `ENGINE_DB_DSN` لـ `cmd/admin` | `P2-01`، `P2-02`، `P2-03` | `P1` (اكتمال جميع مهامها واعتماد المرحلة) |
| `P3` | فرض أمان الأنواع في `prepareClaimed`، وتفكيك حزمة `internal/persistence/postgres`، واجتياز بوابة التحقق الشاملة | `P3-01`، `P3-02`، `P3-03` | `P2` (اكتمال جميع مهامها واعتماد المرحلة) |

---

## 2. حالة المهام

> تُدار الحالة في هذا الجدول فقط وفق قواعد `execute-plan-lifecycle`. الحالات المسموحة: `معلقة`، `قيد التنفيذ`، `محجوبة`، `منفذة`.

| المهمة | المرحلة | الحالة | الاعتماديات | سبب الحجب/الإجراء المطلوب | ملف ARD |
| --- | --- | --- | --- | --- | --- |
| `P1-01` | `P1` | منفذة | لا شيء | تنفيذ وتجارب التحقق مكتملة | [ARD-PA1-01.md](../../ard/ARD-PA1-01.md) |
| `P1-02` | `P1` | منفذة | لا شيء | تمرير Principal في تعويضات UFIS مكتمل ومختبر | [ARD-PA1-02.md](../../ard/ARD-PA1-02.md) |
| `P2-01` | `P2` | منفذة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | أُضيف اختبار حدود الاستيراد وسياسة CI صريحة؛ اكتمال التحقق | [ARD-PA2-01.md](../../ard/ARD-PA2-01.md) |
| `P2-02` | `P2` | منفذة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | توثيق الحافة لكل Pod مقابل حد Ingress الموزع مكتمل ومتحقق | [ARD-PA2-02.md](../../ard/ARD-PA2-02.md) |
| `P2-03` | `P2` | منفذة | `P1` (اكتمال جميع مهامها واعتماد المرحلة) | فصل دور `admin` وتم توثيقه واختباره بالتوافق الخلفي | [ARD-PA2-03.md](../../ard/ARD-PA2-03.md) |
| `P3-01` | `P3` | منفذة | `P2` (اكتمال جميع مهامها واعتماد المرحلة) | استُبدل مخزن الحدث القياسي المجهول بمنفذ صريح ومرّر قيمة التركيب مرة واحدة عند إنشاء المعالجين | [ARD-PA3-01.md](../../ard/ARD-PA3-01.md) |
| `P3-02` | `P3` | منفذة | `P2` (اكتمال جميع مهامها واعتماد المرحلة) | فُككت حزمة التخزين إلى حزم مجال فرعية ونجحت حواجز البناء والاختبار والاعتماديات | [ARD-PA3-02.md](../../ard/ARD-PA3-02.md) |
| `P3-03` | `P3` | منفذة | `P3-01`، `P3-02` | اجتازت البوابة الشاملة؛ اختبارات PostgreSQL الحية متخطاة بسبب غياب DSN وموثقة صراحةً | [ARD-P3-03.md](../../ard/ARD-P3-03.md) |

---

## 3. فهرس تفاصيل المهام

تحتوي الملفات الفرعية التالية على الحقول الإلزامية الستة كاملة لكل مهمة (`المشكلة التي تحلها`، `الهدف الذي تحققه`، `نطاق المهمة`، `خطوات التنفيذ`، `الاعتماديات`، `معايير القبول`، مع `ملاحظة التوازي`):

- **المرحلة `P1`:** [PA1_worker_concurrency_and_reversal_principal.md](PA1_worker_concurrency_and_reversal_principal.md) — المهام `P1-01` و`P1-02`.
- **المرحلة `P2`:** [PA2_fitness_gates_edge_rate_limit_and_db_privilege.md](PA2_fitness_gates_edge_rate_limit_and_db_privilege.md) — المهام `P2-01` و`P2-02` و`P2-03`.
- **المرحلة `P3`:** [PA3_type_safety_postgres_decomposition_and_signoff.md](PA3_type_safety_postgres_decomposition_and_signoff.md) — المهام `P3-01` و`P3-02` و`P3-03`.

---

## 4. الاعتماديات والتوازي

### 4.1 خريطة الاعتماديات

| المهمة | تعتمد على |
| --- | --- |
| `P1-01` | لا شيء |
| `P1-02` | لا شيء |
| `P2-01` | `P1` (اكتمال `P1-01` و`P1-02` واعتماد المرحلة `P1`) |
| `P2-02` | `P1` (اكتمال `P1-01` و`P1-02` واعتماد المرحلة `P1`) |
| `P2-03` | `P1` (اكتمال `P1-01` و`P1-02` واعتماد المرحلة `P1`) |
| `P3-01` | `P2` (اكتمال `P2-01` و`P2-02` و`P2-03` واعتماد المرحلة `P2`) |
| `P3-02` | `P2` (اكتمال `P2-01` و`P2-02` و`P2-03` واعتماد المرحلة `P2`) |
| `P3-03` | `P3-01`، `P3-02` |

### 4.2 مجموعات التنفيذ المتوازي المرشحة

| المجموعة | المهام | اعتمادياتها | التداخل والقيود | حالة السماح بالتوازي |
| --- | --- | --- | --- | --- |
| `A` (`P1`) | `P1-01`، `P1-02` | لا توجد علاقة اعتماد بينهما | `P1-01` تعدّل `cmd/worker/` و`internal/config/`، بينما `P1-02` تعدّل `internal/engine/port/` و`internal/engine/gateway/` و`internal/orchestration/ufis_posting.go` و`tests/contract/`. لا تداخل ملفات. | مسموح بالتوازي مع الالتزام بجدول الملكية وإجراء `execution-safety` |
| `B` (`P2`) | `P2-01`، `P2-02`، `P2-03` | تبدأ فقط بعد اعتماد `P1` | `P2-01` تعدّل `tests/contract/` و`.github/workflows/ci.yml`؛ `P2-02` تعدّل `README.md` و`deploy/k8s/configmap.yaml`؛ `P2-03` تعدّل `deploy/k8s/secret.example.yaml` و`docs/operations/`. لا تداخل ملفات. | مسموح بالتوازي بعد اعتماد `P1` |
| `C` (`P3`) | `P3-01`، `P3-02` | تبدأ فقط بعد اعتماد `P2` | `P3-01` تعدّل `internal/orchestration/prepare.go`؛ `P3-02` تعدّل `internal/persistence/postgres/*` و`cmd/*/main.go` و`cmd/worker/bootstrap.go` و`tests/testsupport/`. لا تداخل ملفات. | مسموح بالتوازي بعد اعتماد `P2`؛ يليها `P3-03` تتابعياً |

### 4.3 ملكية الملفات والتنسيق والدمج

| المهمة | الملفات/الحزم التي تملك حق تعديلها | الملفات المشتركة المحظور تعديلها دون تنسيق | مسؤول التنسيق/الدمج |
| --- | --- | --- | --- |
| `P1-01` | `cmd/worker/main.go`, `cmd/worker/main_test.go`, `cmd/worker/outbox_runner.go`, `cmd/worker/bootstrap.go`, `internal/config/config.go`, `internal/config/config_test.go` | `internal/engine/*`, `internal/orchestration/*` | منسق التنفيذ (Coordinator) |
| `P1-02` | `internal/engine/port/port.go`, `internal/engine/gateway/gateway.go`, `internal/engine/gateway/gateway_test.go`, `internal/orchestration/ufis_posting.go`, `internal/orchestration/ufis_processor_test.go`, `tests/contract/engine_gateway_contract_test.go` | `cmd/worker/*`, `internal/orchestration/prepare.go` | منسق التنفيذ (Coordinator) |
| `P2-01` | `tests/contract/architecture_boundaries_test.go` (جديد), `.github/workflows/ci.yml` | `README.md`, `deploy/*` | منسق التنفيذ (Coordinator) |
| `P2-02` | `README.md`, `deploy/k8s/configmap.yaml` | `deploy/k8s/secret.example.yaml`, `.github/workflows/*` | منسق التنفيذ (Coordinator) |
| `P2-03` | `deploy/k8s/secret.example.yaml`, `docs/operations/PRODUCTION_RUNBOOK.md` (أو وثيقة الصلاحيات) | `README.md`, `deploy/k8s/configmap.yaml` | منسق التنفيذ (Coordinator) |
| `P3-01` | `internal/orchestration/prepare.go`, `internal/orchestration/processor_test.go` | `internal/persistence/postgres/*`, `cmd/*` | منسق التنفيذ (Coordinator) |
| `P3-02` | `internal/persistence/postgres/*`, `cmd/api/main.go`, `cmd/worker/bootstrap.go`, `cmd/admin/main.go`, `cmd/migrate/main.go`, `tests/testsupport/*` | `internal/orchestration/*`, `tests/contract/*` | منسق التنفيذ (Coordinator) |
| `P3-03` | تقارير التحقق والـ ARD فقط | كل ملفات الكود والإعدادات | منسق التنفيذ (Coordinator) |

---

## 5. اعتماد المراحل وإدارة التغييرات

### 5.1 معايير اعتماد المرحلة

| المرحلة | معايير الاعتماد الإلزامية | الدليل المطلوب |
| --- | --- | --- |
| `P1` | اكتمال `P1-01` و`P1-02` بتقارير ARD، ونجاح `go test -race -count=1 ./cmd/worker ./internal/config ./internal/engine/... ./internal/orchestration ./tests/contract`، وإثبات عدم حجب Outbox وتمرير `Principal` في `ReverseEntry` | تقارير `ARD-PA1-01.md` و`ARD-PA1-02.md` + مخرجات الأوامر الفعلية |
| `P2` | اكتمال `P2-01` و`P2-02` و`P2-03` بتقارير ARD، واجتياز `TestArchitectureImportBoundaries` في `go test ./tests/contract`، وتحديث توثيق الحافة وصلاحيات DB | تقارير `ARD-P2-01`..`ARD-P2-03` + سجل اختبار حدود الاستيراد |
| `P3` | اكتمال `P3-01` و`P3-02` و`P3-03` بتقارير ARD، ونجاح `gofmt`, `go vet ./...`, `go build ./...`, و`go test -race -count=1 ./...` مع اختبارات PostgreSQL 16 الحية عند توفرها | تقارير `ARD-P3-01`..`ARD-P3-03` + مخرجات البناء والاختبار الشامل |

### 5.2 سجل اعتماد المراحل

| المرحلة | الحالة | تاريخ التحقق | الأدلة والنتائج | النواقص/المخاطر |
| --- | --- | --- | --- | --- |
| `P1` | معتمدة | 2026-12-07 | نجح `go test -race -count=1 ./cmd/worker ./internal/config ./internal/engine/... ./internal/orchestration ./tests/contract` لجميع الحزم المشمولة؛ أكملت `P1-01` و`P1-02` تقارير ARD الخاصة بهما | لا يوجد نقص إجرائي ضمن بوابة P1 |
| `P2` | معتمدة | 2026-12-07 | نجح `go test -v -count=1 ./tests/contract`، نجح `go test -count=1 ./internal/config ./cmd/admin`، نجح `python3 scripts/check_docs_links.py`، وأكملت P2-01 وP2-02 وP2-03 تقارير ARD الخاصة بها | لا يوجد نقص إجرائي ضمن بوابة P2 |
| `P3` | معتمدة | 2026-12-07 | اعتماد P2 اكتمل بوابة الافتتاح؛ P3-01 وP3-02 وP3-03 معتمدة للتنفيذ ضمن الاعتماديات والملكية المحددة | التنفيذ والتحقق الفعليان لمهام P3 لم يبدأا بعد |

### 5.3 سجل تغييرات الخطة

| المعرّف | التاريخ | التغيير وسببه | الأثر على النطاق/الاعتماديات/التوازي/المخاطر | الموافقة | الحالة |
| --- | --- | --- | --- | --- | --- |
| `CHG-001` | 2026-12-07 | إنشاء الخطة الأولية استناداً إلى نتائج `ARCHITECTURE_AUDIT_REPORT_2026-12-07.md` | إنشاء 3 مراحل و8 مهام تغطي `ARCH-001`..`ARCH-008` | غير مطلوبة (إنشاء أولي) | مطبق |
| `CHG-002` | 2026-12-07 | إغلاق تنفيذ `P1-01` بفصل تيكّرات وقنوات Inbox وOutbox وإضافة تزامن محدود | تحديث حالة المهمة فقط؛ الاعتماد على `P1-02` واعتماد المرحلة `P1` يبقى قائماً | غير مطلوبة (إغلاق مهمة موثّق) | مطبق |
| `CHG-003` | 2026-12-07 | إغلاق تنفيذ `P1-02` بتمرير TenantID وActorID عبر ReversalGateway وإرفاق Principal قبل ReverseEntry/GetEntry | تحديث حالة المهمة والمرجع ARD؛ الاعتماد على P1-01 واعتماد المرحلة P1 يبقى قائماً | غير مطلوبة (إغلاق مهمة موثّق) | مطبق |
| `CHG-004` | 2026-12-07 | اعتماد مرحلة P1 بعد اكتمال P1-01 وP1-02 ونجاح بوابة الاختبار المحددة | فتح اعتماد مهام P2 بعد اكتمال اعتماد P1 | مطلوب ومتاح | مطبق |
| `CHG-004` | 2026-12-07 | اعتماد مرحلة P1 بعد اكتمال P1-01 وP1-02 ونجاح بوابة الاختبار المحددة | فتح اعتماد مهام P2 بعد اكتمال اعتماد P1 | مطلوب ومتاح | مطبق |
| `CHG-005` | 2026-12-07 | إغلاق `P2-02` بمواءمة توثيق معدل الطلب على مستوى Pod وIngress | تحديث حالة المهمة وإضافة دليل ARD؛ لا يغير منطق `RateLimiter` ولا يضيف Redis أو اعتماديات نشر جديدة | غير مطلوبة (إغلاق مهمة موثّق) | مطبق |
| `CHG-006` | 2026-12-07 | إغلاق `P2-01` بإضافة اختبارات حدود الاستيراد المعمارية وتشغيلها صراحةً في CI | تحويل قواعد العزل إلى بوابة آلية؛ لا يغير حزم الإنتاج | غير مطلوبة (إغلاق مهمة موثّق) | مطبق |
| `CHG-007` | 2026-12-07 | إغلاق `P2-03` بفصل DSN قراءة المحرك لـ `cmd/admin` وتوثيق دور PostgreSQL ذي صلاحية `SELECT` فقط | تحديث قالب الأسرار والنشر ودليل التشغيل، مع إبقاء fallback القديم إلى `ENGINE_DB_DSN` | غير مطلوبة (إغلاق مهمة موثّق) | مطبق |
| `CHG-008` | 2026-12-07 | اعتماد مرحلتي P2 وP3 بعد تحقق اكتمال P2-01 وP2-02 وP2-03 | P2 مغلقة واعتمادياً؛ فتحت P3 للتنفيذ، وتبقى P3-01 وP3-02 وP3-03 معلقة حتى اكتمالها واعتماد بوابة P3 النهائية | مطلوب ومتاح | مطبق |
| `CHG-009` | 2026-12-07 | إغلاق `P3-01` باستبدال معامل `interface{}` في `prepareClaimed` بمنفذ `CanonicalEventStore` صريح واشتقاقه مرة واحدة عند تركيب المعالجين | تحديث حالة المهمة وإضافة دليل ARD؛ لا تتغير واجهات `internal/persistence/postgres` ولا معاملة مخزن الحدث القياسي المعطل | غير مطلوبة (إغلاق مهمة موثّق) | مطبق |
| `CHG-010` | 2026-12-07 | إغلاق `P3-03` ببوابة تحقق شاملة موثقة للتنسيق والتحقق والبناء والاعتماديات | تحديث حالة P3-03 وإضافة دليل ARD؛ اختبارات PostgreSQL الحية متخطاة بوضوح لغياب DSN، ولا توجد تغييرات منطقية في مشروع الإنتاج | غير مطلوبة (إغلاق مهمة موثّق) | مطبق |
| `CHG-011` | 2026-12-07 | اعتماد المرحلة P3 بعد تحقق P3-01 وP3-02 وP3-03 وتطابق الأدلة مع معايير البوابة المتاحة | إغلاق المرحلة P3 واعتماد المعالجة المعمارية؛ اختبارات PostgreSQL الحية تبقى خارج الأدلة المتاحة لغياب DSN ولا تمنع الاعتماد وفق خطة P3-03 | مطلوبة ومكتملة | مطبق |
