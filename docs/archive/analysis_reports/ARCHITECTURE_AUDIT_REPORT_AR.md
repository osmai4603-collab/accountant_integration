# المراجعة المعمارية المستقلة للبرمجيات (Independent Software Architecture Review)

> [!NOTE]
> **وثيقة مؤرشفة:** هذا التقرير خط أساس تاريخي لتدقيق معمارية بتاريخ 2026-12-07. لا يُستخدم كمصدر للحالة الحالية؛ المصدر المعتمد هو [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md)، بينما تبقى سجلات الأدلة في [docs/ard](../../ard/).

> المشروع / المستودع: `accountant_integration` (`github.com/osmai4603-collab/accountant_integration`)  
> خط الأساس الأصلي: `20d7588` (فرع `main`)؛ إعادة التقييم: `HEAD c0313f6` مع تغييرات محلية غير ملتزمة<br>
> تاريخ المراجعة: `2026-12-07`  
> الدور النشط: `Independent Software Architecture Auditor` (مراجع معماري مستقل)  
> النطاق: المستودع الكامل (`cmd/*`, `internal/*`, `migrations/*`, `deploy/*`, `.github/workflows/ci.yml`, `tests/contract/*`, ووثائق المعمارية وعلى رأسها `docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md`)  
> نمط المراجعة: تدقيق أصلي استاتيكي؛ أضيفت إعادة تقييم واختبارات محلية في الملحق §20 دون تعديل الشيفرة في هذه الإعادة<br>
> خط الأساس (Baseline): `Baseline unavailable — تُنشئ هذه المراجعة نقطة الأساس المرجعية الأولية، ولا يُدّعى أي تحسن أو تراجع تاريخي.`

---

> **ملاحظة حالة النسخة:** الأقسام 1–19 تحفظ نتائج التدقيق التاريخية على `20d7588`. بعد تنفيذ خطط `ARCH-001`..`ARCH-008` (بحسب إفادة المالك)، تُعد حالة المعالجة الحالية ونتائج التحقق والقرارات التشغيلية في §20 المرجع الأحدث، وتحل محل أوصاف الحالة/التوصيات التاريخية عند التعارض. إعادة التقييم المحلية مبنية على `c0313f6` وملفات عمل غير ملتزمة؛ لذلك لا تمثل إثباتاً بأن هذه التغييرات دُمجت أو نُشرت.

## 1. التقييم التنفيذي (Executive Assessment)

- **التقييم العام:** يمتلك المشروع بنية معمارية منضبطة نسبياً على مستوى تقسيم الحزم الصغرى (`internal/contracts`, `internal/engine/port`, `internal/identity`, `internal/reconciliation`, `internal/security`, `internal/netguard`, `internal/tracecontext`, `internal/config`) مع خلوّ كامل من الدورات الاعتمادية (`0 SCC cycles`) وعزل فعّال لـ `accountant_engine` خلف `internal/engine/gateway` محمي باختبار حدود معماري في CI. **في المقابل، يكشف الفحص الميداني للشيفرة عن فجوات معمارية جوهرية تتناقض مع بعض الادعاءات الموثقة في `README.md` و`INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md`:** أبرزها اقتران `gateway` و`cmd/admin` المباشر بمحول تخزين المحرك الداخلي (`accountant_engine/storage/postgres`) وبقاعدة بياناته، وتسرّب منطق الأعمال وتنسيق الآثار الجانبية (مثل `Outbox`, `DLQ`, `Sequential Convoy`, وقواعد `Replay`) إلى طبقة التخزين (`internal/persistence/postgres/*`)، مع تداخل بين حزم التخزين عبر المستويات (`cmd/api -> postgres/admin` و`cmd/admin -> postgres/orchestration` و`postgres/admin -> postgres/ingestion`)، وازدواجية نماذج وتحققات `UFIS` بين `internal/admin` و`internal/rules`.
- **المعمارية المرصودة (Observed Architecture):** بنية **Modular Monolith** بلغة Go (34 حزمة إنتاجية تحت `cmd/` و`internal/`) تعتمد نمط **Ports & Adapters** جزئياً، وتُنشَر عبر ثلاث وحدات تشغيلية منفصلة (`cmd/api` لـ Data Plane، و`cmd/worker` لـ Worker Plane، و`cmd/admin` لـ Control Plane) بالإضافة إلى أداة الترحيل (`cmd/migrate`)، مع تكامل **In-Process** للمحرك المحاسبي `accountant_engine` عبر Go SDK + `storage/postgres`.
- **إحصاء النتائج حسب الشدة (Finding Counts):**
  - **Critical:** `0`
  - **High:** `2` (`ARCH-001`, `ARCH-002`)
  - **Medium:** `4` (`ARCH-003`, `ARCH-004`, `ARCH-005`, `ARCH-006`)
  - **Low:** `1` (`ARCH-007`)
  - **Informational:** `1` (`ARCH-008`)
- **أعلى المخاطر والقرارات المطلوبة:**
  1. فك الاقتران البنيوي بـ `accountant_engine/storage/postgres` وتحديث توثيق عزل `cmd/admin` عن المحرك (`ARCH-001`).
  2. إخراج منطق الأعمال وتنسيق الآثار الجانبية من `internal/persistence/postgres/*` وإعادة تموضع `StatusStore`, `AuditStore`, `ReconciliationStore` لمنع الترابط العابر للمستويات (`ARCH-002`).
  3. توحيد مصدر الحقيقة لنماذج والتحققات `UFIS` بين `internal/admin` و`internal/rules`/`internal/mapping` (`ARCH-003`).
- **قيود النطاق والمناطق غير المفحوصة بالكامل:** تم الفحص بوضع القراءة فقط (`Static evidence only`). لم تُشغّل اختبارات PostgreSQL الحية أو حاويات Docker محلياً؛ كما أن الكود المصدري لمستودع `accountant_engine` الخارجي غير متاح داخل هذا المستودع (يُستورد كحزمة Go خارجية `v1.0.0`).
- **قيود التنفيذ الآمن (Safe-Execution Limitations):** التزاماً ببروتوكول `SAFE_EXECUTION_PROTOCOL.md`، اقتصرت الأوامر المنفذة على الفحص الاستاتيكي (`go list`, `git`, `wc`, `ls`, `find`) دون تشغيل اختبارات تعدّل قواعد بيانات أو تصل إلى الشبكة.

---

## 2. أهداف النظام وسمات الجودة (System Goals and Quality Attributes)

- **الغرض والقدرات الحرجة:** طبقة تكامل محاسبي مستقلة تستقبل أحداث الأعمال من الأنظمة القطاعية (POS / ERP / WMS / MES) عبر Webhooks أو REST Pull أو Batch Import، تحفظها بشكل دائم (`Inbox`)، تطبّعها وتتحقق منها، تقيّم قواعد الأهلية المؤرخة وتشتق أحداثاً مالية (`0 / 1 / N` ضمن منظومة UFIS)، تترجمها إلى مسودات قيود وترسلها إلى `accountant_engine` مع ضمان عدم التكرار، إدارة الفشل (`Retry`, `DLQ`, `Replay`, `Outbox`)، والمطابقة ثلاثية الأطراف والتدقيق الإداري.
- **المستخدمون والجهات الفاعلة:** الأنظمة القطاعية المتصلة (Producers/Consumers)، مشغلو المنصة والمدققون (`READ_ONLY_AUDIT`, `REPLAY_OPERATOR`, `CONFIG_ADMIN`)، والمحرك المحاسبي `accountant_engine`.
- **القيود وبيئة التشغيل:** Go `1.26.0`، PostgreSQL 16 (قاعدتان منفصلتان في الإنتاج: `accountant_integration` و`accountant_engine` وفق `deploy/compose/docker-compose.prod.yml`)، حاويات غير جذرية (`UID/GID 65532`)، وKubernetes/Docker Compose.

| السمة / الهدف (Attribute / Goal) | الحالة | المصدر | السيناريو / مقياس الاستجابة | الدعم المعماري / الدليل | المقايضة أو الفجوة | الثقة |
| --- | --- | --- | --- | --- | --- | --- |
| **العزل المعماري عن المحرك (`Interoperability / Modifiability`)** | `Explicit` | `README.md`, `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` §2.10 | تغيير داخلي في `accountant_engine` لا يكسر المكونات الداخلية للتكامل | `internal/engine/gateway` + `tests/contract/architecture_boundaries_test.go` | يعتمد `gateway` على `accountant_engine/storage/postgres` (غير `pkg/*`) و`cmd/admin` يتصل بقاعدة المحرك مباشرة (`ARCH-001`) | High |
| **فصل المسؤوليات والاعتماد نحو الداخل (`Modifiability`)** | `Explicit` | `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` §3, §5 | عدم تسرب منطق الأعمال إلى `persistence` أو الاعتماد العكسي | نواة `Level 0` بـ `Ce=0`، و`0 SCC cycles` | تسرب منطق `Sequential Convoy` و`Outbox`/`DLQ`/`Replay` داخل `persistence/postgres` وتداخل حزم المحوّلات (`ARCH-002`) | High |
| **موثوقية التسليم ومنع التكرار (`Reliability / Data Integrity`)** | `Explicit` | `README.md`, `CURRENT_PROJECT_STATUS.md`, `internal/persistence/postgres/ingestion/lifecycle_store.go` | عدم فقدان أو تكرار الترحيل عند تعطل عامل أو إعادة الإرسال | `Inbox` idempotency، `fencing_token`، `version` CAS، `Check-Before-Replay` | خطر Head-of-Line Blocking في `Sequential Convoy` عند `TERMINAL_FAILED` (`ARCH-005`) | High |
| **الأمان وعزل المستأجرين والتدقيق (`Security / Privacy`)** | `Explicit` | `internal/security/principal.go`, `internal/netguard`, `audit_store.go` | عزل `tenant_id`/`company_id`، منع SoD، حماية SSRF، سجل تدقيق غير قابل للتعديل | `ActorPrincipal.Validate()`، سلسلة تجزئة SHA-256 + `pg_advisory_xact_lock`، حجب الأسرار | مقايضة أداء: قفل استشاري على مستوى `tenant_id` يسلسل كتابات التدقيق لكل مستأجر | High |
| **الاستعداد التشغيلي وقابلية الرصد (`Deployability / Observability`)** | `Explicit` | `internal/server/lifecycle.go`, `cmd/worker/main.go`, `deploy/` | `Drain` ثم `Shutdown` وتنظيف الموارد بترتيب عكسي؛ `/readyz` و`/metrics` | `server.RunHTTPServer`، `HealthRegistry`، `CachedMetricsSource` | تنظيف الموارد مؤجَّل الآن لكل مسارات الخروج بعد نجاح تهيئة العامل (`ARCH-007` مغلق) | High |
| **أهداف الكمون والإنتاجية (`Performance / Scalability SLOs`)** | `Unknown` | لم يُرصد SLO رقمي صريح للكمون أو TPS في الوثائق المفحوصة | غير محدد (`Unknown`) | `WORKER_CONCURRENCY`, `FOR UPDATE SKIP LOCKED`, `RateLimiter` | `RetryBudget` و`CircuitBreaker` و`RateLimiter` محلية لكل نسخة (موثق في `README.md`) | Medium |

---

## 3. مصفوفة تغطية المستودع (Repository Coverage Matrix)

| المجال (Area) | النطاق المتوقع | الحالة | الأدلة المفحوصة | الاستثناءات / الفجوات | السبب / القيود |
| --- | --- | --- | --- | --- | --- |
| **حدود المستودع والبيانات الوصفية** | `go.mod`, `Makefile`, `Dockerfile`, `.github/workflows/ci.yml` | `Inspected` | قراءة كاملة لـ `go.mod`, `Makefile`, `ci.yml` | — | — |
| **نقاط الدخول والتركيب (`cmd/*`)** | `cmd/api`, `cmd/worker`, `cmd/admin`, `cmd/migrate` | `Inspected` | `cmd/api/main.go`, `cmd/api/status.go`, `cmd/admin/main.go`, `cmd/worker/main.go`, `cmd/worker/bootstrap.go`, رسم `go list` | لم تُفحص تفاصيل `pull_job_builder.go` سطراً بسطر | كافٍ لتقييم التركيب ودورة الحياة |
| **النواة والعقود (`contracts`, `engine/port`)** | `internal/contracts`, `internal/engine/port` | `Inspected` | `contracts/lifecycle_fsm.go`, رسم التبعيات عبر `go list` | لم تُفحص جميع ملفات `contracts/` سطراً بسطر | تغطية كافية لحدود النواة |
| **بوابة المحرك (`engine/gateway`)** | `internal/engine/gateway/*` | `Inspected` | `gateway.go`, `runtime.go`, `status_source.go`, رسم التبعيات | كود `accountant_engine` المصدري غير موجود محلياً | مستورد كاعتمادية خارجية `v1.0.0` |
| **التنسيق والنطاق (`orchestration`, `rules`, `admin`, `reliability`, `ingestion`)** | الحزم الأساسية في `internal/` | `Partial` | `processor.go`, `ufis_processor.go`, `ufis_posting.go`, `ingestion/service.go`, `reliability/outbox.go`, `replay.go`, `admin/handler.go`, `connectors.go`, `ufis_handler.go`, `ufis.go`, `ufis_validation.go`, `rules/rule.go`, `security/principal.go` | لم تُفحص كل أسطر `mapping/derived.go` و`derivation/derivation.go` و`normalization/` و`validation/` تفصيلياً | كافٍ لتحديد تداخل الحدود وازدواجية `UFIS` |
| **طبقة التخزين والهجرات (`persistence/postgres/*`, `migrations/`)** | محولات PostgreSQL الـ 7 والهجرات `000001`–`000014` | `Partial` | `admin_store.go`, `replay_store.go`, `status_store.go`, `connector_admin_store.go`, `lifecycle_store.go`, `reconciliation_store.go`, `audit_store.go`, `ufis_admin_store.go`, `000014*.up.sql` | لم تُفحص كل ملفات `migrations/` الـ 14 ولا `ufis_posting_store.go` بالكامل | تم فحص الملفات الحرجة ذات الترابط العالي |
| **الاختبارات وقواعد المعمارية (`tests/*`)** | `tests/contract`, `tests/integration`, `tests/e2e` | `Partial` | `tests/contract/architecture_boundaries_test.go` | لم تُشغّل الاختبارات فعلياً (`Not run`) | التزاماً بـ `SAFE_EXECUTION_PROTOCOL.md` (قراءة فقط) |
| **النشر والتشغيل (`deploy/*`)** | `deploy/compose/*`, `deploy/k8s/*` | `Partial` | `docker-compose.prod.yml`, `deploy/k8s/ingress.yaml` | لم تُفحص بقية ملفات `k8s/*.yaml` و`monitoring/` | كافٍ للتحقق من الطوبولوجيا وفصل الشبكات |
| **التوثيق والمواصفات (`docs/*`, `README.md`, `CURRENT_PROJECT_STATUS.md`)** | المواصفات وحالة المشروع | `Inspected` | `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` (كاملة)، `README.md`، `CURRENT_PROJECT_STATUS.md` | وثائق `docs/archive/*` مستبعدة كمصادر مؤرشفة | حسب توصيف المستودع نفسه |

---

## 4. خريطة النظام والمعمارية والاعتماديات (System and Architecture Map)

- **المكونات ونقاط الدخول:**
  - `cmd/api` (**Data Plane**): يستقبل Webhooks (`POST /v1/inbound/{connector}/events`) واستعلامات الحالة (`GET /v1/inbound/{connector}/events/{event_id}`) مع تحقق HMAC وتحديد معدل محلي (`RateLimiter`).
  - `cmd/worker` (**Worker Plane**): يشغّل حلقات سحب `Inbox` (`orchestration.Processor` + `UFISProcessor`)، وتسليم `Outbox` (`reliability.OutboxRelay`)، ومجدول `REST Pull` (`pull_scheduler.go`)، وخادم صحة/مقاييس اختياري (`WORKER_HEALTH_ADDR`).
  - `cmd/admin` (**Control Plane**): واجهة إدارية محمية بـ JWT (`HS256`) + RBAC + SoD لإدارة الأنظمة المتصلة، قواميس `UFIS`، المطابقة، إعادة التشغيل (`Replay`)، وعرض الأحداث.
  - `cmd/migrate`: أداة تطبيق وفحص هجرات SQL (`000001`–`000014`).
- **البيانات وملكيتها:**
  - قاعدة بيانات `accountant_integration` (PostgreSQL 16): تملك جداول `inbox_events`, `outbox_messages`, `dead_letter_events`, `event_processing_attempts`, `engine_submissions`, `normalization_records`, `derived_financial_events`, `derivation_decisions`, `posting_sets`, `ufis_*`, `connected_systems`, `audit_records`.
  - قاعدة بيانات `accountant_engine`: مملوكة للمحرك، ويصل إليها `cmd/worker` (قراءة وكتابة عبر `sdk.Engine` + `storage/postgres`) و`cmd/admin` (قراءة عبر `gateway.OpenEngineStatusSource` + `storage/postgres`).
- **نموذج الرسم البياني للاعتماديات (Dependency Graph Contract):**
  - **المستوى:** حزم Go الإنتاجية (`cmd/*` و`internal/*`، باستثناء `*_test.go` و`internal/persistence/postgres/testutil`).
  - **العقد:** 34 حزمة Go داخلية/تطبيقية.
  - **الاتجاه ودلالة الحواف:** `consumer -> dependency` عبر عبارات `import` الاستاتيكية المستخرجة بأمر `go list -json`.
  - **روابط وقت التشغيل غير المرئية استاتيكياً:** اتصال `cmd/worker` و`cmd/admin` بقاعدة `accountant_engine` عبر DSNs في البيئة، وقراءة أسرار الموصلات من متغيرات البيئة `CONNECTOR_SECRET_REF_*`.

```text
[cmd/api (Data Plane)] ──▶ [ingestion, connectors, server, postgres/ingestion, postgres/connectors, postgres/admin (!)]
[cmd/worker (Worker)]   ──▶ [orchestration, reliability, derivation, rules, mapping, connectors, engine/gateway, postgres/*]
[cmd/admin (Control)]   ──▶ [admin, security, reconciliation, reliability, engine/gateway (!), postgres/admin, postgres/connectors, postgres/ufis, postgres/orchestration (!)]
```

---

## 5. نقاط القوة المعمارية المثبتة (Demonstrated Architecture Strengths)

| نقطة القوة | الدليل من الكود | القيمة العملية / سمة الجودة المدعومة |
| --- | --- | --- |
| **خلو تام من الدورات الاعتمادية (`0 SCC Cycles`)** | ناتج `go list -json` + خوارزمية Tarjan على 34 حزمة (`SCC Cycles: []`) | قابلية البناء المستقل والوضوح الهيكلي (`Modifiability`) |
| **نواة صفرية التبعيات (`Level 0`)** | `contracts`, `engine/port`, `identity`, `reconciliation`, `security`, `tracecontext`, `netguard`, `config` جميعها بـ `Ce = 0` | ثبات اللغة المشتركة (`Ubiquitous Language`) ومنع تلوث النطاق (`Modifiability`) |
| **جدار عزل موثّق ومختبر لـ SDK المحرك** | `tests/contract/architecture_boundaries_test.go:122-128` يقيد استيراد `accountant_engine` بـ `internal/engine/gateway` فقط | حصر تغيير عقود SDK المحرك في حزمة واحدة (`Interoperability`) |
| **سلسلة تدقيق غير قابلة للتلاعب** | `internal/persistence/postgres/orchestration/audit_store.go:46-90` (`pg_advisory_xact_lock` + SHA-256 hash chain) + مشغلات منع التعديل في DB | قابلية التدقيق والسلامة الجنائية (`Security / Auditability`) |
| **حماية SSRF وفصل الصلاحيات (SoD) ومحدد معدل مقيد الذاكرة** | `internal/netguard`، `internal/security/principal.go:63-66`، `internal/server/rate_limit.go:35,81-90` (`defaultMaxBuckets = 10_000`) | تقليص سطح الهجوم ومنع استنزاف الذاكرة (`Security / Reliability`) |
| **تسييج العمال والتعامل الآمن مع التزامن** | `fencing_token` + `version` CAS + `FOR UPDATE OF q SKIP LOCKED` في `lifecycle_store.go:62,88-96` | منع المعالجة المزدوجة وتضارب العمال (`Data Integrity`) |

---

## 6. مقاييس المعمارية وخط الأساس (Architecture Metrics and Baseline / Trends)

- **خط الأساس:** `Baseline unavailable — هذه المراجعة تؤسس نقطة الأساس الأولية.`
- **أداة ومنهجية القياس:** فحص استاتيكي عبر `go list -json ./cmd/... ./internal/...` (Go `1.26.3 linux/amd64`) على الالتزام `20d7588` بتاريخ `2026-12-07`، باستبعاد ملفات الاختبار وحزمة `testutil`. الصيغة: `I = Ce / (Ca + Ce)`.

| الحزمة / الوحدة | Ca (وارد) | Ce (صادر) | Instability (I) | التفسير المعماري والملاحظات | القيود |
| --- | --- | --- | --- | --- | --- |
| `internal/contracts` | `12` | `0` | `0.00` | نواة مستقرة (`Shared Kernel`) ذات أعلى استقطاب وارد | استاتيكي فقط |
| `internal/engine/port` | `7` | `0` | `0.00` | عقد مجرد مستقر يفصل التطبيق عن المحرك | استاتيكي فقط |
| `internal/reliability` | `6` | `4` | `0.40` | محور اعتمادية، لكنه يحمل `net/http` عبر `SigningPublisher` (`ARCH-006`) | استاتيكي فقط |
| `internal/orchestration` | `4` | `11` | `0.73` | `Fan-Out` عالٍ مقصود كمنسّق، لكنه منقسم بين مساري P2 وP6 | استاتيكي فقط |
| `internal/persistence/postgres/orchestration` | `2` | `9` | `0.82` | **شذوذ معماري:** يحوي `AuditStore` و`ReconciliationStore` غير التابعين لـ `orchestration` (`ARCH-002`) | استاتيكي فقط |
| `internal/persistence/postgres/admin` | `2` | `7` | `0.78` | **شذوذ معماري:** يستورد `postgres/ingestion` ويستضيف `StatusStore` الخاص بـ Data Plane (`ARCH-002`) | استاتيكي فقط |
| `internal/persistence/postgres/ingestion` | `3` | `5` | `0.62` | يحوي منطق `Sequential Convoy` وتفريخ `Outbox`/`DLQ` في SQL (`ARCH-002`) | استاتيكي فقط |
| `cmd/worker` | `0` | `20` | `1.00` | Composition Root طبيعي، يركّب 20 حزمة داخلية | استاتيكي فقط |
| `cmd/admin` | `0` | `13` | `1.00` | يركّب `internal/engine/gateway` و`postgres/orchestration` خلافاً لعزله المعلن (`ARCH-001`, `ARCH-002`) | استاتيكي فقط |
| `cmd/api` | `0` | `10` | `1.00` | يركّب `postgres/admin` لجلب `StatusStore` (`ARCH-002`) | استاتيكي فقط |
| مؤشر التماسك الرقمي (`Cohesion`) | — | — | `Not measured` | يُقيّم نوعياً في القسم 9 (لا يُخترع رقم تماسك اصطناعي) | قاعدة المنهجية |

---

## 7. النتائج المعمارية (Findings)

### ARCH-001 — اقتران مباشر بتخزين المحرك الداخلي (`accountant_engine/storage/postgres`) وقاعدة بياناته من `cmd/admin` و`gateway` مع انحراف التوثيق

- **تصنيف الدليل (Evidence classification):** `Confirmed finding`
- **الشدة (Severity):** `High`
- **الثقة (Confidence):** `High` — تحقق مباشر من `import` في ملفات الإنتاج ونقاط الدخول والتوثيق.
- **حالة دورة الحياة (Lifecycle status):** `Open`
- **الاحتمالية (Likelihood 1–5):** `3` (`Plausible` — خلال دورة الترقية/الإصدار القادمة لـ `accountant_engine`)
- **الأثر (Impact 1–5):** `4` (`Major` — كسر بناء متعدد الخدمات وتقييد نشر/أمان `cmd/admin`)
- **مؤشر المخاطرة (Risk Index):** `12` (`High` triage band)
- **نطاق الانفجار (Blast radius):** `internal/engine/gateway`, `cmd/worker`, `cmd/admin`, ونموذج نشر Control Plane.
- **حالة التحقق:** `Static evidence only`
- **المكونات المتأثرة:** `internal/engine/gateway/runtime.go`, `internal/engine/gateway/status_source.go`, `cmd/admin/main.go`, `README.md`, `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md`.
- **سمة الجودة / الحد المتأثر:** `Interoperability` / حد العزل بين السياقين المحدودين (`accountant_integration` و`accountant_engine`).
- **الحالة المرصودة (Observed condition):** تستورد حزمة `internal/engine/gateway` الحزمة الداخلية/التخزينية `github.com/osmai4603-collab/accountant_engine/storage/postgres` مباشرة، كما يستورد `cmd/admin` حزمة `gateway` ويفتح اتصال PostgreSQL مباشر إلى قاعدة بيانات المحرك (`ENGINE_ADMIN_READONLY_DB_DSN`).
- **الأدلة:**
  - `internal/engine/gateway/runtime.go:10` و`status_source.go:9`: `import enginepostgres "github.com/osmai4603-collab/accountant_engine/storage/postgres"`.
  - `cmd/admin/main.go:17,47-49,59`: استيراد `internal/engine/gateway` وطلب `ENGINE_ADMIN_READONLY_DB_DSN` ثم استدعاء `gateway.OpenEngineStatusSource`.
  - `README.md:3`: يدّعي الربط عبر الواجهات العامة فقط (`pkg/sdk`, `pkg/api/v1`, `pkg/spi/*`)؛ و`README.md:22`: يصف `cmd/admin` بأنه «المعزول عن مسار الاستقبال والمحرك».
  - `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md:251`: «لا يتصل بالمحرك مباشرةً».
- **الأدلة المضادة المدروسة (Counter-evidence considered):** في `status_source.go:12-15` يبرر التعليق أن وجود `OpenEngineStatusSource` داخل `gateway` يعزل `cmd/admin` عن مخطط المحرك، كما يفرض `cmd/admin` استخدام `ENGINE_ADMIN_READONLY_DB_DSN` (للقراءة فقط). لكن ذلك يعزل الاسم البرمجي فقط ولا يمنع الاقتران الفيزيائي بقاعدة بيانات المحرك أو الاعتماد على `storage/postgres` غير المصنّفة ضمن `pkg/*`.
- **سيناريو الفشل أو التغيير:** أي تعديل في مخطط جداول `Idempotency` داخل `accountant_engine` أو تغيير توقيع `enginepostgres.NewWithPool` يفرض إعادة ترجمة ونشر متزامن لـ `cmd/worker` و`cmd/admin` معاً، ويمنع عزل شبكة قاعدة بيانات المحرك عن Control Plane.
- **التوصية:**
  1. تصحيح `README.md` و`INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` فوراً لتعكس الواقع الحالي (أن `cmd/admin` يقرأ حالة المحرك عبر `gateway` وDSN للقراءة فقط، وأن `gateway` يعتمد على `storage/postgres`).
  2. على المدى البنيوي: توفير واجهة قراءة حالة رسمية ضمن `accountant_engine/pkg/sdk` أو واجهة خدمة/API معزولة، وإلغاء الحاجة لفتح `pgxpool` مباشر إلى قاعدة المحرك من `cmd/admin`.
- **مخاطر الترحيل:** نقل `StatusReader` إلى API/SDK يتطلب تنسيقاً مع مستودع `accountant_engine` وضبط مهلات الشبكة عند استعلامات `Replay`.
- **معايير التحقق:** غياب استيراد `accountant_engine/storage/postgres` من `internal/engine/gateway`، وعدم احتياج `cmd/admin` إلى `ENGINE_ADMIN_READONLY_DB_DSN` أو تطابق التوثيق مع السلوك الفعلي.

---

### ARCH-002 — تسرب منطق الأعمال وتنسيق الآثار الجانبية إلى `internal/persistence/postgres/*` وتداخل حزم المحوّلات

- **تصنيف الدليل:** `Confirmed finding`
- **الشدة:** `High`
- **الثقة:** `High` — مدعوم بقراءة مباشرة لـ 4 حزم تخزين ونقاط الدخول.
- **حالة دورة الحياة:** `Resolved`
- **الاحتمالية (1–5):** `4` (`Likely` — أي تعديل في قواعد `Replay` أو `Sequential Convoy` أو `Status` سيمس SQL مباشرة)
- **الأثر (1–5):** `3` (`Material` — صعوبة الاختبار المعزول، وترابط عابر للمستويات، وخرق حدود `§2.13`)
- **مؤشر المخاطرة:** `12` (`High` triage band)
- **نطاق الانفجار:** `persistence/postgres/ingestion`, `persistence/postgres/admin`, `persistence/postgres/orchestration`, `persistence/postgres/connectors`, `cmd/api`, `cmd/admin`.
- **حالة التحقق:** `Static evidence only`
- **الحالة المرصودة:** تحتوي محولات PostgreSQL على قواعد أعمال وتنسيق آثار جانبية، وتستدعي بعضها بعضاً، وتستضيف مخازن تنتمي لسياقات أخرى.
- **الأدلة:**
  1. `internal/persistence/postgres/ingestion/lifecycle_store.go:40-62`: يضمّن قواعد أهلية الحالات، واستعلام `EXISTS` على جدول `posting_sets` (المملوك لـ UFIS)، ومنطق `Sequential Convoy` (`ordering_key`)، وتحديث `retry_attempt` داخل SQL؛ والأسطر `147-161` تنسق تسجيل `dead_letter_events` و`engine_submissions` وإدراج إشعارات `outbox_messages` (بالربط مع `connected_systems`) تلقائياً عند الانتقالات.
  2. `internal/persistence/postgres/admin/replay_store.go:56-65`: ينشئ `ingestionpostgres.NewLifecycleStore(s.pool)` داخل `MarkReplayPosted` (تبعية محوّل لمحوّل آخر)، والأسطر `69-120` تنفذ قواعد أهلية `Replay` وتعدّل حقل `idempotency_key` داخل `envelope` JSONB باستخدام `jsonb_set`.
  3. `internal/persistence/postgres/admin/status_store.go`: ينفذ `ingestion.StatusService` داخل `persistence/postgres/admin`، ما يجبر `cmd/api/main.go:18,78` (Data Plane) على استيراد حزمة `admin` التخزينية.
  4. `internal/persistence/postgres/orchestration/audit_store.go` و`reconciliation_store.go`: يضعان تخزين `security.AuditLogStore` و`reconciliation` داخل `postgres/orchestration`، ما يرفع `Ce` لها إلى `9` ويجبر `cmd/admin/main.go:21,95,101` على استيراد `postgres/orchestration`.
  5. `internal/persistence/postgres/connectors/connector_admin_store.go:15`: يستورد `internal/admin` (طبقة المستوى 3) بدلاً من فصل عقود إدارة الموصلات.
- **الأدلة المضادة المدروسة:** استخدام معاملة SQL واحدة (`tx`) في `LifecycleStore.Transition` يضمن الذرية (Atomicity) بين تحديث الحالة وتسجيل المحاولة و`Outbox` و`DLQ` دون الحاجة إلى Distributed Transaction. هذا هدف صحيح، لكن يمكن تحقيقه بتمرير «نية الآثار الجانبية» الصريحة من `orchestration` (Unit of Work / Outbox intent) بدلاً من أن يقرر محوّل SQL متى يكتب في `outbox_messages` أو `dead_letter_events`.
- **التوصية:**
  1. **تخفيف فوري (منخفض المخاطر):** نقل `status_store.go` من `postgres/admin` إلى `postgres/ingestion` (فك تبعية `cmd/api -> postgres/admin`)، ونقل `audit_store.go` و`reconciliation_store.go` من `postgres/orchestration` إلى `postgres/security` (أو `admin`) و`postgres/reconciliation`.
  2. **معالجة هيكلية:** إزالة استدعاء `ingestionpostgres.NewLifecycleStore` من `ReplayStore` عبر منفذ مشترك أو حقن التبعية، ونقل قرارات `Outbox`/`DLQ` وإعادة الترتيب إلى واجهات صريحة يطلبها `orchestration`/`reliability`.
- **معايير التحقق:** `cmd/api` لا يستورد `postgres/admin`؛ `cmd/admin` لا يستورد `postgres/orchestration`؛ ولا تستورد أي حزمة تحت `persistence/postgres/*` حزمة شقيقة لها، مع إضافة قواعد في `tests/contract/architecture_boundaries_test.go`.

---

### ARCH-003 — ازدواجية نماذج وقواعد التحقق لـ `UFIS` بين `internal/admin` و`internal/rules` مع تباين قواعد القبول

- **تصنيف الدليل:** `Confirmed finding`
- **الشدة:** `Medium`
- **الثقة:** `High`
- **حالة دورة الحياة:** `Open`
- **الاحتمالية (1–5):** `3` (`Plausible` — عند إنشاء أو تعديل قاعدة UFIS عبر API الإداري)
- **الأثر (1–5):** `3` (`Material` — قبول قاعدة في Control Plane ثم فشلها الحتمي في Worker)
- **مؤشر المخاطرة:** `9` (`Moderate` triage band)
- **نطاق الانفجار:** `internal/admin`, `internal/rules`, مسار معالجة UFIS في `cmd/worker`.
- **حالة التحقق:** `Static evidence only`
- **الحالة المرصودة:** تعيد `internal/admin/ufis.go` تعريف هياكل `FinancialRuleDefinition` و`AccountingMappingDefinition` ودالة `ValidateUFISDefinition` بشكل منفصل عن `internal/rules/rule.go`، وبقواعد تحقق أضعف وأكثر بدائية.
- **الأدلة:**
  - `internal/admin/ufis.go:26-57,91-127`: يفحص `EligibilityPredicate` عبر `strings.Contains(..., "account_id")`، ويقبل أي قيمة غير فارغة لـ `MeasurementBasis`.
  - `internal/rules/rule.go:90`: يشترط `strings.TrimSpace(r.MeasurementBasis) == "TRANSACTION_AMOUNT"`.
- **الأدلة المضادة المدروسة:** تسعى `internal/admin` إلى تجنب استيراد `internal/rules` و`internal/mapping` للحفاظ على فصل ظاهري في الرسم البياني. لكن هذا الفصل الشكلي أنتج **انجرافاً دلالياً (Semantic Drift)** بين بوابة الإدخال الإدارية ومحرك التقييم.
- **التوصية:** نقل عقود تعريفات القواعد والخرائط وقواعد صحتها المشتركة إلى `internal/rules` / `internal/mapping` (أو استدعاء `rules.Rule.Validate()` من طبقة تطبيق `admin`) لضمان تطابق التحقق وقت الإنشاء مع التحقق وقت التشغيل.
- **معايير التحقق:** اختبار وحدة يثبت أن أي قاعدة يقبلها `admin.ValidateUFISDefinition` تجتاز `rules.Rule.Validate()` دون رفض.

---

### ARCH-004 — خلط طبقة النقل (`net/http`) بمنطق التطبيق والتخويل في `internal/admin` و`cmd/api`

- **تصنيف الدليل:** `Confirmed finding`
- **الشدة:** `Medium`
- **الثقة:** `High`
- **حالة دورة الحياة:** `Open`
- **الاحتمالية (1–5):** `3` (`Plausible`)
- **الأثر (1–5):** `3` (`Material` — صعوبة إعادة الاستخدام واختبار حالات الاستخدام بدون HTTP)
- **مؤشر المخاطرة:** `9` (`Moderate` triage band)
- **نطاق الانفجار:** `internal/admin/*`, `cmd/api/status.go`.
- **حالة التحقق:** `Static evidence only`
- **الحالة المرصودة:** تدمج `internal/admin` تسجيل مسارات `http.ServeMux`، وفك JSON، وفحص RBAC/Tenant، وتسجيل التدقيق، وتنفيذ العمليات داخل دوال `http.Handler`؛ بينما يضع `cmd/api/status.go` منطق التحقق من توقيع HMAC لطلبات الحالة داخل حزمة `main`.
- **الأدلة:**
  - `internal/admin/handler.go:62-175`, `connectors.go:41-120`, `ufis_handler.go:14-90`.
  - `cmd/api/status.go:74-145`: `verifyStatusSignature`, `canonicalStatusPayload`, `statusScopedSecretProvider` معرفة في `package main` بدلاً من `internal/connectors`.
- **الأدلة المضادة المدروسة:** المشروع متوسط الحجم (`~22K` سطر إنتاجي)، ووضع المعالجات مباشرة في `admin` يقلل من الطبقات الوسيطة (`Boilerplate`). لكنه يتعارض مع ادعاء `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` §2.1 بفصل مسؤولية التحقق من التوقيع داخل `connectors`، ويعوق اختبار حالات استخدام `admin` بعيداً عن `net/http`.
- **التوصية:** نقل `verifyStatusSignature` إلى `internal/connectors` كأداة تحقق موحدة لـ Status API، وفصل خدمات التطبيق في `internal/admin` عن غلاف `http.Handler` عند أول تعديل جوهري على مسارات الإدارة.
- **معايير التحقق:** خلو `cmd/api/status.go` من حسابات HMAC مباشرة واعتماده على منفذ في `internal/connectors`.

---

### ARCH-005 — خطر توقف طابور المفتاح الترتيبي (Head-of-Line Blocking) في `Sequential Convoy`

- **تصنيف الدليل:** `Strong inference` (مبني على استعلام SQL؛ التحقق التشغيلي يعتمد على قيم `ordering_key` المرسلة من الأنظمة القطاعية)
- **الشدة:** `Medium`
- **الثقة:** `Medium` — سلوك الاستعلام مؤكد، لكن استخدام `ordering_key` في الإنتاج غير مرصود.
- **حالة دورة الحياة:** `Open`
- **الاحتمالية (1–5):** `2` (`Unlikely` — يتطلب استخدام `ordering_key` مع حدوث فشل نهائي غير معاد تشغيله)
- **الأثر (1–5):** `4` (`Major` — توقف معالجة أحداث لاحقة لنفس المفتاح/الشركة حتى التدخل اليدوي)
- **مؤشر المخاطرة:** `8` (`Moderate` triage band)
- **نطاق الانفجار:** جميع الأحداث التي تتشارك نفس `ordering_key` في `inbox_events`.
- **حالة التحقق:** `Static evidence only`
- **الأدلة:** `internal/persistence/postgres/ingestion/lifecycle_store.go:53-59` يمنع سحب أي حدث لاحق إذا وُجد حدث أقدم بنفس `ordering_key` في حالة ليست ضمن `('POSTED', 'REJECTED', 'NO_FINANCIAL_IMPACT')`. الحالتان `TERMINAL_FAILED` و`ENGINE_REJECTED` ليستا ضمن الاستثناءات.
- **الأدلة المضادة المدروسة:** إيقاف الطابور عند فشل حدث سابق قد يكون مقصوداً لحفظ الترتيب المحاسبي الصارم (مثل تسلسل الجرد أو الفواتير) حتى يتدخل المشغّل. لكن غياب التوثيق الصريح لهذه المقايضة أو وجود تنبيه مخصص لتوقف القافلة (`Convoy Stall`) يرفع خطر التعطل الصامت.
- **التوصية:** توثيق سياسة التوقف عند `TERMINAL_FAILED`/`ENGINE_REJECTED` بوضوح، وإضافة مقياس/تنبيه تشغيلي يرصد الأحداث المحتجزة بسبب `ordering_key` متعثر، أو توفير خيار تجاوز/فصل القافلة عند الضرورة.
- **معايير التحقق:** توثيق القرار المعماري، ووجود اختبار تكامل يوضح السلوك المعتمد عند دخول حدث في `TERMINAL_FAILED` ضمن `ordering_key`.

---

### ARCH-006 — اختلاط مسؤولية النقل (`net/http`) مع حزمة `internal/reliability` وارتفاع الترابط الصادر في `internal/orchestration`

- **تصنيف الدليل:** `Confirmed finding`
- **الشدة:** `Medium`
- **الثقة:** `High`
- **حالة دورة الحياة:** `Open`
- **الاحتمالية (1–5):** `2` (`Unlikely` في المدى القريب)
- **الأثر (1–5):** `3` (`Material` — تعقيد التعديل والاختبار)
- **مؤشر المخاطرة:** `6` (`Moderate` triage band)
- **نطاق الانفجار:** `internal/reliability`, `internal/orchestration`.
- **حالة التحقق:** `Static evidence only`
- **الأدلة:**
  - `internal/reliability/outbox.go:96-211`: ينفذ `SigningPublisher` (عميل HTTP، التحقق من HTTPS، قائمة المضيفين، وتوقيع HMAC) داخل حزمة `reliability` المصنفة في `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md:386` ضمن المستوى 2.
  - `internal/orchestration`: تبلغ `Ce = 11` (`I = 0.73`) وتدير مسارين متوازيين (`Processor` لمسار P2 و`UFISProcessor` لمسار P6).
- **الأدلة المضادة المدروسة:** ارتفاع `Ce` في `orchestration` مبرر جزئياً لكونها المنسق المركزي للتدفق، كما أن `OutboxRelay` يعرّف واجهة `OutboxPublisher` مما يسمح بحقن بديل.
- **التوصية:** فصل `SigningPublisher` إلى محوّل بنية تحتية مستقل (مثلاً `internal/adapters/outboxhttp` أو داخل `connectors`/نقل خارجي) مع إبقاء `OutboxRelay` والواجهات في `reliability`؛ وتوحيد/تبسيط مسار P2 عند اكتمال الترحيل إلى UFIS.
- **معايير التحقق:** خلو `internal/reliability` من استيراد `net/http`.

---

### ARCH-007 — فجوة تنظيف الموارد عند خطأ بدء تشغيل `cmd/worker` وقصور قواعد الاختبار المعماري

- **تصنيف الدليل:** `Confirmed finding`
- **الشدة:** `Low`
- **الثقة:** `High`
- **حالة دورة الحياة:** `Resolved`
- **الاحتمالية (1–5):** `2` (`Unlikely` — `NewOperationalMetricsStore` لا يفشل إلا إذا كان `pool == nil`)
- **الأثر (1–5):** `2` (`Limited`)
- **مؤشر المخاطرة:** `4` (`Low` triage band)
- **نطاق الانفجار:** `cmd/worker/main.go`, `tests/contract/architecture_boundaries_test.go`.
- **حالة التحقق:** `Static + targeted unit evidence`
- **الأدلة:**
  - `cmd/worker/main.go`: `runWorkerRuntime` يملك الآن التنظيف المؤجل بعد نجاح `initWorkerRuntime`؛ `initWorkerRuntime.fail` ما يزال مسؤولاً فقط عن موارد التهيئة الجزئية، و`engineRuntime.Close` ما يزال مملوكاً لـ `gateway`.
  - `cmd/worker/main_test.go`: يختبر مسار الخطأ بعد التهيئة والإغلاق الطبيعي، ويثبت استدعاء التنظيف مرة واحدة وضم خطأ التنظيف إلى الخطأ الأصلي.
  - `tests/contract/architecture_boundaries_test.go`: توجد fixtures صريحة لـ `cmd/api -> postgres/admin`، و`cmd/admin -> postgres/orchestration`، وتداخل محولات PostgreSQL الشقيقة مع اختبار استثناء `postgres/testutil`.
- **التوصية:** النتيجة مغلقة ضمن النطاق؛ لا تُطرح إعادة تموضع ARCH-002 أو انتقالات التخزين كشرط لهذا الإغلاق.
- **معايير التحقق:** نجاح اختبارات العامل والحدود المركزة، ونجاح فحص الشجرة الإنتاجية، مع تنفيذ تنظيف الموارد بترتيب عكسي عبر `server.RunCleanup`.
- **نتيجة التنفيذ:** نجحت `go test -count=1 ./cmd/worker ./tests/contract ./internal/server` و`go test -count=1 ./...` و`go test -race -count=1 ./cmd/worker ./tests/contract` و`go test -race -count=1 -coverprofile=/tmp/accountant-integration-coverage.out ./...` (تغطية `42.9%`) و`go vet ./...` و`go build ./...`؛ نجح أيضاً `python3 scripts/check_docs_links.py` بفحص 180 ملفاً.

---

### ARCH-008 — مشاركة قاعدة بيانات واحدة في بيئة CI مقابل فصلها في الإنتاج

- **تصنيف الدليل:** `Confirmed finding`
- **الشدة:** `Informational`
- **الثقة:** `High`
- **حالة دورة الحياة:** `Open`
- **مؤشر المخاطرة:** `Not scored` (ملاحظة بيئية/تشغيلية بدون عطل مباشر في الشيفرة)
- **دليل خط الأساس:** قبل المعالجة، `.github/workflows/ci.yml` كان يضبط `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` على القاعدة نفسها `accountant_test`، بينما يفصلهما `deploy/compose/docker-compose.prod.yml:36,92-93` إلى `accountant_integration` و`accountant_engine`.
- **الأثر المعماري:** لن تكتشف اختبارات CI أي استعلام SQL عابر يعتمد بالخطأ على وجود جداول المحرك وجداول التكامل في نفس المخطط/القاعدة.
- **التوصية:** استخدام قاعدتي بيانات منفصلتين (`accountant_integration_test` و`accountant_engine_test`) داخل خدمة PostgreSQL في CI.
- **التنفيذ:** أُنشئت قاعدة `accountant_engine_test` في إعداد CI، وربط `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` بقاعدتين منفصلتين. تسبق خطوة التحقق من `current_database()` ترحيلات التكامل والاختبارات؛ تخفي أخطاء الاتصال الخام ولا تطبع DSN أو كلمة مرور. بقيت إعدادات الإنتاج كما هي. كشف الاختبار الحي تأخر قوائم migrations في fixtures وغياب حقلي `failure_code` و`failure_message` من `engine_submissions`، فأضيفت migration تصحيحية `000016` وحُدّثت fixtures. كما عُدّل `ReplayStore` لتحديث أحدث سجل submission بدلاً من افتراض قيد uniqueness غير موجود، مع اختبار يحافظ على السجلات التاريخية.
- **حالة التحقق:** على PostgreSQL 16 مؤقت مع قواعد مستقلة، تحققت أسماء القاعدتين، طُبقت 16 migration على قاعدة التكامل وحدها، وكانت الإعادة `0 applied`. نجحت `go test -race -count=1 ./tests/contract` و`go test -race -count=1 ./tests/integration ./tests/e2e ./internal/persistence/postgres/...` و`go test -race -count=1 -coverprofile=coverage.out ./...` بتغطية `55.4%`، إضافةً إلى `go vet ./...` و`go build ./...` وفحوص OpenAPI وروابط الوثائق والتنسيق وDocker build/smoke. نجح `govulncheck ./...` باستخدام Go `1.26.11`. شغّل GitHub Actions الالتزام `c113acc`؛ اجتازت بواباته حتى التغطية، ثم فشل اختبار PostgreSQL لأن الأمر أشار إلى مجلد لا يحتوي ملفات Go (`./internal/persistence/postgres`). صُحح الأمر إلى `./internal/persistence/postgres/...`، وينتظر هذا التصحيح دفعه وتشغيل CI مجدداً؛ لذلك تبقى دورة الحياة `Open`.

---

## 8. تحليل حدود المسؤوليات (Responsibility Boundary Analysis)

- **المكونات الملتزمة بحدودها بوضوح:** `contracts`, `engine/port`, `identity`, `routing`, `normalization`, `validation`, `rules`, `derivation`, `reconciliation`, `security`, `netguard`, `tracecontext`, `config` — كل منها يملك مسؤولية واحدة متماسكة دون خلط النقل أو التخزين.
- **انتهاكات حدود المسؤوليات المرصودة:**
  1. **طبقة التخزين (`persistence/postgres/*`) تمارس أدوار التنسيق والأعمال:** `LifecycleStore` (`ingestion`) تقرر متى يُنشأ `outbox_message` أو `dead_letter_event` وتفرض منطق `Sequential Convoy`؛ و`ReplayStore` (`admin`) تتحقق من أهلية الحالات وتعدّل JSONB لـ `envelope` (`ARCH-002`).
  2. **التحكم الإداري (`internal/admin`) يكرر منطق تحقق النطاق (`UFIS`):** يملك نسخة موازية من قواعد صلاحية القواعد والخرائط غير متطابقة مع `internal/rules` (`ARCH-003`)، ويدمج النقل HTTP مع منطق التطبيق (`ARCH-004`).
  3. **بوابة المحرك (`internal/engine/gateway`)** تتجاوز حدود الواجهات العامة المنشورة (`pkg/*`) لتستورد `accountant_engine/storage/postgres` وتدير `pgxpool` مباشر لـ `cmd/admin` (`ARCH-001`).

---

## 9. تحليل الاقتران والتماسك (Coupling and Cohesion Analysis)

- **الاقتران الزمني والتشغيلي (Runtime & Deployment Coupling):**
  - تشترك `cmd/worker` و`cmd/admin` في الاقتران بـ `accountant_engine` (على مستوى قاعدة البيانات ومكتبة `storage/postgres`)، رغم أن `cmd/admin` مصمم ليكون Control Plane معزولاً.
  - تشترك `cmd/api` و`cmd/admin` في حزمة `persistence/postgres/admin` بسبب وجود `StatusStore` في غير موضعه.
- **التماسك (Cohesion — تقييم نوعي):**
  - حزم النطاق (`contracts`, `rules`, `derivation`, `reconciliation`, `identity`, `validation`) عالية التماسك؛ أسباب التغيير فيها محصورة في مجالها المالي/الاقتصادي.
  - حزم `persistence/postgres/orchestration` و`persistence/postgres/admin` منخفضة التماسك نسبياً لأنها تضم مخازن تنتمي إلى مجالات متفرقة (`AuditStore`, `ReconciliationStore`, `StatusStore`, `ReplayStore`).
  - `internal/orchestration` متوسطة التماسك بسبب استمرار تعايش مسار `P2` القديم مع مسار `UFIS (P6)` داخل `Processor` و`UFISProcessor`.

---

## 10. تحليل الاعتماديات والطبقات (Dependency and Layering Analysis)

- **الالتزام بقاعدة الاعتماد نحو الداخل (Inward Dependency Rule):**
  - القاعدة محترمة بالكامل بين حزم النطاق والنواة (`Level 0`..`Level 3`): لا توجد أي دورة (`0 SCC`)، ولا تستورد أي حزمة نطاق طبقة `persistence/postgres` أو `engine/gateway` أو `cmd/*`.
  - **مواضع الخرق في المستوى 4 (Adapters & Composition Roots):**
    - `persistence/postgres/admin -> persistence/postgres/ingestion` (اعتماد أفقي بين محولين).
    - `persistence/postgres/connectors -> internal/admin` (محول يستورد طبقة تطبيقية من المستوى 3).
    - `cmd/api -> persistence/postgres/admin` (تداخل Data Plane مع Control Plane).
    - `cmd/admin -> persistence/postgres/orchestration` و`internal/engine/gateway` (تداخل Control Plane مع مسار التنسيق والمحرك).

---

## 11. تحليل حدود المجال والبيانات والتكامل (Domain, Data, and Integration Boundary Analysis)

- **حدود البيانات:** تملك طبقة التكامل بياناتها في PostgreSQL مع عزل صارم عبر `tenant_id` و`company_id`، لكن جدول `inbox_events` يُقرأ ويُحدَّث من عدة محاور (`ingestion`, `lifecycle_store`, `admin_store`, `replay_store`, `status_store`, `reconciliation_store`)، مما يجعل مخطط `inbox_events` نقطة اقتران بيانات مركزية (`Shared Database Table Coupling` بين الوحدات الداخلية).
- **تكامل المحرك (`ACL`):** الترجمة عبر `internal/engine/gateway/translation.go` ومنفذ `internal/engine/port` ناجحة في منع تسرب أنواع `accountant_engine/pkg/api/v1` إلى النطاق، باستثناء التسرب البنيوي في `runtime.go` و`status_source.go` نحو `storage/postgres`.

---

## 12. دورة الحياة التشغيلية والمعمارية (Runtime Lifecycle and Operational Architecture)

- **البدء والإغلاق:** `internal/server/lifecycle.go` يطبق نموذجاً ناضجاً: `Startup -> Serving -> Drain (DRAIN_DELAY) -> Shutdown (SHUTDOWN_GRACE_PERIOD) -> Cleanup` بترتيب عكسي.
- **العامل (`cmd/worker`):** يفصل سياق الدفعات (`context.WithoutCancel`) عن إشارة `SIGTERM` لإتمام العمل الجاري ضمن المهلة، ويفصل حلقة `Outbox` عن حلقة `Inbox` لمنع حجب الإشعارات. بعد نجاح التهيئة، يملك `runWorkerRuntime` تنظيفاً مؤجلاً موحداً لكل مسارات الخروج، بينما يبقى `initWorkerRuntime.fail` لمسؤولية التهيئة الجزئية.
- **التحجيم والموثوقية المحلية:** `RateLimiter`، `RetryBudget`، و`CircuitBreaker` محلية لكل Pod/عملية؛ وهي مقايضة واعية وموثقة في `README.md` و`deploy/k8s/ingress.yaml` (حيث يتولى Nginx Ingress الحد الموزع).

---

## 13. اعتبارات الموثوقية والأمان والتنفيذ الآمن (Reliability, Security, and Safe-Execution Considerations)

- **تعقيم الأدلة الحساسة (`Sensitive evidence sanitized`):** `Yes` — لم تُنسخ أي أسرار أو كلمات مرور أو سلاسل اتصال حقيقية في هذا التقرير.
- **الأوامر المنفذة فعلياً:**
  - `ls -la`, `find`, `wc -l`: لحصر الملفات والهيكل (بيئة محلية، `2026-12-07`، نجاح).
  - `git rev-parse --short HEAD && git branch --show-current && go version`: لتثبيت المراجعة `20d7588` وGo `1.26.3` (نجاح).
  - `go list -f ...` و`go list -json ./cmd/... ./internal/...` مع سكربت Python استاتيكي (قراءة فقط): لاستخراج الرسم البياني وحساب `Ca/Ce/I` و`SCC` (نجاح).
- **فحوصات لم تُشغّل ولماذا:**
  - `go test ./...`, `go test -race ./...`, `make docker-build`: `Not run` لأن المراجعة تتم بوضع التدقيق الاستاتيكي (`Audit-only`) ودون تشغيل قواعد بيانات حية.
- **عدم تنفيذ أي آثار جانبية غير مصرح بها:** `Yes` — لم يُعدَّل أي ملف في الشيفرة، ولم تُنفذ أي عمليات شبكة أو تثبيت حزم.

---

## 14. قابلية الاختبار واللياقة المعمارية (Testability and Architecture Fitness)

- **نقاط القوة:** وجود `tests/contract/architecture_boundaries_test.go` كاختبار لياقة معماري آلي يعمل في CI ويمنع كسر قواعد استيراد `accountant_engine` و`contracts` و`ingestion`.
- **نقاط الضعف:**
  - منطق `Sequential Convoy` وقواعد `Replay` و`Outbox enqueue` مدفونة داخل استعلامات SQL في `persistence/postgres`, فلا يمكن اختبارها اختبار وحدة بدون PostgreSQL.
  - لا يغطي `architecture_boundaries_test.go` حدود `persistence/postgres/*` أو عزل `cmd/api` عن `admin` أو `cmd/admin` عن `orchestration`.

---

## 15. الانجراف بين التوثيق والشيفرة (Documentation-to-Code Drift)

| الوثيقة والادعاء | الواقع في الشيفرة | التصنيف |
| --- | --- | --- |
| `README.md:3`: الربط مع `accountant_engine` عبر واجهاته العامة المنشورة فقط (`pkg/sdk`, `pkg/api/v1`, `pkg/spi/*`) | `internal/engine/gateway/runtime.go:10` و`status_source.go:9` يستوردان `accountant_engine/storage/postgres` | `Implementation drift` |
| `README.md:22`: `cmd/admin` «المعزول عن مسار الاستقبال والمحرك» | `cmd/admin/main.go:17,59` يستورد `internal/engine/gateway` ويتصل بقاعدة المحرك عبر `ENGINE_ADMIN_READONLY_DB_DSN` | `Implementation drift / Stale documentation` |
| `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md:251`: التحكم الإداري «لا يتصل بالمحرك مباشرةً» | `cmd/admin` يفتح `pgxpool` إلى قاعدة بيانات المحرك عبر `gateway.OpenEngineStatusSource` | `Implementation drift` |
| `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md:301`: البنية المساندة (`persistence`) «محظور عليه احتواء منطق أعمال» | `lifecycle_store.go` و`replay_store.go` يحتويان قواعد `Sequential Convoy` وأهلية `Replay` وتفريخ `Outbox`/`DLQ` | `Implementation drift` |
| `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md:282`: حزم `persistence` و`cmd` تعتمد باتجاه الداخل فقط | `cmd/api` يستورد `postgres/admin`؛ `postgres/admin` يستورد `postgres/ingestion`؛ `postgres/connectors` يستورد `internal/admin` | `Implementation drift` |

---

## 16. خارطة طريق المعالجة ذات الأولوية (Prioritized Remediation Roadmap)

| الأولوية | معرف النتيجة | الإجراء الموصى به | التبعيات | الجهد | المالك | التحقق |
| --- | --- | --- | --- | --- | --- | --- |
| `P0` | `ARCH-001` | تحديث `README.md` و`INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` لتعكس اتصال `cmd/admin` بقاعدة المحرك للقراءة فقط، ووضع خطة لإزالة اعتماد `storage/postgres` | تنسيق مع `accountant_engine` للجزء البنيوي | `XS` للتوثيق / `L` للـ SDK | `Not supplied` | مراجعة الوثائق؛ ثم غياب `storage/postgres` من `gateway` |
| `P1` | `ARCH-002`, `ARCH-007` | نقل `status_store.go` إلى `postgres/ingestion`، و`audit_store.go` إلى `postgres/security`، و`reconciliation_store.go` إلى `postgres/reconciliation`؛ وإضافة قواعدها في `architecture_boundaries_test.go` | لا يوجد | `S` | `Not supplied` | نجاح `go test ./tests/contract` مع القواعد الجديدة |
| `P1` | `ARCH-003` | توحيد تحقق `UFIS` بين `internal/admin` و`internal/rules`/`internal/mapping` | لا يوجد | `S` | `Not supplied` | اختبار تطابق قبول/رفض القواعد |
| `P2` | `ARCH-002`, `ARCH-004`, `ARCH-006` | فصل منطق `Replay`/`Outbox` من SQL، ونقل `verifyStatusSignature` إلى `connectors`، وإخراج `net/http` من `reliability` | إتمام إعادة تموضع الحزم (`P1`) | `M` | `Not supplied` | اختبارات وحدة معزولة لـ `Replay` و`Outbox` بدون DB |
| `P2` | `ARCH-005`, `ARCH-008` | توثيق/مراقبة Head-of-Line Blocking في `ordering_key`، وفصل قاعدتي `CI` | لا يوجد | `S` | `Not supplied` | نجاح `ci.yml` بقاعدتين منفصلتين |

---

## 17. مخاطر التغيير والترحيل (Change and Migration Risks)

- إعادة توزيع ملفات `persistence/postgres/*` (`StatusStore`, `AuditStore`, `ReconciliationStore`) تغير مسارات `import` في `cmd/api` و`cmd/admin` واختبارات التكامل، لكنها لا تغيّر مخطط قاعدة البيانات أو واجهات HTTP/API الخارجية، لذا فمخاطرها التشغيلية منخفضة إذا نُفذت مع تشغيل كامل حزمة `tests/integration`.
- إخراج `storage/postgres` من `internal/engine/gateway` يتطلب تغييراً منسقاً في المستودع الشقيق `accountant_engine` (توفير منشئ `sdk.Engine` أو قارئ حالة عبر `pkg/*`).

---

## 18. المجهولات والتحقق المطلوب (Unknowns and Required Validation)

> هذا القسم يعكس خط الأساس التاريخي؛ حالة البنود المحدّثة وقرارات الأداء في §20.

1. لا تتضمن الشيفرة أو المستندات المتاحة سجلات إنتاجية تثبت الأنظمة التي ترسل `ordering_key` أو القيم/نطاقها الفعلي. §20 يضع عقداً معيارياً موصى به، لكنه لا يدّعي رصد حركة الإنتاج.
2. لم تكن هناك SLOs معتمدة أو قياسات API p95/p99 أو زمن قبول-إلى-ترحيل؛ §20 يضع أهدافاً أولية مقترحة مستندة إلى حدود النشر وقياسات Soak السابقة، وليست اعتماداً إنتاجياً.
3. لم يُحدد في هذا المستودع جدول تغييرات `accountant_engine/storage/postgres` المستقبلي؛ يظل هذا قراراً مشتركاً مع مالك المستودع الشقيق.
4. شُغّلت الاختبارات المحلية الموضحة في §20. لم تتوفر `INTEGRATION_DB_DSN` أو `ENGINE_DB_DSN`، ولذلك تخطت الاختبارات المعتمدة على PostgreSQL ولم يحدث تحقق حي من الترحيلات أو CI البعيد.

---

## 19. الحكم المعماري النهائي (Final Architecture Verdict)

- نتائج هذا الحكم تخص خط الأساس `20d7588` ولا تعكس حالة ما بعد المعالجة. الحكم الحالي وقيود التحقق مدونة في §20.

---

## 20. إعادة التقييم بعد تنفيذ خطط ARCH-001 إلى ARCH-008

### 20.1 نطاق إعادة التقييم وحالة الأدلة

- **افتراض التنفيذ:** بناءً على إفادة المالك، عوملت خطط `ARCH-001`..`ARCH-008` على أنها نُفذت في مستودعاتها. هذه الإفادة ليست بديلاً عن مراجعة سجلات الدمج في المستودعات الشقيقة.
- **النسخة المحلية:** `HEAD c0313f6b2a7070c7b721ba2f05ed03ca0ee9d167`؛ كان مجلد العمل يحوي تغييرات Go وCI ووثائق غير ملتزمة وقت الفحص. لذلك لا يصح وصف هذه النسخة بأنها commit مدمج أو قابل لإعادة الإنتاج من رقم HEAD وحده.
- **مراجعة التوثيق المعماري:** تتضمن المواصفة الحالية واجهة حالة المحرك عبر `statusclient`، نقل `SigningPublisher` إلى `outboxhttp`، تحقق UFIS المشترك، سياسة تجاوز القافلة المدققة، ومقترح نطاق `ordering_key` لكل كيان/مستند.
- **ملاحظة نطاق إضافية:** خطة المتابعة `ARCH-002B` ليست واحدة من الخطط 001–008. ويؤكد فحص النسخة المحلية بقاء استعمال `postgres/orchestration` في `cmd/worker/bootstrap.go` واختبار P2 E2E، كما أن جدول وجهات المخازن في الخطة غير محسوم؛ لذا تبقى هذه المتابعة مفتوحة قبل الادعاء بإزالة كل استعمالات الحزمة.

### 20.2 خلاصة نتائج التدقيق بعد المعالجة

| النتيجة | الحالة وفق افتراض التنفيذ | ما تثبته إعادة التقييم المحلية | القيد المتبقي |
|---|---|---|---|
| `ARCH-001` | منفذة | البناء واختبارات الحزم والحدود تمر في مساحة العمل الحالية؛ المواصفة تصف `statusclient` بدلاً من ربط `cmd/admin` ببوابة المحرك | لم يُتحقق من دمج المستودع الشقيق أو CI البعيد |
| `ARCH-002` | منفذة ضمن الخطة الأصلية | اختبارات الحدود والبناء يمران؛ نقل المخازن ومعالجة Replay موثقان في التغييرات الحالية | `ARCH-002B` متابعة مستقلة لم يُثبت إغلاقها |
| `ARCH-003` | منفذة بحسب المالك | `go test ./...` يمر؛ المواصفة تصف التحقق الرسمي في `rules`/`mapping` | لا اختبار PostgreSQL حي أو تأكيد دمج عبر المستودعات |
| `ARCH-004` | منفذة بحسب المالك | البناء والاختبارات يمران في النسخة المحلية | لا تشغيل CI بعيد |
| `ARCH-005` | منفذة جزئياً مع خطر متبقٍ أدناه | المواصفة والكود يصفان تجاوزاً مدققاً ومقاييس القافلة، واختبار الحدود يمر | استعلام `ClaimNext` يقارن `ordering_key` كنص على مستوى الجدول كله، بلا تقييد `tenant_id` أو `company_id` أو `source_system`؛ راجع §20.3 |
| `ARCH-006` | منفذة بحسب المالك | حزمة `outboxhttp` موجودة، والاختبارات والبناء يمران | قياس الأداء الحي غير متاح |
| `ARCH-007` | منفذة بحسب المالك | `go test -race` لكل الحزم يمر | لا قيد وظيفي محلي معروف |
| `ARCH-008` | إعداد الفصل موجود في مساحة العمل | اختبارات الوحدة والبناء يمران | متغيرا DSN غير مضبوطين، فلم تُختبر قاعدتا CI عملياً ولم يُشاهد نجاح GitHub Actions |

### 20.3 قرار `ordering_key` وحدوده

- **العقد المقترح:** عند الحاجة إلى ترتيب محاسبي، يكون المفتاح على مستوى المستند/السجل أو كيان الأعمال، لا على مستوى الشركة. توصي المواصفة بأن يكون المفتاح ثابتاً ومحدداً على نحو فريد ضمن نطاق `(tenant_id, company_id, source_system, entity_type, entity_id)`، مع تركه فارغاً عندما لا توجد علاقة ترتيب مطلوبة.
- **سبب تركيب النطاق:** يمنع التصادم العرضي لمعرف مستند محلي متكرر بين مستأجرين أو شركات أو مصادر. تبقى حدود الطول 256 حرفاً كما يفرض `ingestion.Service`.
- **الحالة الفعلية التي أمكن إثباتها:** `ordering_key` حقل اختياري في حمولة الإدخال، يُقصّ الفراغ ويُرفض إن تجاوز 256 حرفاً؛ لا توجد موصلات قطاعية داخل المستودع تثبت القيم المرسلة في الإنتاج. لذلك هذا قرار عقدي موصى به، لا وصف مؤكد للبيانات الإنتاجية.
- **فجوة تنفيذية مهمة:** استعلام `internal/persistence/postgres/ingestion/lifecycle_store.go` يربط الأحداث على `prior.ordering_key=q.ordering_key` فقط. حتى تقييده بأعمدة النطاق المذكورة أو ضمان أن كل المنتجين يرسلون مفتاحاً مركباً عالمياً مع تحقق تعاقدي، قد يؤدي تكرار المفتاح النصي إلى حجب أحداث غير مترابطة. يوصى بمعالجة ذلك واختباره تكاملياً قبل إغلاق `ARCH-005` نهائياً.
- **القرار التشغيلي:** المحافظة على الحجب الافتراضي عند فشل رأس القافلة، وعدم فكّه إلا بإجراء تجاوز إداري مسبب ومدقق. لا يُوصى بتجاوز تلقائي.

### 20.4 دراسة أهداف الكمون والإنتاجية (SLO proposal)

الأدلة المتاحة تبرر أهدافاً أولية فقط، ولا تكفي لاعتماد ضمان إنتاجي:

1. يضبط Ingress حدّاً موزعاً قدره `100 RPS` مع burst بمعامل `2`؛ هذا حد قبول/حماية وليس قياساً لقدرة API أو SLO.
2. اختبار Soak موثق لـ `10,000` حدث، و`4` عمال، و`2` Outbox drainers، سجل معدل معالجة إجمالياً بين `15.4` و`16.3 events/sec` في تشغيلين موثقين. وسجل معدل إدخال بين `155.5` و`453.8 events/sec`، ما يبين أن قياس الإدخال منفصل عن عنق زجاجة المعالجة.
3. هذه النتائج من PostgreSQL محلي داخل حاوية وليست عنقود الإنتاج؛ ولا توفر p95/p99 لكل طلب أو زمن event end-to-end. المقياس الحالي `processing_duration_seconds` متوسط مدة محاولة معالجة خلال خمس دقائق، وليس زمن الاستلام إلى النتيجة النهائية.

| المؤشر المقترح | هدف بدء قابل للاختبار | التعريف والحدود | حالة الاعتماد |
|---|---|---|---|
| إتاحة API | `99.9%` شهرياً | الطلبات الصالحة التي تفشل بسبب 5xx أو timeout؛ تستثنى أخطاء العميل و`429` الناتجة عن تجاوز الحد | مقترح؛ يتطلب عدادات إتاحة وبيانات شهرية |
| زمن قبول API | `p95 ≤ 500 ms` و`p99 ≤ 1 s` عند `100 RPS` وburst حتى `2×` | من بداية طلب inbound حتى تأكيد حفظه الدائم في Inbox؛ لا يشمل المعالجة المحاسبية اللاحقة | مقترح؛ غير مقاس حالياً |
| تصريف Inbox | دفعة `10,000` حدث خلال `≤15 min` (ما يعادل نحو `11 events/sec`) بأربعة عمال | يكتمل الحدث إلى نتيجة نهائية مؤكدة؛ لا يسمح بفقد أو ترحيل مكرر؛ بيئة القياس يجب أن تثبت مواصفات CPU/DB ونسخة المحرك | هدف ابتدائي مستند إلى Soak موثق، ويحتاج إعادة قياس على بيئة مماثلة للإنتاج |
| Outbox | تصريف `100%` من الرسائل القابلة للتسليم بعد تعافي المستقبل، دون DLQ ناتج عن خطأ في الاختبار | يجب إضافة قياس زمن التسليم قبل اعتماد هدف زمني مثل p95 | شرط سلامة مقترح؛ لا يوجد دليل كافٍ لتثبيت SLO زمني |

**القرار:** اعتماد هذه الأرقام كـ **SLO ابتدائية مقترحة** لمراجعة المالك، لا كالتزام إنتاجي نافذ. هدف تصريف `10,000` خلال 15 دقيقة (نحو 11 حدثاً/ثانية) أقل من معدلي المعالجة المقاسين `15.4` و`16.3 events/sec` ويمنح هامشاً أولياً، لكنه لا يثبت سعة الإنتاج. قبل اعتماد الأهداف يجب إضافة/تأكيد مقاييس latency وerror-rate وevent age، وتشغيل حمل متكرر على بيئة مماثلة للإنتاج. لا تتوفر حالياً بيانات كافية لاستنتاج هدف إتاحة أو كمون فعلي من معدلات RPS أو متوسط مدة المحاولة وحدهما.

### 20.5 نتائج التحقق المحلي وحدوده

| الأمر | النتيجة | الدلالة |
|---|---|---|
| `go test -race -p 1 -count=1 ./...` | نجح | مجموعة Go كاملة؛ الاختبارات التي تتطلب PostgreSQL تخطت نفسها لغياب DSN |
| `go build ./...` | نجح | جميع الحزم تبنى في مساحة العمل الحالية |
| `go vet ./...` | نجح | لا ملاحظات `vet` |
| `go test -race -count=1 ./tests/contract` | نجح | قواعد الحدود المعمارية المركزة |
| اختبارات PostgreSQL/التكامل على قاعدتين منفصلتين | لم تُنفذ | `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` غير مضبوطين في بيئة الفحص |
| تشغيل GitHub Actions بعد الدمج | لم يُتحقق | يحتاج إلى دفع/تشغيل CI؛ لا يدعي هذا التقرير نجاحاً بعيداً |

### 20.6 الحكم الحالي والخطوات المتبقية

- وفق افتراض المالك، خطط `ARCH-001`..`ARCH-008` نُفذت؛ وقد نجح فحص البناء واختبارات Go المحلية في نسخة العمل. لا يساوي ذلك إغلاقاً موثقاً في كل مستودع أو نجاحاً لاختبارات PostgreSQL الحية.
- **الإصلاح التالي ذو الأولوية:** حسم نطاق مقارنة `ordering_key` في SQL أو فرض المفتاح المركب على المنتجين واختباره عبر شركتين/مصدرين يستخدمان قيمة معرف محلية متطابقة.
- **الخطوة التالية في الأداء:** إضافة مقاييس زمن قبول API وزمن الحدث end-to-end ومعدلات 5xx، ثم اعتماد/تعديل أهداف SLO المقترحة بعد اختبار حمل متكرر.
- **التحقق التكاملي النهائي:** ضبط قواعد اختبار منفصلة بأمان، تشغيل الترحيلات والاختبارات التي تحتاج PostgreSQL، ثم مراجعة نجاح CI على commits المدمجة في المستودعات المعنية. لم تُشارك أسرار الاتصال أو DSN في التقرير.
