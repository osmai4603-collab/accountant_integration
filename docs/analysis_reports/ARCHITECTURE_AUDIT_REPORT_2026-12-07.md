# Independent Software Architecture Review — `accountant_integration`

> Project / repository: `github.com/osmai4603-collab/accountant_integration`  
> Revision / commit: `85907dd` (branch `main`)  
> Review date: `2026-12-07`  
> Active role: Independent Software Architecture Auditor  
> Scope: Full repository static architecture audit (`cmd/*`, `internal/*`, `migrations/`, `deploy/`, `.github/workflows/`, `tests/`, `docs/`)  
> Review mode: Audit-only (read-only static inspection)  
> Baseline: `Baseline unavailable` — no prior comparable architecture audit exists in `docs/analysis_reports/`; this review establishes the initial reference point.

---

## 1. Executive Assessment

- **Overall assessment:** البنية المعمارية لـ `accountant_integration` **ناضجة ومنضبطة بوضوح (Structurally Sound with Bounded Operational Risks)**. ينفّذ المستودع فصلاً صارماً بين ثلاث مستويات تشغيلية (`Data Plane` في `cmd/api`، و`Worker Plane` في `cmd/worker`، و`Control Plane` في `cmd/admin`)، مع نواة عقود صفرية التبعيات (`internal/contracts`) وطبقة مكافحة فساد (`ACL`) محكمة في `internal/engine/gateway` تعزل `accountant_engine` عن بقية الشيفرة الإنتاجية، وصفر دورات اعتمادية (`0 SCC cycles`) عبر 31 حزمة Go.
- **Observed architecture (evidence-based):** بنية **Modular Monolith / Multi-Process Ports & Adapters** بلغة Go (`go 1.26.0`) موزعة على 3 خدمات تشغيلية (`api`, `worker`, `admin`) وأداة هجرة (`migrate`)، تعتمد نمط **Transactional Inbox / Outbox** في PostgreSQL مع آلة حالة من 13 حالة (`internal/contracts/lifecycle_fsm.go`) و`Fencing Token` + `CAS`، وتتكامل مع `accountant_engine` داخل العملية (`in-process SDK`) عبر منفذ `internal/engine/port` ومحول `internal/engine/gateway`.
- **Critical / High / Medium / Low / Informational finding counts:**
  - **Critical:** `0`
  - **High:** `1` (`ARCH-001`)
  - **Medium:** `4` (`ARCH-002`, `ARCH-003`, `ARCH-004`, `ARCH-005`)
  - **Low:** `2` (`ARCH-006`, `ARCH-007`)
  - **Informational:** `1` (`ARCH-008`)
- **Highest risks and decisions required:**
  1. **(`ARCH-001` — High):** حلقة المعالجة التسلسلية أحادية التزامن في `cmd/worker` (`batchSlot` بسعة 1، ثم `processBatch` ثم `processOutboxBatch`) تسبب حجب رأس الطابور (`Head-of-Line Blocking`) بين استهلاك `inbox_events` وتسليم `outbox_messages` عند بطء المحرك أو وجهات Webhook.
  2. **(`ARCH-002` — Medium / Risk Index 12):** عدم تمرير `Principal` في `ReversalGateway.ReverseEntry` مقارنةً بـ `EngineGateway.Submit`، مما يخلق خطر فشل التعويض الآلي (`ATOMIC` compensation) إذا فرض `accountant_engine` التحقق من `Principal` عند العكس.
  3. **(`ARCH-005` — Medium):** الاقتران التوزيعي والبياني بقاعدة بيانات `accountant_engine` (`ENGINE_DB_DSN`) في كل من `cmd/worker` و`cmd/admin` (قرار تصميمي مقبول حالياً لكنه يقيّد استقلالية الترقية والنشر).
- **Scope limitations and uninspected areas:** الفحص تم بأسلوب **التحليل الساكن للقراءة فقط (Read-only static inspection)** دون تشغيل اختبارات التكامل الحية ضد PostgreSQL أو بناء حاويات Docker أو فحص الشيفرة المصدرية للمستودع الشقيق `accountant_engine` (المستهلك عبر `go.mod` كـ `v1.0.0`).
- **Safe-execution limitations:** لم تُنفَّذ أوامر `go test` أو `docker` أو هجرات قواعد بيانات تطبيقاً لبروتوكول التنفيذ الآمن (`SAFE_EXECUTION_PROTOCOL.md`)؛ تم الاكتفاء بأوامر القراءة الساكنة (`go list -json ./...`، `git log`، `grep`، وفحص الملفات).

---

## 2. System Goals and Quality Attributes

- **Purpose and critical capabilities:** طبقة تكامل محاسبي مستقلة تستقبل أحداث الأعمال من الأنظمة القطاعية (POS / ERP / WMS / MES عبر Webhooks وREST Pull وCSV/JSONL)، تحفظها بدوام وموثوقية، توحدها دلالياً، تتحقق منها، تشتق منها أحداثاً مالية (`0 / 1 / N` عبر UFIS)، وترسلها كأوامر محاسبية متزنة إلى `accountant_engine` مع دعم الإعادة (`Replay`) والمطابقة (`Reconciliation`) والتسليم الخارجي (`Outbox`).
- **Users/actors and external context:**
  - الأنظمة القطاعية الخارجية (مرسلو Webhooks ومزودو REST APIs).
  - المشغلون والمدققون الإداريون (`READ_ONLY_AUDIT`, `REPLAY_OPERATOR`, `CONFIG_ADMIN`) عبر `cmd/admin`.
  - المحرك المحاسبي (`accountant_engine v1.0.0`) وقاعدتا PostgreSQL (`INTEGRATION_DB_DSN`, `ENGINE_DB_DSN`).
- **Constraints and operating environment:**
  - لغة Go `1.26.0`، قاعدة بيانات PostgreSQL 16، حاويات غير جذرية (`UID/GID 65532`، `readOnlyRootFilesystem: true`)، نشر Kubernetes وDocker Compose.
  - عدم وجود `replace` في `go.mod` (`accountant_engine v1.0.0` كتبعية مستقلة).

| Attribute / goal | Status | Source | Scenario / response measure | Architectural support / evidence | Trade-off or gap | Confidence |
| --- | --- | --- | --- | --- | --- | --- |
| **Data Integrity & Idempotency** (عدم تكرار الأثر المالي وفقدان الأحداث) | `Explicit` | `README.md`, `CURRENT_PROJECT_STATUS.md`, `migrations/000001..000014` | عند إعادة إرسال نفس الحدث أو استئنافه بعد تعطل عامل، يُعالج مرة واحدة فقط في المحرك أو يُرفض بـ `409` عند اختلاف الحمولة | Inbox-first persistence، `FOR UPDATE SKIP LOCKED`، `fencing_token` + `version` CAS في `LifecycleStore`، فهرسة/قفل المحرك | اختبار السلوك الحي لم يُشغَّل في هذه المراجعة (معتمد على الفحص الساكن) | High |
| **Modifiability & Engine Isolation** (عزل المحرك المحاسبي) | `Explicit` | `README.md`, `internal/engine/gateway/gateway.go`, `docs/architecture/` | تغيير/ترقية واجهات `accountant_engine` يحصر التعديل في طبقة ACL واحدة | `internal/engine/port` بدون تبعيات داخلية، و`internal/engine/gateway` المستورد الوحيد لـ `accountant_engine` في الإنتاج | لا يوجد اختبار CI آلي يمنع استيراد `accountant_engine` خارج `gateway` (`ARCH-006`) | High |
| **Security & Trust Boundaries** (عزل المستويات، SSRF، SoD) | `Explicit` | `internal/security/principal.go`, `internal/netguard/public_http.go`, `deploy/k8s/networkpolicy.yaml` | منع SSRF/DNS-rebinding في Outbox/Pull، منع جمع الأدوار المتعارضة، حماية Control Plane | `netguard.NewPublicHTTPClient`، `ActorPrincipal.Validate()` (SoD)، `audit(...)` قبل التنفيذ، K8s `NetworkPolicy` | `ReverseEntry` لا يمرر `Principal` (`ARCH-002`)؛ `RateLimiter` محلي لكل Pod (`ARCH-003`) | High |
| **Reliability & Resilience** (التعافي من الأعطال والضغط الخلفي) | `Explicit` | `internal/reliability/`, `internal/server/lifecycle.go`, `cmd/worker/` | عزل الأعطال العابرة، إيقاف تدريجي آمن (`Drain` + `ShutdownGrace`)، DLQ | `RetryBudget`, `CircuitBreaker`, `OutboxRelay` مع `DEAD_LETTER`, `server.Lifecycle` | التنفيذ التسلسلي في `cmd/worker` يسبب Head-of-Line Blocking (`ARCH-001`) | High |
| **Throughput & Scalability** (التوسع الأفقي للعامل وAPI) | `Inferred` | `deploy/k8s/hpa.yaml`, `cmd/worker/main.go` | التوسع إلى 2–8 نسخ عامل و2–10 نسخ API تحت الحمل | K8s HPA، استعلامات `SKIP LOCKED` | `batchSlot` أحادي في كل نسخة عامل (`ARCH-001`)؛ `RateLimiter` غير موزع (`ARCH-003`) | Medium |
| **Observability** (المقاييس والسجلات المنقحة) | `Explicit` | `internal/observability/`, `deploy/monitoring/` | تصدير مقاييس Prometheus وحماية السجلات من تسرب الأسرار | `CachedMetricsSource`، `redactingHandler`، `/metrics` على `WORKER_HEALTH_ADDR` | لا توجد أهداف SLO رقمية موثقة لزمن المعالجة (`Unknown`) | High |

---

## 3. Repository Coverage Matrix

| Area | Expected scope | Status | Evidence inspected | Exclusions / gaps | Reason / limitations |
| --- | --- | --- | --- | --- | --- |
| **Repository Boundaries & Manifests** | `go.mod`, `Makefile`, `Dockerfile`, `.github/workflows/ci.yml` | `Inspected` | `go.mod`, `Makefile`, `.github/workflows/ci.yml`, `git log` | تنفيذ `go test` / `docker build` | الالتزام ببروتوكول الفحص الساكن الآمن |
| **Entry Points & Composition Roots** | `cmd/api`, `cmd/worker`, `cmd/admin`, `cmd/migrate` | `Inspected` | `cmd/api/main.go`, `cmd/worker/main.go`, `bootstrap.go`, `outbox_runner.go`, `pull_scheduler.go`, `cmd/admin/main.go`, `cmd/migrate/main.go` | `cmd/api/status.go`, `cmd/worker/pull_job_builder.go` (مفحوصة جزئياً عبر `go list`) | كافٍ لتحديد التركيب ودورة الحياة |
| **Engine ACL & Port** | `internal/engine/port`, `internal/engine/gateway` | `Inspected` | `port.go`, `gateway.go`, `runtime.go`, `status_source.go` | المستودع الشقيق `accountant_engine` غير متاح في هذا النطاق | يتم تقييمه عبر واجهاته المستوردة في `gateway` فقط |
| **Core Orchestration & Domain** | `internal/contracts`, `internal/orchestration`, `normalization`, `validation`, `routing`, `rules`, `derivation`, `mapping`, `identity` | `Partial` | `processor.go`, `ufis_processor.go`, `ufis_posting.go`, `prepare.go`, وبيانات الحزم من `go list` | القراءة التفصيلية لملفات `normalization/*` و`rules/*` و`derivation/*` | تم التحقق من حدود التبعية كاملةً عبر `go list`؛ الفحص السطري ركّز على `orchestration` |
| **Reliability, Security & Netguard** | `internal/reliability`, `internal/security`, `internal/netguard`, `internal/server`, `internal/observability` | `Inspected` | `outbox.go`, `replay.go`, `principal.go`, `public_http.go`, `rate_limit.go`, `lifecycle.go`, `metrics.go`, `redacting_handler.go` | `internal/connectors/*` (تم فحص اعتمادياتها واستدعاءاتها في `api`/`worker`) | تغطية عالية للحدود الأمنية والاعتمادية |
| **Control Plane (`internal/admin`)** | `internal/admin/*` | `Partial` | `handler.go` وقائمة ملفات الحزمة | معالجات `ufis_handler.go` و`connectors.go` التفصيلية | تم التحقق من التوثيق والمصادقة والتدقيق في `handler.go` |
| **Persistence & Migrations** | `internal/persistence/postgres/*`, `migrations/*` | `Partial` | `lifecycle_store.go`, `outbox_store.go`, قائمة 14 زوج هجرات، `go list` | قراءة جميع ملفات SQL الـ 28 وباقي مخازن `postgres` الـ 23 | حجم الحزمة كبير (25 ملفاً)؛ ركزنا على الجداول الحرجة والاعتماديات |
| **Deployment & Monitoring** | `deploy/k8s/*`, `deploy/compose/*`, `deploy/monitoring/*` | `Inspected` | `docker-compose.prod.yml`, `api-deployment.yaml`, `worker-deployment.yaml`, `admin-deployment.yaml`, `hpa.yaml`, `networkpolicy.yaml` | `ingress.yaml`, `dashboard.json`, `alerts.yaml` | كافٍ لتقييم الطوبولوجيا وحدود الشبكة |
| **Tests & Architectural Fitness** | `tests/contract/*`, `tests/integration/*`, `tests/e2e/*` | `Partial` | `engine_gateway_contract_test.go`, `event_contract_test.go`, بحث `grep` عن اختبارات الحدود المعمارية | تشغيل الاختبارات ضد PostgreSQL 16 | لم تُشغَّل الاختبارات حياً وفق بروتوكول القراءة فقط |
| **Architecture Docs & ADRs** | `README.md`, `CURRENT_PROJECT_STATUS.md`, `docs/architecture/*` | `Partial` | `README.md`, `CURRENT_PROJECT_STATUS.md`, `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` | باقي ملفات `docs/ard/*` و`docs/analysis/*` | تم التحقق من المرجع المعتمد للوضع والمواصفة الرئيسية |

*Coverage note: Coverage is not a quality score. No aggregate percentage is computed because inspection units (Go packages, SQL migrations, YAML manifests) are heterogeneous.*

---

## 4. System and Architecture Map

- **Components and responsibilities:**
  - **Edge / Data Plane (`cmd/api` + `internal/connectors` + `internal/ingestion` + `internal/server`):** استقبال Webhooks، التحقق من HMAC والمهلة الزمنية، تحديد المعدل (`RateLimiter`)، والحفظ الأولي الدائم في `inbox_events` مع فحص `Idempotency-Key`، إضافةً إلى استعلام الحالة (`GET /v1/inbound/{connector}/events/{event_id}`).
  - **Worker Plane (`cmd/worker` + `internal/orchestration` + `internal/reliability` + UFIS packages):** سحب الأحداث من `inbox_events` بأقفال وتذاكر عزل (`Fencing Token`)، التطبيع (`normalization`)، التحقق (`validation`)، حل الهوية (`identity`)، التوجيه (`routing`)، مسار P2 المباشر أو مسار UFIS (`derivation` -> `rules` -> `mapping` -> `posting_sets`)، الإرسال إلى المحرك عبر `EngineGateway`، وترحيل `outbox_messages` عبر `OutboxRelay` مع حماية SSRF (`netguard`).
  - **Control Plane (`cmd/admin` + `internal/admin` + `internal/security` + `internal/reconciliation`):** واجهة إدارية معزولة بمصادقة JWT HS256 وفصل مهام صارم (SoD) وسجل تدقيق غير قابل للتعديل لإدارة Replay والمطابقة وقواعد UFIS والموصلات.
  - **ACL & Engine Port (`internal/engine/port` + `internal/engine/gateway`):** عزل تام لأنواع وواجهات `accountant_engine` خلف `EngineGateway` و`ReversalGateway` و`EngineStatusSource`.
  - **Persistence (`internal/persistence/postgres` + `migrations/`):** محول موحد ينفذ جميع منافذ التخزين لقاعدة التكامل عبر `pgxpool`.
- **Entry points and runtime units:** 4 ثنائيات Go: `cmd/api` (HTTP :8080)، `cmd/worker` (Loop + optional health/metrics :8081)، `cmd/admin` (HTTP :8080)، `cmd/migrate` (CLI job).
- **Composition roots and lifecycle:** كل من `cmd/api` و`cmd/admin` و`cmd/worker` يبني تبعياته صراحةً في `run()` / `initWorkerRuntime()` بدون حاوية DI سحرية أو متغيرات عامة، ويستخدم `internal/server.Lifecycle` لإدارة `Drain` و`ShutdownGrace` و`Cleanup` بترتيب عكسي.
- **Data stores and ownership:**
  - قاعدة بيانات التكامل (`INTEGRATION_DB_DSN`): مملوكة لـ `accountant_integration` وتدار هجراتها عبر `cmd/migrate` (`000001`–`000014`).
  - قاعدة بيانات المحرك (`ENGINE_DB_DSN`): مملوكة لـ `accountant_engine`، ويتصل بها `cmd/worker` (عبر `gateway.OpenRuntime`) و`cmd/admin` (عبر `gateway.OpenEngineStatusSource`).
- **External systems and interfaces:** الأنظمة القطاعية (Webhooks / REST Pull / CSV & JSONL)، ومكتبة/محرك `accountant_engine v1.0.0`.
- **Critical flows:**
  1. *Inbound -> Inbox:* `POST /v1/inbound/{connector}/events` -> `WebhookVerifier.Verify` -> `ingestion.InboundPort.Accept` -> `Postgres InboxStore` -> `202 Accepted`.
  2. *Worker Processing:* `LifecycleStore.ClaimNext` -> `prepareClaimed` -> (`P2` أو `UFISProcessor`) -> `EngineGateway.Submit` -> `LifecycleStore.Transition` -> (اختياري) `outbox_messages`.
  3. *Outbox Relay:* `OutboxStore.ClaimNext` -> `SigningPublisher.Publish` (HMAC + `netguard`) -> `MarkDelivered` / `MarkRetry` / `MarkDeadLetter`.
- **Dependency graph level / node identity / edge semantics:**
  - المستوى: حزم Go (`Go package level`) داخل الوحدة `github.com/osmai4603-collab/accountant_integration`.
  - الهوية: مسار الاستيراد الكامل (`ImportPath`).
  - الاتجاه: `consumer -> dependency` (استيراد ساكن في `Imports` باستثناء `_test.go`).
- **Dependency direction (`consumer -> dependency`):**
  - `cmd/*` -> `internal/*`
  - `internal/persistence/postgres` -> `internal/{admin,connectors,contracts,derivation,engine/port,identity,ingestion,mapping,observability,orchestration,reconciliation,reliability,rules,security}`
  - `internal/orchestration` -> `internal/{contracts,derivation,engine/port,identity,mapping,normalization,reliability,routing,rules,tracecontext,validation}`
  - `internal/engine/gateway` -> `internal/engine/port` + `accountant_engine/*`
  - `internal/contracts` و`internal/engine/port` -> `0` تبعيات داخلية.
- **Unresolved dynamic/runtime links:** لا توجد روابط انعكاس (`reflection`) أو تحميل إضافات ديناميكي؛ الربط الديناميكي الوحيد هو تحميل أسرار الموصلات من متغيرات البيئة وفق `secret_ref` (`CONNECTOR_SECRET_REF_*`) وقائمة `UFIS_EVENT_TYPES` عند التشغيل.

---

## 5. Demonstrated Architecture Strengths

| Strength | Evidence | Practical value / quality attribute supported |
| --- | --- | --- |
| **Zero-dependency domain core & clean ACL** | `internal/contracts` (`Ca=11, Ce=0, I=0.00`), `internal/engine/port` (`Ca=6, Ce=0, I=0.00`), و`grep` يؤكد أن `internal/engine/gateway` هو المستورد الإنتاجي الوحيد لـ `accountant_engine` | عزل كامل لتغيرات المحرك الخارجي ومنع تسرب أنواعه إلى المنطق الداخلي (Modifiability) |
| **Acyclic package graph (0 cycles)** | تحليل Tarjan SCC على مخرجات `go list -json ./...` عبر جميع الحزم الـ 31 أظهر `0` دورات اعتمادية | سهولة البناء والاختبار المستقل ومنع التداخل المتبادل بين الحزم |
| **Durable concurrency control with Fencing Tokens & CAS** | `internal/persistence/postgres/lifecycle_store.go:40-106` (`FOR UPDATE OF q SKIP LOCKED`, `fencing_token+1`, `version+1`) و`outbox_store.go:33-59` | حماية قوية ضد السباقات بين نسخ العمال المتعددة (`split-brain` / `stale lease`) (Data Integrity) |
| **Defense-in-depth Security & SSRF Protection** | `internal/netguard/public_http.go:25-64` (فحص IP عند `DialContext` وتعطيل Redirects)، `internal/security/principal.go:49-73` (SoD)، `internal/observability/redacting_handler.go` | تقليص سطح الهجوم ضد SSRF وDNS-rebinding وتضارب الصلاحيات وتسرب الأسرار في السجلات |
| **Explicit lifecycle & reverse-order resource cleanup** | `internal/server/lifecycle.go:78-150`, `cmd/api/main.go:101-116`, `cmd/worker/main.go:105-160` | إغلاق آمن دون إسقاط الطلبات الجارية ودعم واضح لـ K8s `startupz`/`readyz`/`livez` |

---

## 6. Architecture Metrics and Baseline / Trends

| Metric / question | Scope and graph model | Definition / formula | Method/tool/version | Date/revision | Result/status | Interpretation | Baseline comparability / delta | Limitations |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **Package count & dependency cycles** (هل توجد دورات اعتمادية بين الحزم؟) | جميع حزم الإنتاج والاختبار (31 حزمة)؛ حواف `consumer -> dependency` الساكنة المباشرة | عدد المكونات المتصلة بقوة (`len(SCC) > 1`) عبر خوارزمية Tarjan | `go version go1.26.3`, `go list -json ./...` + Python SCC script | `2026-12-07` / `85907dd` | `31` حزمة، `0` دورات (`0 SCCs`) | الرسم البياني موجه ولا دوري (DAG) بالكامل؛ يدعم التطور الآمن | `Baseline unavailable` | لا يشمل الاعتماديات غير المباشرة عبر قاعدة البيانات المشتركة |
| **Core stability (`contracts`, `engine/port`)** (هل العقود مستقرة؟) | حزم `internal/*`؛ حواف استيراد Go المباشرة | `Ca`, `Ce`, `I = Ce / (Ca + Ce)` | `go list -json ./...` | `2026-12-07` / `85907dd` | `contracts`: `Ca=11, Ce=0, I=0.00`; `engine/port`: `Ca=6, Ce=0, I=0.00` | نواتا العقود مستقرتان تماماً وتعتمدان على نفسيهما فقط (مع `decimal`/`uuid`) | `Baseline unavailable` | لا يقيس استقرار المخططات JSON/SQL داخلياً |
| **Highest Efferent Coupling (`Ce`) in `internal/*`** (ما الحزم الأكثر اعتماداً على غيرها؟) | حزم `internal/*` (23 حزمة)؛ حواف استيراد داخلية مباشرة | `Ce` و`I = Ce / (Ca + Ce)` | `go list -json ./...` | `2026-12-07` / `85907dd` | `persistence/postgres`: `25` ملفاً، `Ca=5, Ce=14, I=0.74`; `orchestration`: `9` ملفات، `Ca=3, Ce=11, I=0.79`; `admin`: `9` ملفات، `Ca=2, Ce=5, I=0.71` | `orchestration` مركز تنسيق طبيعي؛ `persistence/postgres` يجمع جميع محولات التخزين في حزمة واحدة (`ARCH-004`) | `Baseline unavailable` | لا يقيس حجم الدوال أو التماسك الدلالي داخل الملفات |
| **Production ACL boundary compliance** (هل يتسرب `accountant_engine`؟) | كل ملفات `.go` الإنتاجية في `cmd/` و`internal/` (باستثناء `_test.go`) | عدد الحزم الإنتاجية التي تستورد `accountant_engine/*` | `grep -rn "accountant_engine"` + `go list -json ./...` | `2026-12-07` / `85907dd` | `1` حزمة فقط (`internal/engine/gateway`) | التزام كامل بحدود ACL في الشيفرة الإنتاجية | `Baseline unavailable` | غياب فحص آلي في CI قد يسمح بتسرب مستقبلي (`ARCH-006`) |
| **Qualitative Cohesion** | الحزم الرئيسية (`contracts`, `orchestration`, `persistence/postgres`, `server`, `security`) | تقييم نوعي بناءً على تركيز المسؤولية وأسباب التغيير | فحص الشيفرة المصدري الساكن | `2026-12-07` / `85907dd` | عالٍ في `contracts`/`netguard`/`security`؛ منخفض-متوسط في `persistence/postgres` لتعدد المجالات | تجميع كل محولات SQL في حزمة واحدة يزيد أسباب تغييرها دون خرق لاتجاه التبعية | `Baseline unavailable` | تقييم نوعي غير رقمي التزاماً بمنهجية المهارة |

*Baseline note: `Baseline unavailable — this review establishes the initial reference point. No historical improvement or regression is claimed.`*

---

## 7. Findings

### ARCH-001 — Sequential single-slot worker loop causes head-of-line blocking between inbox processing and outbox relaying

- **Evidence classification:** Confirmed finding
- **Severity:** High
- **Confidence:** High — rationale: التنفيذ موثق مباشرة في نقطة دخول العامل وحلقة الدفعات دون أي مسار موازٍ بديل.
- **Lifecycle status:** Open
- **Likelihood (1–5):** 4
- **Likelihood horizon and rationale:** خلال 12 شهراً من التشغيل العادي؛ أي تباطؤ في `accountant_engine` أو وجهة Webhook خارجية (مهلة 30s للمحرك و10s لـ Outbox) يقع ضمن المسار الطبيعي المتكرر.
- **Impact (1–5):** 4
- **Impact rationale:** تأخر ملحوظ في معالجة `inbox_events` وتوقف/تأخر تسليم إشعارات `outbox_messages` على مستوى النسخة (Pod) بالكامل، مع إمكانية تراكم التأخير تحت الحمل.
- **Risk Index (Likelihood × Impact, 1–25):** `16`
- **Risk triage band and rationale for any deviation:** High (10–16) — متسق مع شدة High.
- **Blast radius:** كل نسخة عامل (`worker` pod) تتأثر منفردة عند انشغال حلقتها الوحيدة.
- **Exposure:** مرتفع في مسارات الأحداث ذات الكمون العالي أو عند تعطل وجهة Outbox بطيئة الاستجابة قبل فتح قاطع الدائرة.
- **Detectability:** متوسط — يمكن رصده عبر مقياس `ProcessingDurationSecond` وعمق `OutboxDepth` في `/metrics`.
- **Remediation effort:** M — يتطلب فصل حلقة Outbox في goroutine مستقل وإضافة worker pool محدود مع احترام أقفال PostgreSQL.
- **Validation state:** Static evidence only
- **Affected components:** `cmd/worker/main.go`, `cmd/worker/outbox_runner.go`, `internal/orchestration/processor.go`
- **Quality attribute / boundary affected:** Performance, Scalability, & Operational Isolation (Inbox vs Outbox)
- **Observed condition (facts, not interpretation):** في `cmd/worker/main.go` تُحصر المعالجة في قناة بسعة واحد (`batchSlot := make(chan struct{}, 1)`). داخل `processBatch` (`cmd/worker/outbox_runner.go`), تُنفَّذ `processor.ProcessOne(ctx)` تسلسلياً حتى `batchSize` (الافتراضي `50`)، ولا يبدأ `processOutboxBatch` إلا بعد انتهاء حلقة `inbox_events` بالكامل، وكلاهما يعمل تسلسلياً حدثاً تلو الآخر بينما مهلة المحرك `30s` ومهلة Outbox `10s`.
- **Evidence:** [cmd/worker/main.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/cmd/worker/main.go#L108-L143), [cmd/worker/outbox_runner.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/cmd/worker/outbox_runner.go#L16-L69), [cmd/worker/bootstrap.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/cmd/worker/bootstrap.go#L142-L157)
- **Counter-evidence considered:** فحص `deploy/k8s/worker-deployment.yaml` و`deploy/k8s/hpa.yaml` يؤكد وجود 2–8 نسخ عامل، والتعليق في `cmd/worker/main.go:108-110` يوضح أن القيد مقصود لمنع تراكم الـ goroutines. ومع ذلك، يظل اقتران Outbox بـ Inbox داخل نفس الحلقة المتسلسلة يسبب حرمان Outbox في كل نسخة مشغولة.
- **Exclusions / limitations / unresolved assumptions:** لم يُجرَ اختبار حمل لقياس زمن الانتظار الفعلي تحت التوزيع الإنتاجي.
- **Failure or change scenario:** عند استقبال دفعة من 50 حدثاً مع استغراق المحرك 2 ثانية للحدث الواحد (أو مهلة 30 ثانية لحدث عالق)، يتوقف إرسال جميع رسائل `outbox_messages` في تلك النسخة لمدة 100 ثانية إلى عدة دقائق.
- **Architectural consequence / impact:** انخفاض إنتاجية العامل لكل Pod، وتزايد زمن تسليم Outbox، وبطء الاستجابة للأنظمة المتصلة.
- **Recommendation:**
  - *Containment:* تشغيل `processOutboxBatch` في حلقة/goroutine مستقلة عن حلقة `inbox_events` مع `batchSlot` خاص بها.
  - *Structural:* إضافة تزامن محدود قابل للتهيئة (`WORKER_CONCURRENCY`) يعتمد على أن `LifecycleStore.ClaimNext` و`OutboxStore.ClaimNext` محميان أصلاً بـ `FOR UPDATE SKIP LOCKED` و`ordering_key`.
- **Migration / compatibility risks:** منخفض؛ قد يزيد الضغط المتزامن على `pgxpool` و`accountant_engine` لذا يجب ربط التزامن بحدود `MaxConns` للمسبح.
- **Verification / acceptance criteria:** تحقق اختبارات العامل المتزامنة أن إبطاء `EngineGateway.Submit` في مسار Inbox لا يؤخر تسليم `OutboxRelay` عن الفاصل المحدد، مع ثبات 0 تكرارات في اختبار `p15_soak_test`.

---

### ARCH-002 — `ReversalGateway.ReverseEntry` omits `Principal` context propagation present in `EngineGateway.Submit`

- **Evidence classification:** Strong inference
- **Severity:** Medium
- **Confidence:** Medium — rationale: عدم تمرير `Principal` مؤكد في `port.go` و`gateway.go` و`ufis_posting.go`، لكن سلوك `accountant_engine.Ledger().ReverseEntry` تجاه غياب `Principal` غير متحقق منه لعدم فحص مصدر `accountant_engine`.
- **Lifecycle status:** Open
- **Likelihood (1–5):** 3
- **Likelihood horizon and rationale:** عند حدوث فشل جزئي في مجموعة نشر `ATOMIC` في UFIS أو عند ترقية `accountant_engine` لفرض التحقق من `Principal` على عمليات العكس.
- **Impact (1–5):** 4
- **Impact rationale:** فشل التعويض الآلي (`compensateSet`) وتحوّل المجموعة إلى `RECONCILIATION_REQUIRED` مع بقاء قيود محاسبية مرحّلة تحتاج تدخلاً يدوياً.
- **Risk Index (Likelihood × Impact, 1–25):** `12`
- **Risk triage band and rationale for any deviation:** High triage band (12) بسبب الأثر المالي/التشغيلي، مع إبقاء Severity عند Medium لأن التعرض محصور في مسار التعويض العكسي لـ UFIS `ATOMIC`.
- **Blast radius:** مجموعات النشر `ATOMIC` في مسار UFIS عند الفشل الجزئي فقط.
- **Exposure:** محصور بمسار التعويض في `UFISProcessor.compensateSet`.
- **Detectability:** متوسط — يظهر كـ `COMPENSATION_RESULT_UNKNOWN` أو فشل عكس في محاولات النشر.
- **Remediation effort:** S — توسيع توقيع `ReversalGateway.ReverseEntry` أو تمرير `TenantID` و`ActorID` وإرفاق `publicapplication.WithPrincipal`.
- **Validation state:** Static evidence only
- **Affected components:** `internal/engine/port/port.go`, `internal/engine/gateway/gateway.go`, `internal/orchestration/ufis_posting.go`
- **Quality attribute / boundary affected:** Security / Trust Boundary & Reliability (UFIS Atomic Compensation)
- **Observed condition (facts, not interpretation):** دالة `SDKGateway.Submit` تبني `publicapplication.Principal{ActorID, TenantID, CompanyIDs}` وتضعه في `ctx` عبر `publicapplication.WithPrincipal`. في المقابل، لا تقبل `ReversalGateway.ReverseEntry` سوى `(ctx, companyID, entryID, reason)` ولا ترفق `Principal` في `gateway.go` قبل استدعاء `g.engine.Ledger().ReverseEntry`.
- **Evidence:** [internal/engine/gateway/gateway.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/engine/gateway/gateway.go#L78-L85), [internal/engine/gateway/gateway.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/engine/gateway/gateway.go#L124-L148), [internal/engine/port/port.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/engine/port/port.go#L89-L91), [internal/orchestration/ufis_posting.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/orchestration/ufis_posting.go#L210)
- **Counter-evidence considered:** فحص `tests/contract/engine_gateway_contract_test.go` أظهر تغطية `Submit` و`GetStatus` فقط، دون اختبار عقد لـ `ReverseEntry` يثبت وجود أو غياب `Principal`.
- **Exclusions / limitations / unresolved assumptions:** لم تُفحص شيفرة `accountant_engine` للتحقق مما إذا كان `Ledger().ReverseEntry` يتطلب `Principal` حالياً.
- **Failure or change scenario:** يفشل العضو الثاني في مجموعة `ATOMIC` بعد ترحيل العضو الأول؛ تستدعي `compensateSet` دالة `ReverseEntry` فتُرفض لغياب سياق الفاعل (`ActorID`/`TenantID`).
- **Architectural consequence / impact:** تعطّل خاصية الذرية التعويضية (`ADQ-07`) وتحويل الحالات إلى تسوية يدوية.
- **Recommendation:** تمرير `tenantID` و`actorID` في `port.ReversalGateway` وإرفاق `publicapplication.WithPrincipal` داخل `SDKGateway.ReverseEntry` بشكل متناظر مع `Submit`.
- **Migration / compatibility risks:** منخفض — واجهة داخلية محصورة بين `port` و`gateway` و`orchestration` والاختبارات.
- **Verification / acceptance criteria:** إضافة اختبار عقد في `tests/contract/engine_gateway_contract_test.go` يتحقق من وصول `Principal` في `ctx` أثناء `ReverseEntry`.

---

### ARCH-003 — Per-pod in-memory HTTP rate limiting scales linearly with replica count

- **Evidence classification:** Confirmed finding
- **Severity:** Medium
- **Confidence:** High — rationale: بنية `RateLimiter` في الذاكرة المحلية وتعدد النسخ في Kubernetes مؤكدان في الشيفرة والـ manifests.
- **Lifecycle status:** Open
- **Likelihood (1–5):** 4
- **Likelihood horizon and rationale:** التشغيل الإنتاجي القياسي على Kubernetes يبدأ بـ `replicas: 2` ويتوسع تلقائياً حتى `10` عبر HPA.
- **Impact (1–5):** 2
- **Impact rationale:** السقف الفعلي لمعدل الطلبات يصبح `N × HTTP_RATE_LIMIT_RPS` (مثلاً حتى `200 RPS` بدلاً من `20 RPS` عند 10 نسخ) مع تشتت دلاء التحديد عبر الـ Pods.
- **Risk Index (Likelihood × Impact, 1–25):** `8`
- **Risk triage band and rationale for any deviation:** Moderate (5–9).
- **Blast radius:** حافة `cmd/api` (المعرضة عبر Ingress).
- **Exposure:** طلبات Webhooks الواردة الموزعة عبر Load Balancer.
- **Detectability:** منخفض — لا يوجد مقياس Prometheus لعدد رفض `429` من `RateLimiter`.
- **Remediation effort:** S (للتوثيق وضبط الحدود لكل نسخة أو نقلها للـ Ingress) / M (للتحديد الموزع).
- **Validation state:** Static evidence only
- **Affected components:** `internal/server/rate_limit.go`, `cmd/api/main.go`, `deploy/k8s/api-deployment.yaml`, `deploy/k8s/hpa.yaml`
- **Quality attribute / boundary affected:** Security (DoS/Rate Control) & Scalability
- **Observed condition (facts, not interpretation):** `RateLimiter` يحفظ الدلاء في خريطة محلية `buckets map[string]*bucket` بحد أقصى `10_000` داخل كل عملية، بينما `api-deployment.yaml` يحدد `replicas: 2` و`hpa.yaml` يضبط `minReplicas: 2, maxReplicas: 10`.
- **Evidence:** [internal/server/rate_limit.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/server/rate_limit.go#L24-L35), [deploy/k8s/api-deployment.yaml](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/deploy/k8s/api-deployment.yaml#L11), [deploy/k8s/hpa.yaml](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/deploy/k8s/hpa.yaml#L14-L15)
- **Counter-evidence considered:** `README.md:88` يوثق السلوك المحلي لـ `RetryBudget` و`CircuitBreaker` في `worker`، ما يدل على وعي التصميم بحالة الـ Pod المحلية، لكن التوثيق لم يذكر نفس القاعدة لـ `HTTP_RATE_LIMIT_RPS` في `api`.
- **Exclusions / limitations / unresolved assumptions:** لم يُفحص `deploy/k8s/ingress.yaml` للتحقق مما إذا كان هناك تحديد معدل على مستوى Ingress.
- **Failure or change scenario:** عند توسع `api` إلى 10 نسخ تحت ضغط، يتمكن عميل واحد من إرسال أضعاف الحد المعلن قبل حصوله على `429`.
- **Architectural consequence / impact:** ضعف قابلية التنبؤ بحماية الحافة وتباين سلوك `429` حسب توزيع الموازن.
- **Recommendation:** توثيق معادلة الضبط (`limit_per_pod = global_limit / maxReplicas`) في `README.md` و`deploy/k8s/`، أو فرض تحديد المعدل على مستوى Ingress/API Gateway كحماية أولى، والاحتفاظ بـ `RateLimiter` الداخلي كخط دفاع ثانوي.
- **Migration / compatibility risks:** لا يوجد عند التوثيق أو الإعداد على مستوى Ingress.
- **Verification / acceptance criteria:** توثيق السلوك في `README.md` أو التحقق من سياسة Ingress في `deploy/k8s/ingress.yaml`.

---

### ARCH-004 — Monolithic `internal/persistence/postgres` package (`25` files, `Ce=14`) aggregates all domain adapters

- **Evidence classification:** Confirmed finding
- **Severity:** Medium
- **Confidence:** High — rationale: مقاس مباشرةً من مخرجات `go list -json ./...` وقائمة ملفات الحزمة.
- **Lifecycle status:** Open
- **Likelihood (1–5):** 3
- **Likelihood horizon and rationale:** كل دورة تطوير تضيف مخازن أو تعدل واجهات في أي مجال (`admin`, `ufis`, `connectors`, `reconciliation`).
- **Impact (1–5):** 2
- **Impact rationale:** إعادة بناء واختبار كامل حزمة `postgres` عند أي تعديل في أي مجال، وارتفاع التكلفة المعرفية لصيانة الحزمة.
- **Risk Index (Likelihood × Impact, 1–25):** `6`
- **Risk triage band and rationale for any deviation:** Moderate (5–9).
- **Blast radius:** طبقة التخزين واختبارات التكامل المعتمدة عليها.
- **Remediation effort:** M — تقسيم الحزمة مستقبلاً إلى حزم فرعية حسب السياق المحدود.
- **Validation state:** Static evidence only
- **Affected components:** `internal/persistence/postgres/*`
- **Quality attribute / boundary affected:** Modifiability & Build/Test Isolation
- **Observed condition (facts, not interpretation):** تضم `internal/persistence/postgres` 25 ملف Go إنتاجياً وتستورد 14 حزمة داخلية (`Instability = 0.74`)، مع عدم وجود دورات اعتمادية.
- **Evidence:** مخرجات `go list -json ./...` (قسم المقاييس)، [internal/persistence/postgres/lifecycle_store.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/persistence/postgres/lifecycle_store.go#L1-L16)
- **Counter-evidence considered:** اتجاه التبعية صحيح معمارياً (`Ports & Adapters`)، وتم تفكيك الملفات داخلياً في `P20-03`؛ لذا فالمشكلة محصورة في التغليف على مستوى الحزمة الواحدة وليس في خرق الطبقات.
- **Exclusions / limitations / unresolved assumptions:** لا توجد قيود معروفة تمنع التقسيم التدريجي عند الحاجة.
- **Failure or change scenario:** تعديل واجهة في `internal/rules` أو `internal/admin` يجبر جميع مستهلكي `persistence/postgres` (بما فيهم `cmd/api`) على إعادة ترجمة الحزمة الكاملة.
- **Architectural consequence / impact:** اقتران بناء واختبار غير ضروري بين السياقات على مستوى محول PostgreSQL.
- **Recommendation:** لا حاجة لإعادة هيكلة فورية؛ يُوصى بتقسيم `internal/persistence/postgres` إلى حزم فرعية (`postgres/ingestion`, `postgres/ufis`, `postgres/admin`, `postgres/core`) عند إضافة النطاق الوظيفي الكبير القادم.
- **Migration / compatibility risks:** منخفض — يتطلب تحديث استيرادات نقاط التركيب (`cmd/*`) فقط.
- **Verification / acceptance criteria:** انخفاض `Ce` لكل حزمة تخزين فرعية إلى نطاق مجالها المحدد فقط دون كسر `go build ./...`.

---

### ARCH-005 — Runtime and shared-database deployment coupling to `accountant_engine` (`ENGINE_DB_DSN`)

- **Evidence classification:** Confirmed finding
- **Severity:** Medium
- **Confidence:** High — rationale: موثق في `cmd/worker/bootstrap.go`, `cmd/admin/main.go`, `README.md`, و`deploy/k8s/`.
- **Lifecycle status:** Accepted (Intentional v1.0 trade-off, requires governance)
- **Likelihood (1–5):** 3
- **Likelihood horizon and rationale:** عند ترقية `accountant_engine` إلى إصدار رئيسي جديد أو تغيير مخطط قاعدة المحرك.
- **Impact (1–5):** 3
- **Impact rationale:** يتطلب تنسيق نشر وترحيل متزامن بين `worker` و`admin` ومخطط `accountant_engine`، مع إمكانية وصول `admin` لقاعدة المحرك مباشرة.
- **Risk Index (Likelihood × Impact, 1–25):** `9`
- **Risk triage band and rationale for any deviation:** Moderate (5–9).
- **Blast radius:** `cmd/worker` و`cmd/admin` وقاعدة `ENGINE_DB_DSN`.
- **Remediation effort:** L (إذا تقرر الفصل عبر RPC/API مستقبلاً) / XS (لضبط أقل امتياز على `ENGINE_DB_DSN` لـ `admin`).
- **Validation state:** Static evidence only
- **Affected components:** `internal/engine/gateway/runtime.go`, `internal/engine/gateway/status_source.go`, `cmd/worker/bootstrap.go`, `cmd/admin/main.go`
- **Quality attribute / boundary affected:** Deployability, Evolutionary Independence, & Security (Least Privilege)
- **Observed condition (facts, not interpretation):** رغم عزل استيرادات Go في `internal/engine/gateway`، يتصل كل من `cmd/worker` (لتشغيل SDK وتطبيق مخطط المحرك) و`cmd/admin` (لقراءة جدول idempotency) مباشرةً بـ `ENGINE_DB_DSN`.
- **Evidence:** [internal/engine/gateway/runtime.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/engine/gateway/runtime.go#L35-L59), [internal/engine/gateway/status_source.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/engine/gateway/status_source.go#L25-L40), [README.md](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/README.md#L93)
- **Counter-evidence considered:** تضمين SDK داخل العملية خيار معماري مقصود لتفادي قفزة شبكة وضمان الكمون المنخفض في v1.0.
- **Exclusions / limitations / unresolved assumptions:** صلاحيات مستخدم PostgreSQL في `ENGINE_DB_DSN` في البيئة الفعلية غير مرئية في المستودع.
- **Failure or change scenario:** تغيير داخلي في جدول idempotency الخاص بـ `accountant_engine` أو ترقية غير متوافقة يؤدي إلى فشل جاهزية `cmd/admin` و`cmd/worker` معاً.
- **Architectural consequence / impact:** اقتران نشر بين طبقة التكامل والمحرك على مستوى قاعدة البيانات.
- **Recommendation:** الإبقاء على التصميم الحالي كمقايضة موثقة لـ v1.0، مع اشتراط استخدام حساب قاعدة بيانات للقراءة فقط (`SELECT` على جدول idempotency فقط) في `ENGINE_DB_DSN` الخاص بـ `cmd/admin`.
- **Migration / compatibility risks:** منخفض جداً عند تقييد صلاحيات DB لـ `admin`.
- **Verification / acceptance criteria:** التحقق في بيئة التشغيل من أن دور قاعدة بيانات `admin` على `ENGINE_DB_DSN` يقتصر على القراءة المطلوبة فقط.

---

### ARCH-006 — Absence of automated architectural import-boundary tests in CI

- **Evidence classification:** Confirmed finding
- **Severity:** Low
- **Confidence:** High — rationale: فحص `tests/` و`.github/workflows/ci.yml` لم يظهر أي اختبار يتحقق من قواعد الاستيراد.
- **Lifecycle status:** Open
- **Likelihood (1–5):** 2
- **Likelihood horizon and rationale:** خلال 12 شهراً من التعديلات الهندسية اللاحقة.
- **Impact (1–5):** 3
- **Impact rationale:** تسرب استيراد `accountant_engine` إلى `orchestration` أو `admin` أو كسر صفريّة تبعيات `contracts` دون كشفه آلياً في CI.
- **Risk Index (Likelihood × Impact, 1–25):** `6`
- **Risk triage band and rationale for any deviation:** Moderate triage band (6), Severity Low لعدم وجود خرق حالي في الشيفرة.
- **Blast radius:** حدود الحزم الإنتاجية في `internal/` و`cmd/`.
- **Remediation effort:** XS — إضافة ملف اختبار واحد يستخدم `go/parser` أو `go list`.
- **Validation state:** Static evidence only
- **Affected components:** `tests/contract/`, `.github/workflows/ci.yml`
- **Quality attribute / boundary affected:** Architecture Fitness & Maintainability
- **Observed condition (facts, not interpretation):** تعتمد قواعد العزل (مثل حصر `accountant_engine` في `internal/engine/gateway` وخلو `internal/contracts` و`internal/engine/port` من التبعيات الداخلية) على الانضباط البشري والتعليقات التوثيقية دون اختبار آلي في CI.
- **Evidence:** [.github/workflows/ci.yml](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/.github/workflows/ci.yml#L80-L95), [internal/engine/gateway/gateway.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/engine/gateway/gateway.go#L1-L13)
- **Counter-evidence considered:** وجود `tests/contract/engine_gateway_contract_test.go` يختبر السلوك التعاقدي للـ Gateway لكنه لا يفحص رسم الاستيرادات.
- **Failure or change scenario:** مطوّر يضيف استيراداً سريعاً من `accountant_engine/pkg/api/v1/types` داخل `internal/mapping` أو `cmd/worker` ويمر من CI بنجاح.
- **Architectural consequence / impact:** تآكل تدريجي لحدود طبقة مكافحة الفساد (`ACL`) مع الزمن.
- **Recommendation:** إضافة اختبار `TestArchitectureImportBoundaries` في `tests/contract/` يتحقق عبر `go list -json` أو `go/parser` من قواعد الاستيراد المعلنة.
- **Migration / compatibility risks:** لا يوجد.
- **Verification / acceptance criteria:** فشل `go test ./tests/contract` تلقائياً عند إضافة أي استيراد محظور تجريبياً.

---

### ARCH-007 — `prepareClaimed` uses untyped `interface{}` and runtime type-assertion for `CanonicalEventStore`

- **Evidence classification:** Confirmed finding
- **Severity:** Low
- **Confidence:** High
- **Lifecycle status:** Open
- **Likelihood (1–5):** 2
- **Likelihood horizon and rationale:** عند كتابة تنفيذ جديد أو بديل لـ `LifecycleStore` أو اختبار وحدة.
- **Impact (1–5):** 2
- **Impact rationale:** تخطي حفظ الحدث القياسي (`SaveCanonicalEvent`) بصمت إذا لم ينفذ الكائن الممرر الواجهة الخفية.
- **Risk Index (Likelihood × Impact, 1–25):** `4`
- **Risk triage band and rationale for any deviation:** Low (1–4).
- **Blast radius:** `internal/orchestration/prepare.go`.
- **Remediation effort:** XS
- **Validation state:** Static evidence only
- **Affected components:** `internal/orchestration/prepare.go`
- **Quality attribute / boundary affected:** Type Safety & Boundary Clarity
- **Observed condition (facts, not interpretation):** تقبل الدالة `canonicalStore interface{}` وتجري `canonicalStore.(CanonicalEventStore)`.
- **Evidence:** [internal/orchestration/prepare.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/internal/orchestration/prepare.go#L23-L47)
- **Counter-evidence considered:** التعليق في `processor.go:39-40` يذكر أن ذلك لتفادي تغيير منفذ `LifecycleStore`، لكن تمرير `CanonicalEventStore` صراحةً كمعامل مستقل أو في `ProcessorOptions` يحقق نفس الغرض بأمان نوعي.
- **Failure or change scenario:** استبدال `LifecycleStore` في سياق جديد يؤدي إلى فقدان حفظ الأحداث القياسية للمطابقة دون خطأ ترجمة.
- **Architectural consequence / impact:** اعتمادية ضمنية غير مرئية في توقيع المنفذ.
- **Recommendation:** تغيير نوع المعامل إلى `CanonicalEventStore` صراحةً (مع السماح بـ `nil` عند التعطيل المتعمد).
- **Migration / compatibility risks:** لا يوجد (دالة غير مصدرة داخل `internal/orchestration`).
- **Verification / acceptance criteria:** اجتياز `go test ./internal/orchestration` بعد استبدال `interface{}` بالواجهة الصريحة.

---

### ARCH-008 — Intentional per-replica in-memory `RetryBudget` and `CircuitBreaker`

- **Evidence classification:** Confirmed finding
- **Severity:** Informational
- **Confidence:** High
- **Lifecycle status:** Accepted (documented in `README.md`)
- **Likelihood / Impact / Risk Index:** `Not scored` — مقايضة تشغيلية موثقة ومقبولة صراحةً؛ السلوك الموزع غير مطلوب ما دام المشغّل يضبط الحد لكل نسخة.
- **Affected components:** `cmd/worker/bootstrap.go`, `internal/reliability/`
- **Observed condition (facts, not interpretation):** يتم إنشاء `RetryBudget` و`CircuitBreaker` في الذاكرة المحلية لكل نسخة عامل، وتوضح `README.md:88` معادلة التحجيم `RETRY_BUDGET_LIMIT = floor(G / N)` وطبيعة القاطع المحلي لكل عملية.
- **Evidence:** [cmd/worker/bootstrap.go](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/cmd/worker/bootstrap.go#L95-L102), [README.md](file:///home/osm/StudioProjects/cashflow_system/accountant_platform/accountant_integration/README.md#L88)
- **Recommendation:** الإبقاء على التصميم الحالي؛ لا يلزم تعديل ما لم تتطلب المرحلة القادمة تنسيقاً عالمياً لفتح القاطع عبر النسخ.

---

## 8. Responsibility Boundary Analysis

- **فصل المستويات التشغيلية:** فصل واضح ونموذجي بين `cmd/api` (استقبال واستعلام فقط)، و`cmd/worker` (معالجة وإرسال)، و`cmd/admin` (تحكم ومطابقة). لا يستورد `cmd/api` أي حزمة من `orchestration` أو `engine/gateway`.
- **تطبيق الموصلات والاستيعاب:** يحوّل `cmd/api` رسالة `connectors.RawInboundMessage` إلى `ingestion.InboundMessage` عند حافة التطبيق، فلا يستورد `internal/ingestion` حزمة `internal/connectors` إطلاقاً.
- **الفجوة المرصودة:** جمع كل محولات PostgreSQL في حزمة واحدة (`internal/persistence/postgres` — `ARCH-004`) والاعتمادية الضمنية عبر `interface{}` في `prepareClaimed` (`ARCH-007`).

---

## 9. Coupling and Cohesion Analysis

- **الاقتران الساكن:** `0` دورات اعتمادية (`0 SCCs`). أعلى اقتران صادر (`Ce`) يوجد في نقاط التركيب (`cmd/worker` `Ce=16`، `cmd/admin` `Ce=9`) وهو طبيعي لـ Composition Roots، وفي `internal/persistence/postgres` (`Ce=14`) و`internal/orchestration` (`Ce=11`).
- **الاقتران التزامني/التشغيلي:** اقتران حلقة `inbox_events` بحلقة `outbox_messages` داخل نفس الـ goroutine في `cmd/worker` (`ARCH-001`) يخلق اقتراناً زمنياً (Temporal Coupling) غير مبرر بين عمليتين مستقلتين.
- **التماسك (Cohesion):** تماسك عالٍ جداً في `contracts`, `security`, `netguard`, `server`, و`engine/gateway`. تماسك منخفض-متوسط على مستوى الحزمة في `persistence/postgres` بسبب تعدد السياقات المخدومة في حزمة واحدة.

---

## 10. Dependency and Layering Analysis

- جميع التبعيات تشير للداخل نحو الحزم المستقرة (`internal/contracts` و`internal/engine/port` بـ `Instability = 0.00`).
- لا يوجد استيراد عكسي من النواة إلى البنية التحتية أو إطار HTTP.
- طبقة `internal/engine/gateway` تعزل أنواع `accountant_engine` بنجاح، لكن غياب فحص آلي في CI (`ARCH-006`) يترك هذا القيد معتمداً على المراجعة اليدوية.

---

## 11. Domain, Data, and Integration Boundary Analysis

- **ملكية البيانات:** قاعدة `INTEGRATION_DB_DSN` مملوكة بالكامل لطبقة التكامل وتدار بـ 14 زوج هجرات (`migrations/000001..000014`).
- **التكامل مع المحرك:** يمر عبر `EngineCommand` و`EngineResult` الموحدين (`internal/engine/port`)، مع استخدام `shopspring/decimal` في العقود لمنع فقدان الدقة المالية.
- **نقطة الاحتكاك:** اتصال `cmd/worker` و`cmd/admin` المباشر بـ `ENGINE_DB_DSN` (`ARCH-005`) وعدم تماثل تمرير `Principal` في `ReverseEntry` (`ARCH-002`).

---

## 12. Runtime Lifecycle and Operational Architecture

- تدير `internal/server.Lifecycle` دورة الحياة الكاملة (`Startup` -> `Serving` -> `Drain` -> `Graceful Shutdown` -> `Reverse Cleanup`) مع مهلات صريحة (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, `DrainDelay`, `ShutdownGrace`).
- فحوص `/livez` و`/readyz` و`/startupz` تفحص الاتصال والمخطط (`CheckIntegrationSchema`).
- العامل يفصل سياق الدفعة (`context.WithoutCancel`) عن إشارة `SIGTERM` حتى لا تنقطع العمليات الجارية فجأة، وينتظرها ضمن `SHUTDOWN_GRACE_PERIOD` (`15s`).

---

## 13. Reliability, Security, and Safe-Execution Considerations

- **الاعتمادية:** آلة حالة صارمة (`lifecycle_fsm.go`)، `Fencing Token` + `CAS`، `OutboxRelay` مع `DEAD_LETTER`، `RetryBudget`، و`CircuitBreaker`.
- **الأمان:** JWT `HS256` بمفتاح لا يقل عن 32 بايت، فصل مهام (`SoD`) في `ActorPrincipal.Validate()`، تسجيل تدقيق قبل العمليات الإدارية، حماية `netguard` ضد SSRF/DNS-rebinding ومنع التحويلات، وحاويات غير جذرية (`65532`) بنظام ملفات للقراءة فقط.
- **Safe-Execution Disclosures:**
  - **Sensitive evidence sanitized:** `Yes` (لم تُنسخ أي قيم أسرار أو سلاسل اتصال حقيقية).
  - **Commands actually run:**
    - `ls -la`, `git rev-parse --short HEAD`, `git branch --show-current`, `git log -n 5 --oneline` (Purpose: workspace & revision discovery; Environment: local Linux; Date: `2026-12-07`; Result: exit `0`).
    - `go version && go list -json ./...` + Python static graph script (Purpose: package inventory & static dependency/SCC metrics; Environment: local Linux `go1.26.3`; Date: `2026-12-07`; Result: exit `0`, 31 packages, 0 SCCs).
    - `grep -rn "accountant_engine" cmd internal tests` & `grep` for architecture tests (Purpose: ACL boundary verification; Date: `2026-12-07`; Result: exit `0`).
  - **Checks not run and why:** `go test ./...`, `go vet ./...`, اختبارات PostgreSQL 16 الحية، وبناء صور Docker (`Not run` التزاماً ببروتوكول القراءة فقط الآمنة `SAFE_EXECUTION_PROTOCOL.md` دون تنفيذ شيفرة المستودع أو تعديل بيئة خارجية).
  - **No unapproved side effects performed:** `Yes` (لم يكتب إلا ملف التقرير هذا في `docs/analysis_reports/` وفق طلب المستخدم الصريح).

---

## 14. Testability and Architecture Fitness

- توفر المنافذ (`InboundPort`, `LifecycleStore`, `EngineGateway`, `OutboxStore`, `ReplayStore`) فواصل اختبار (`test seams`) ممتازة تتيح اختبار كل حزمة بمعزل عن قاعدة البيانات والمحرك.
- توجد اختبارات عقد (`tests/contract`) واختبارات تكامل (`tests/integration`) وE2E (`tests/e2e`)، وبوابة تغطية `40.0%` في `.github/workflows/ci.yml`.
- **النقص المعماري:** لا يوجد اختبار لياقة معمارية (`Architecture Fitness Test`) يتحقق آلياً من قواعد الاستيراد بين الحزم (`ARCH-006`).

---

## 15. Documentation-to-Code Drift

- **التطابق العام:** التطابق بين `README.md` و`INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` والتنفيذ الفعلي **مرتفع جداً** (نقاط الدخول، حدود `connectors`/`ingestion`، عزل `engine/gateway`، مراحل `server.Lifecycle`، وهجرات `000001..000014` كلها متطابقة).
- **فروقات طفيفة / وثائق غير مكتملة:**
  1. `CURRENT_PROJECT_STATUS.md:9` يذكر `HEAD 5b38709` بينما المستودع الفعلي عند `85907dd` (وجود التزامين لاحقين `64a17a9` و`85907dd` — *Stale documentation*).
  2. `README.md:88` يوثق السلوك المحلي لكل عملية لـ `RetryBudget` و`CircuitBreaker`، ولا يوثق نفس الطبيعة المحلية لـ `RateLimiter` في `cmd/api` و`cmd/admin` (`ARCH-003` — *Undocumented implementation detail*).

---

## 16. Prioritized Remediation Roadmap

| Priority | Finding ID(s) | Recommended action | Dependencies | Effort | Owner | Verification |
| --- | --- | --- | --- | --- | --- | --- |
| **P1 (Immediate)** | `ARCH-001` | فصل `OutboxRelay` في goroutine مستقل عن حلقة `inbox_events` وإضافة تزامن محدود قابل للتهيئة للعامل | لا يوجد | M | *Not supplied* | اختبار عامل متزامن يثبت عدم تأثر Outbox بتوقف/بطء Engine + `p15_soak_test` |
| **P1 (Immediate)** | `ARCH-002` | تمرير `TenantID` و`ActorID` في `ReversalGateway.ReverseEntry` وإرفاق `publicapplication.WithPrincipal` في `SDKGateway.ReverseEntry` | لا يوجد | S | *Not supplied* | اختبار عقد في `tests/contract/engine_gateway_contract_test.go` يؤكد وجود `Principal` |
| **P2 (Next Sprint)** | `ARCH-006` | إضافة اختبار `TestArchitectureImportBoundaries` في `tests/contract/` وتشغيله في CI | لا يوجد | XS | *Not supplied* | كسر متعمد للاستيراد يفشل `go test ./tests/contract` |
| **P2 (Next Sprint)** | `ARCH-003`, `ARCH-005` | توثيق معادلة `RateLimiter` لكل نسخة (أو نقلها للـ Ingress) وتقييد صلاحيات `ENGINE_DB_DSN` لـ `cmd/admin` للقراءة فقط | لا يوجد | XS–S | *Not supplied* | مراجعة `README.md` / `ingress.yaml` وفحص صلاحيات DB في البيئة |
| **P3 (Backlog)** | `ARCH-007` | استبدال `interface{}` في `prepareClaimed` بـ `CanonicalEventStore` صراحةً | لا يوجد | XS | *Not supplied* | `go test ./internal/orchestration` |
| **P3 (Backlog)** | `ARCH-004` | تفكيك `internal/persistence/postgres` إلى حزم فرعية حسب المجال عند التوسع القادم | لا يوجد | M | *Not supplied* | `go build ./...` وانخفاض `Ce` لكل حزمة تخزين |

---

## 17. Change and Migration Risks

- **تعديل تزامن العامل (`ARCH-001`):** زيادة التزامن داخل كل نسخة عامل قد ترفع استهلاك اتصالات PostgreSQL ومنافسة الأقفال على `accountant_engine`؛ يجب ربط `WORKER_CONCURRENCY` بسقف `pgxpool` واختباره باختبار النقع (`soak test`).
- **تعديل `ReversalGateway` (`ARCH-002`):** تغيير توقيع الواجهة يؤثر على المحاكيات (`fakes`) في `internal/orchestration/ufis_processor_test.go`؛ سهل الحصر داخل المستودع.
- **الاعتماد على `accountant_engine v1.0.0` (`ARCH-005`):** أي ترقية مستقبلية للمحرك تغير مخطط PostgreSQL تتطلب تزامناً دقيقاً في النشر مع `worker` و`admin`.

---

## 18. Unknowns and Required Validation

1. **سلوك `accountant_engine.Ledger().ReverseEntry` مع غياب `Principal` (`ARCH-002`):** يتطلب فحص مستودع `accountant_engine` أو تشغيل اختبار تكامل لسيناريو تعويض `ATOMIC` ضد المحرك الفعلي.
2. **سياسة تحديد المعدل على مستوى Kubernetes Ingress (`ARCH-003`):** يتطلب مراجعة `deploy/k8s/ingress.yaml` وإعدادات الـ Ingress Controller الفعلية.
3. **التحقق الحي (Runtime Verification):** تشغيل `go test -race -count=1 ./...` واختبارات التكامل على PostgreSQL 16 للنسخة `85907dd` للتأكد من مطابقة نتائج المراحل السابقة.

---

## 19. Final Architecture Verdict

- **What is sound:** التقسيم الثلاثي للمستويات (`Data` / `Worker` / `Control`)، ونواة العقود الخالية من التبعيات، وطبقة ACL الصارمة في `internal/engine/gateway`، وآلة الحالة مع `Fencing Token` و`Outbox`، وضوابط الأمان (`netguard`, `SoD`, `redaction`, non-root OCI) تمثل أساساً هندسياً صلباً وموثقاً بوضوح.
- **What is fragile:** اقتران حلقتي `Inbox` و`Outbox` تسلسلياً في `cmd/worker` (`ARCH-001`)، وغياب `Principal` في مسار عكس القيود (`ARCH-002`)، وغياب اختبار CI آلي يحرس حدود الاستيراد (`ARCH-006`).
- **What blocks confidence/readiness:** عدم تشغيل الاختبارات الحية في هذه الجلسة (بسبب وضع القراءة فقط) وعدم التحقق من متطلب `Principal` داخل `accountant_engine` في مسار `ReverseEntry`.
- **What should be addressed first:**
  1. فصل حلقة `OutboxRelay` عن `inbox_events` وإضافة تزامن محدود في `cmd/worker` (`ARCH-001`).
  2. إكمال تمرير `Principal` في `ReversalGateway.ReverseEntry` (`ARCH-002`).
  3. إضافة اختبار حدود الاستيراد المعمارية في `tests/contract` (`ARCH-006`).
- **Important trade-offs accepted or requiring a decision:** الإبقاء على تضمين `accountant_engine` داخل العملية (`ARCH-005`) وحالة `RetryBudget`/`CircuitBreaker`/`RateLimiter` المحلية لكل Pod (`ARCH-003`, `ARCH-008`) مقبولان حالياً شريطة توثيق حدود التحجيم لكل نسخة وتقييد صلاحيات قاعدة بيانات المحرك لـ `cmd/admin`.
