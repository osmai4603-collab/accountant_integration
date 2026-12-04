# تقرير تحليل وتقييم مشروع `accountant-integration`

- **تاريخ التقييم:** 2026-12-04
- **نطاق التحليل:** الشيفرة المصدرية (`cmd/`، `internal/`، `migrations/`، `tests/`)، التكوين (`configs/`، `go.mod`)، والوثائق المعمارية وتقارير الإغلاق (`docs/`، `README.md`).
- **حالة التحقق المباشر أثناء التقييم:**
  - `go vet ./...`: ناجح دون أخطاء.
  - `go test ./...`: ناجح على مستوى اختبارات الوحدة؛ مع ملاحظة خلو حزمتي `cmd/admin` و`tests/contract` من ملفات اختبار، واعتماد اختبارات التكامل الحية على `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` (غير مضبوطين في بيئة الفحص).

---

## 1. الملخص التنفيذي (Executive Summary)

يمثل مشروع `accountant-integration` طبقة تكامل محاسبية ناضجة ومصممة بعناية لربط الأنظمة القطاعية المتنوعة (POS، ERP، WMS، MES) بالمحرك المحاسبي [`accountant_engine`](../../../README.md) عبر واجهاته العامة المنشورة فقط. يظهر المشروع انضباطاً هندسياً ومعمارياً عالياً في فصل المسؤوليات، وإدارة دورة حياة الأحداث، والأمن، وقابلية التعافي، إلا أنه لا يزال غير جاهز للإطلاق الإنتاجي الكامل بسبب عوائق تشغيلية وبنيوية محددة (أبرزها اعتماد البناء المحلي على المستودع الشقيق في [go.mod](../../../go.mod)، وغياب بنية CI/CD والحاويات، وبعض التفاصيل التشغيلية في جدولة الموصلات وتصريف Outbox).

| مستوى التقييم | التقدير العام | الخلاصة المركزة |
| --- | --- | --- |
| **المستوى الوظيفي** | **جيد جداً (8.5 / 10)** | تغطية قوية لدورة الحدث المحاسبي، محرك الاشتقاق الموحد (UFIS)، العملات المتعددة (FX)، منظومة الموصلات، والمطابقة الثلاثية؛ مع فجوات ثانوية في العقود المنشورة وبعض الموصلات. |
| **المستوى المعماري والهندسي والتقني** | **ممتاز مع ملاحظات (8.8 / 10)** | فصل صارم للمستويات (Data / Worker / Control)، طبقة ACL نظيفة، نواة عقود مستقلة، واختبارات شاملة؛ مقابل تضخم بعض ملفات المنطق المعقد وغياب اختبارات `cmd/admin` و`tests/contract`. |
| **المستوى الإنتاجي والتشغيلي** | **متوسط – غير مكتمل (6.5 / 10)** | أسس تشغيلية ممتازة (Graceful Shutdown، SSRF Netguard، Prometheus، SoD، Migrations) لكنه متوقف على إزالة `replace` المحلي، غياب CI/CD وDockerfile، واختناق Outbox/Pull في `cmd/worker`. |

---

## 2. المستوى الأول: التقييم الوظيفي (Functional Evaluation)

### 2.1 نقاط القوة الوظيفية

1. **تغطية شاملة لدورة الحياة المحاسبية للأحداث (`Event Lifecycle`)**:
   - يدعم النظام آلة حالة صريحة وموثقة في [lifecycle_fsm.go](../../../internal/contracts/lifecycle_fsm.go) تشمل 13 حالة (`RECEIVED`، `ACCEPTED`، `REJECTED`، `QUEUED`، `PROCESSING`، `SUBMITTED`، `POSTED`، `RETRY_WAIT`، `TERMINAL_FAILED`، `ENGINE_REJECTED`، `RECONCILIATION_REQUIRED`، `NO_FINANCIAL_IMPACT`، `PARTIALLY_POSTED`).
   - يمنع الخلط بين القبول التقني (`ACCEPTED`) والترحيل المحاسبي الفعلي (`POSTED`)، ويعالج الحالات الرمادية (`AMBIGUOUS` / `SUBMITTED`) عبر المطابقة والاستعلام من المحرك قبل إعادة الإرسال.
2. **محرك الاشتقاق المحاسبي الموحد (UFIS) ودعم القطاعات المتعددة**:
   - انتقال واضح من المسار الخطي البسيط (`P2`) إلى نموذج اشتقاق متعدد الأحداث (`0 / 1 / N` لكل حدث تشغيلي) عبر [derivation.go](../../../internal/derivation/derivation.go) و[ufis_processor.go](../../../internal/orchestration/ufis_processor.go).
   - تسجيل 6 أنواع أحداث قطاعية في [normalizer.go](../../../internal/normalization/normalizer.go): مبيعات POS، مرتجعات POS، فواتير مبدئية (Proforma)، فواتير مشتريات ERP، حركات مخزون WMS، وأوامر تصنيع MES، مع دعم خطط الاشتقاق المؤرخة (`Effective-Dated`) والقواعد القابلة للإدارة.
   - دعم سياسات الترحيل المجمّع `ATOMIC` (مع التعويض/المصالحة) و`INDEPENDENT` (النجاح الجزئي `PARTIALLY_POSTED`).
3. **دعم العملات المتعددة وأسعار الصرف (Multi-Currency & FX)**:
   - تنفيذ مزود أسعار صرف مخزّن ومؤرخ (`StoredFXRateProvider`) في [fx.go](../../../internal/mapping/fx.go) مع التحقق من رموز ISO 4217 ومنازل الكسور العشرية (`MinorUnits`)، وتمرير أبعاد العملة وسعر الصرف ومصدره عبر [gateway.go](../../../internal/engine/gateway/gateway.go).
4. **منظومة موصلات متكاملة (`Connectors Framework`)**:
   - دعم الاستقبال الفوري عبر Webhooks الموقعة بـ HMAC-SHA256 في [webhook.go](../../../internal/connectors/webhook.go).
   - دعم السحب المجدول `REST Pull` مع الترقيم (Pagination) وحفظ `Checkpoint` بعد قبول الدفعة في [rest_pull.go](../../../internal/connectors/rest_pull.go).
   - دعم الاستيراد الدفعي للملفات (`CSV` / `JSONL`) مع التحقق من `Checksum` في [batch_importer.go](../../../internal/connectors/batch_importer.go)، ودعم مصادقة `OAuth2` وتشفير الرموز بـ AES-GCM في [oauth2.go](../../../internal/connectors/oauth2.go).
5. **الحوكمة الإدارية والمطابقة الثلاثية (`Control Plane & Reconciliation`)**:
   - واجهات إدارية في [handler.go](../../../internal/admin/handler.go) و[ufis_handler.go](../../../internal/admin/ufis_handler.go) و[connectors.go](../../../internal/admin/connectors.go) تغطي: استعراض الأحداث، إعادة التشغيل (`Replay`) بسبب إلزامي، تشغيل المطابقة وتسوية الفروقات بدليل إثبات، إدارة قواعد UFIS وخرائطها، وإدارة الأنظمة المتصلة وتدوير أسرار HMAC.

### 2.2 نقاط الضعف والفجوات الوظيفية

1. **محدودية تغطية القنوات وصيغ الملفات**:
   - استيراد الملفات يقتصر على `CSV` و`JSONL` ولا يدعم `Parquet` أو صيغاً أخرى شائعة في مستودعات البيانات (كما هو موثق في [README.md](../../../README.md)).
   - تفعيل مسار UFIS يعتمد على قائمة بيضاء في متغير البيئة `UFIS_EVENT_TYPES`؛ أي نوع حدث غير مدرج يعود تلقائياً إلى مسار `P2` القديم الذي يشترط عملة مطابقة للعملة الوظيفية وسعر صرف `1`.
2. **غياب واجهة استعلام عامة لحالة الحدث من جهة الأنظمة المتصلة (`Status Query API`)**:
   - المستمع العام في [main.go](../../../cmd/api/main.go) يوفّر فقط `POST /v1/inbound/{connector}/events` ونقاط الصحة، بينما استعراض حالة الأحداث متاح فقط عبر `cmd/admin` بصلاحيات إدارية، مما يقيّد الأنظمة المصدرية التي لا تعتمد على Outbox Webhooks من الاستعلام الذاتي عن حالة أحداثها.
3. **غياب الترقيم (`Pagination`) والبحث المتقدم في بعض استعلامات الإدارة**:
   - نقطة `GET /admin/v1/events` تعتمد على `limit` و`status` فقط دون مؤشر ترقيم (`cursor`/`offset`) أو تصفية زمنية، وهو ما يصبح قيداً وظيفياً عند نمو جدول `inbox_events`.

---

## 3. المستوى الثاني: التقييم المعماري والهندسي والتقني

### 3.1 نقاط القوة المعمارية والهندسية

1. **فصل صارم للمستويات التنفيذية (`Separation of Planes`)**:
   - **`cmd/api` (Data Plane):** معزول تماماً عن المحرك المحاسبي وعن `ENGINE_DB_DSN`؛ مهمته التحقق من التوقيع، فرض Idempotency، والحفظ الدائم السريع في `Inbox` ثم الرد بـ `202 Accepted`.
   - **`cmd/worker` (Processing Plane):** المضيف الوحيد لـ `sdk.Engine` والمحرك المحاسبي عبر [gateway.go](../../../internal/engine/gateway/gateway.go).
   - **`cmd/admin` (Control Plane):** مفصول عن مسار الاستقبال العام، ومخصص للمطابقة وإدارة التكوين والتشغيل الإداري.
2. **طبقة مكافحة فساد (`Anti-Corruption Layer`) منضبطة**:
   - الفحص المباشر للاستيرادات يثبت أن حزمة [gateway.go](../../../internal/engine/gateway/gateway.go) هي الحزمة الوحيدة داخل `internal/` التي تستورد حزم `accounting_engine/pkg/sdk` و`pkg/api/v1/*` و`pkg/spi/*`. بقية الطبقات تتعامل مع `EngineGateway`, `EngineCommand`, و`EngineResult` فقط.
3. **نواة عقود نقية (`Zero-Dependency Core`)**:
   - حزمة `internal/contracts` ([envelope.go](../../../internal/contracts/envelope.go)، [lifecycle_fsm.go](../../../internal/contracts/lifecycle_fsm.go)، [economic_event.go](../../../internal/contracts/economic_event.go)، [money.go](../../../internal/contracts/money.go)) معزولة عن قواعد البيانات وHTTP والمحرك، وتعتمد على `shopspring/decimal` للدقة المالية بدلاً من `float64`.
4. **مواءمة واضحة مع نمط `Ports & Adapters` وتطابق قواعد البيانات**:
   - حزم المجال تعرّف المنافذ (`Interfaces`)، وتنفّذها حزمة `internal/persistence/postgres` (مثل `InboxStore`, `LifecycleStore`, `OutboxStore`, `UFISAdminStore`).
   - وجود قيود حماية على مستوى قاعدة البيانات (تطابق جدول انتقالات الحالة، ومنع `UPDATE`/`DELETE` على سجلات التدقيق `audit_logs`).
5. **أمن هندسي متأصل (`Security by Design`)**:
   - التحقق من `ActorPrincipal` في [principal.go](../../../internal/security/principal.go) يطبق **فصل المهام (Separation of Duties - SoD)** صراحةً ويمنع الجمع بين الأدوار المتعارضة (`READ_ONLY_AUDIT`, `REPLAY_OPERATOR`, `CONFIG_ADMIN`).
   - فرض نطاق الشركة (`company_ids`) لمنع ثغرات BOLA، وتطبيق `allowed_ledger_ids` الصريحة (تُنشأ فارغة افتراضياً في الهجرة `000008` لرفض أي دفتر غير مصرح به).
   - تنقيح الأسرار في السجلات (`Redaction`) عبر `internal/observability/redacting_handler.go` و`internal/security/redaction.go`.
   - حماية اتصالات Outbox وREST Pull من هجمات SSRF وDNS Rebinding في [public_http.go](../../../internal/netguard/public_http.go) عبر فحص عنوان IP الفعلي لحظة الاتصال (`Dialer.Control`) ومنع التحويلات (`CheckRedirect`).

### 3.2 نقاط الضعف المعمارية والتقنية

1. **تبعية محلية كاسرة للعزل في `go.mod`**:
   - يحتوي [go.mod](../../../go.mod) على السطر `replace github.com/osmai4603-collab/accounting_engine => ../accountant_engine`، وهو ما يفرض وجود المستودع الشقيق على القرص المحلي ويمنع البناء المعزول في CI/CD أو الحاويات (كما هو موثق في [P13-completion-report.md](../../ard/P13-completion-report.md)).
2. **تسلل تفصيل تخزين المحرك إلى `cmd/admin`**:
   - رغم أن `cmd/admin` لا يستورد `pkg/sdk`، إلا أنه يستورد `accounting_engine/storage/postgres` في [main.go](../../../cmd/admin/main.go) ويتصل مباشرة بـ `ENGINE_DB_DSN` لقراءة حالة Idempotency عبر `gateway.NewStatusReader`. هذا يربط Control Plane بقاعدة بيانات المحرك ومخططها الداخلي بدلاً من عزلهما خلف واجهة خدمة أو Gateway مستقل.
3. **تضخم بعض وحدات المنطق (`High File Complexity`)**:
   - ملفات مثل [ufis_processor.go](../../../internal/orchestration/ufis_processor.go) (638 سطراً)، [rules.go](../../../internal/rules/rules.go) (625 سطراً)، [reconciliation.go](../../../internal/reconciliation/reconciliation.go) (523 سطراً)، و[ufis_handler.go](../../../internal/admin/ufis_handler.go) (508 أسطر) تركز قدراً كبيراً من المسؤوليات في ملف واحد، مما يزيد كلفة الصيانة والمراجعة مستقبلاً.
4. **فجوات في التغطية الاختبارية الهيكلية**:
   - المجلد `tests/contract` لا يحتوي على أي ملفات اختبار (`[no test files]`) رغم وجوده كبوابة لاختبار العقود مع المحرك والأنظمة المصدرية.
   - حزمة `cmd/admin` لا تحتوي على ملفات اختبار خاصة بتكوينها وتشغيلها (`cmd/admin` `[no test files]`) مقارنة بـ `cmd/api` و`cmd/worker`.
5. **غياب مواصفات العقود الآلية (`OpenAPI` / `JSON Schema`)**:
   - على الرغم من وجود توثيق عربي ممتاز وغني جداً في `docs/`، لا توجد ملفات `OpenAPI 3.x` أو `JSON Schema` قابلة للتحقق الآلي لواجهات `cmd/api` و`cmd/admin` وعقود الأحداث الواردة.

---

## 4. المستوى الثالث: التقييم الإنتاجي والتشغيلي (Production-Readiness Evaluation)

### 4.1 نقاط القوة الإنتاجية

1. **دورة حياة خادم HTTP احترافية (`Server Lifecycle`)**:
   - يطبق [lifecycle.go](../../../internal/server/lifecycle.go) جميع المراحل السبع: التحقق من الإعدادات، مهلات HTTP الكاملة (`ReadTimeout`, `ReadHeaderTimeout` للحماية من Slowloris، `WriteTimeout`, `IdleTimeout`)، نقاط فحص `/livez` و`/readyz` و`/startupz`، مهلة تصريف الحمل `DRAIN_DELAY` لإزالة العقدة من Load Balancer، مهلة `SHUTDOWN_GRACE_PERIOD`، وتنظيف الموارد بالترتيب العكسي.
2. **معالجة موثوقة ومقاومة للأعطال (`Resilience`)**:
   - استخدام `Lease + Fencing Token + CAS Version` في العامل لمنع تداخل النسخ المتعددة أو الكتابة المتأخرة (`Stale Lease`).
   - تطبيق `RetryPolicy` مع `Exponential Backoff + Full Jitter`، وميزانية إعادة محاولة (`RetryBudget`)، وقاطع دائرة (`CircuitBreaker`) في [retry.go](../../../internal/reliability/retry.go)، مع مسار `DLQ` و`Outbox` مضمونَين معاملاتياً.
3. **رصد وتتبع موزّع (`Observability & Tracing`)**:
   - دعم W3C `traceparent` (الإصدار `00`) وتمريره من `cmd/api` عبر `Inbox` إلى `cmd/worker` ثم إلى طلبات `Outbox`.
   - تصدير مقاييس Prometheus في [metrics.go](../../../internal/observability/metrics.go) على منفذ صحة العامل المعزول (`WORKER_HEALTH_ADDR`) لحمايتها من التعرض العام.
4. **إدارة هجرات قاعدة البيانات (`Schema Migrations`)**:
   - 11 هجرة مرقمة في `migrations/` من `000001` إلى `000011` مع ملفات `up` و`down`، وفحص جاهزية المخطط (`/readyz`) عند التشغيل.

### 4.2 نقاط الضعف والمخاطر الإنتاجية الحرجة

1. **عائق الإطلاق الأساسي — غياب `CI/CD` وحزم النشر (`P13-01` وDevOps)**:
   - المجلد `.github/` فارغ (لا توجد Workflows للاختبار أو الفحص الأمني أو البناء).
   - لا يوجد `Dockerfile` أو `docker-compose.yml` أو `Makefile` أو قوالب نشر (`Kubernetes` / `Helm`).
   - لا يمكن بناء المشروع في بيئة نظيفة معزولة ما دام `go.mod` يشير إلى `../accountant_engine`.
2. **اختناق تصريف `Outbox` في دورة العامل (`Worker Outbox Throughput Bottleneck`)**:
   - في دالة `processBatch` داخل [main.go](../../../cmd/worker/main.go#L215-L219)، يتم استدعاء `processor.ProcessOne(ctx)` في حلقة حتى `batchSize` (افتراضياً 50)، بينما يتم استدعاء `outbox.ProcessOne(ctx)` **مرة واحدة فقط** في نهاية الدفعة! عند معالجة 50 حدثاً في الدفعة، يتراكم 49 إشعاراً في Outbox لكل دورة اقتراع (`WORKER_POLL_INTERVAL = 2s`).
3. **قصوران في جدولة سحب الموصلات (`REST Pull Scheduler`)**:
   - في [main.go](../../../cmd/worker/main.go#L108)، لا يتم تشغيل `runConnectorPullSchedule` إلا إذا كان `len(runtime.pullJobs) > 0` **لحظة إقلاع العامل**. وبالتالي، إذا أُضيف موصل `REST_PULL` جديد عبر `cmd/admin` أثناء التشغيل، فلن يبدأ العامل بسحبه حتى يُعاد تشغيل العامل.
   - في `buildConnectorPullJobs` ([main.go](../../../cmd/worker/main.go#L542-L545))، إذا فشل تهيئة موصل واحد، تفشل الدالة بأكملها وتعود بقائمة فارغة (`jobs = nil`) مما يعطّل سحب بقية الموصلات السليمة.
   - عند تشغيل عدة نسخ من `cmd/worker`، تنفذ كل نسخة جدول السحب بشكل مستقل ما لم يُفرض قفل موزع على مستوى الموصل.
4. **تواضع الإنتاجية للنسخة الواحدة من العامل ومحدودية الآليات المحلية**:
   - يستخدم العامل قناة `batchSlot := make(chan struct{}, 1)` مما يعني معالجة تسلسلية تماماً (حدث واحد تلو الآخر) داخل النسخة الواحدة.
   - `RetryBudget` و`CircuitBreaker` محليان في ذاكرة كل عملية عامل؛ التوسع الأفقي يتطلب إعادة حساب وضبط `RETRY_BUDGET_LIMIT = floor(G / N)` يدوياً، ولا يوفر حماية موحدة لحالة المحرك عبر النسخ.
5. **أداء نقطة `/metrics` تحت ضغط المراقبة**:
   - كل طلب `GET /metrics` في [metrics.go](../../../internal/observability/metrics.go) ينفذ استعلاماً مباشراً على PostgreSQL (`source.Snapshot(ctx)` بمهلة 3 ثوانٍ) دون تخزين مؤقت (Caching) أو تجميع دوري في الخلفية، مما قد يضغط على قاعدة البيانات عند تكرار السحب (Scraping) أو كبر الجداول.
6. **غياب بعض ضوابط الحافة الإنتاجية (`Edge & Hardening`)**:
   - لا يوجد `Rate Limiting` مدمج على `cmd/api` أو `cmd/admin` (يعتمد كلياً على بوابة API خارجية).
   - لم يُنفذ بعد اختبار تحمل (`Soak Test`) طويل الأمد على بيئة مماثلة للإنتاج (أقصى ما تم التحقق منه محلياً هو 1000 حدث تحت `-race` في 26.8 ثانية وفق [P13-completion-report.md](../../ard/P13-completion-report.md)).

---

## 5. خارطة طريق مقترحة لمعالجة نقاط الضعف

| الأولوية | البند | الإجراء المقترح | الأثر المتوقع |
| --- | --- | --- | --- |
| **P0 (حرج قبل الإنتاج)** | إغلاق `P13-01` وبناء CI/CD | نشر إصدار موسوم من `accountant_engine` وإزالة `replace` من [go.mod](../../../go.mod)، وإضافة GitHub Actions (`go test -race`, `go vet`, فحص الهجرات) و`Dockerfile` متعدد المراحل لكل خدمة. | تمكين البناء المعزول والنشر المتكرر الموثوق. |
| **P0 (حرج قبل الإنتاج)** | إصلاح تصريف `Outbox` في العامل | تعديل `processBatch` في [main.go](../../../cmd/worker/main.go) لتصريف رسائل `Outbox` في حلقة (حتى حد دفعة مضبوط) أو فصلها في goroutine مستقلة بمهلتها الخاصة. | منع تراكم إشعارات `Outbox` تحت الحمل. |
| **P0 (حرج قبل الإنتاج)** | إصلاح جدولة `REST_PULL` | تشغيل `runConnectorPullSchedule` دائماً عندما يكون `CONNECTOR_PULL_INTERVAL > 0` دون اشتراط `len(runtime.pullJobs) > 0` عند البدء، وعزل أخطاء كل موصل عن الآخر، وإضافة قفل/تنسيق عند تعدد النسخ. | تفعيل الموصلات الديناميكية ومنع تعطل الكل بسبب موصل واحد. |
| **P1 (مهم للاستقرار)** | تخزين مؤقت لمقاييس `/metrics` | تحديث `OperationalSnapshot` في الخلفية دورياً (مثلاً كل 10–15 ثانية) بدلاً من استعلام PostgreSQL عند كل طلب scrape. | حماية قاعدة البيانات أثناء المراقبة المكثفة. |
| **P1 (مهم للاستقرار)** | اختبارات `cmd/admin` و`tests/contract` | إضافة اختبارات تكامل لـ `cmd/admin` وتفعيل حزمة `tests/contract` للتحقق الآلي من عقود المحرك والأنظمة المصدرية، مع تنفيذ soak test طويل على بيئة شبه إنتاجية. | رفع الثقة في التغييرات ومنع الانحدار في العقود. |
| **P2 (تحسين هندسي)** | تفكيك الملفات الكبيرة وواجهات الإدارة | تقسيم [ufis_processor.go](../../../internal/orchestration/ufis_processor.go) و[rules.go](../../../internal/rules/rules.go) إلى وحدات أصغر، وإضافة ترقيم (`cursor pagination`) في `GET /admin/v1/events`، ونشر مواصفة `OpenAPI`. | تحسين قابلية الصيانة وتجربة التكامل. |
