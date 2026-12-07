# تقرير المراجعة المعمارية المستقلة (Independent Software Architecture Review)

> [!NOTE]
> **وثيقة مؤرشفة:** هذا التقرير لقطة تدقيق بتاريخ 2026-12-08، ولا يمثل الحالة الحالية بعد إغلاق خطة المعالجة. راجع [حالة المشروع المعتمدة](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

> **المشروع / المستودع:** `accountant_integration` (`github.com/osmai4603-collab/accountant_integration`)  
> **المراجعة / Commit:** `ad1eabf` (مع تعديل غير مُثبّت في `docs/analysis/proposals/console-architecture-proposal-ar.md`)  
> **تاريخ المراجعة:** 2026-12-08  
> **الدور النشط:** Independent Software Architecture Auditor (مدقق معماري برمجي مستقل)  
> **النطاق:** مراجعة معمارية شاملة للمستودع (`cmd/`, `internal/`, `migrations/`, `deploy/`, `tests/`, `.github/workflows/`, `docs/`)  
> **وضع المراجعة:** Audit-only (قراءة وتحليل ثابت بالوضع الآمن دون تعديل الشيفرة)  
> **خط الأساس (Baseline):** `Baseline unavailable` — تمثل هذه المراجعة نقطة مرجعية مستقلة لحالة المستودع الحالية عند `ad1eabf` (توجد تقارير مراجعة سابقة مؤرشفة في `docs/archive/analysis_reports/` ولكن لم يُعتمد عليها كخط أساس قابل للمقارنة الرقمية لاختلاف أداة القياس ونموذج الرسم البياني).

---

## 1. التقييم التنفيذي (Executive Assessment)

- **التقييم العام:**  
  يمتلك المشروع بنية **Modular Monolith / Multi-Process Service** ناضجة ومنضبطة نسبياً بلغة Go (`Go 1.26.0`)، مع فصل فعلي جيد بين ثلاث وحدات تشغيلية (`cmd/api`، `cmd/worker`، `cmd/admin`) وأداة هجرات (`cmd/migrate`)، وحماية معمارية مبرمجة في اختبارات العقود (`tests/contract/architecture_boundaries_test.go`). مع ذلك، كشف التدقيق المستقل عن **نقاط اقتران تشغيلي وتصميمي جوهرية** تقلل من مرونة التشغيل المستقل وتزيد من تكلفة التغيير مستقبلاً، أبرزها ربط جاهزية `cmd/admin` بـ `cmd/worker`، وتمركز مسؤوليات النقل والتطبيق والمنافذ في `internal/admin`، وازدواجية خطوط المعالجة (`P2` و`UFIS P6`) في `internal/orchestration`.
- **المعمارية المرصودة (Evidence-based):**  
  تجمع البنية الفعلية بين **Ports & Adapters (Hexagonal)** حول نواة عقود صفرية التبعيات (`internal/contracts`) وطبقة **Anti-Corruption Layer (ACL)** صارمة لعزل `accountant_engine` داخل `internal/engine/gateway`، مع نمط **Transactional Inbox / Outbox** عبر PostgreSQL للتواصل غير المتزامن.
- **تعداد النتائج حسب الخطورة (Severity Counts):**
  - **Critical:** `0`
  - **High:** `3` (`ARCH-001`, `ARCH-002`, `ARCH-003`)
  - **Medium:** `3` (`ARCH-004`, `ARCH-005`, `ARCH-006`)
  - **Low:** `1` (`ARCH-007`)
  - **Informational:** `1` (`ARCH-008`)
- **أعلى المخاطر والقرارات المطلوبة:**
  1. **انتشار الأعطال بين `worker` و`admin` (`ARCH-001`):** فشل أو إعادة تشغيل أو استنزاف (`Drain`) `cmd/worker` يُسقط جاهزية `cmd/admin` (`/readyz`) ويمنع بدء تشغيله.
  2. **تداخل المسؤوليات في `internal/admin` (`ARCH-002`):** اعتماد طبقة التخزين (`internal/persistence/postgres/admin` و`ufis`) على حزمة تحتوي أيضاً على طبقة HTTP Transport.
  3. **ازدواجية وتضخم `internal/orchestration` (`ARCH-003`):** وجود مساري `Processor` (P2) و`UFISProcessor` (P6) متوازيين مع استدعاء مزدوج (`GetStatus` ثم `Submit`) في المسار الطبيعي لـ UFIS.
- **قيود النطاق والمناطق غير المفحوصة:**  
  لم يتم فحص الشيفرة المصدرية للمستودع الشقيق `../accountant_engine` (خارج حدود هذا المستودع)، ولم تُشغَّل اختبارات التكامل المعتمدة على قاعدة بيانات PostgreSQL حية لعدم توفر `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` في بيئة التدقيق الساكنة.
- **قيود التنفيذ الآمن (Safe-execution limitations):**  
  تم الالتزام بوضع القراءة الثابتة فقط؛ نُفذت أوامر `go list`, `go vet ./...`, و`go test -count=1 ./tests/contract` فقط دون أي تعديل على الملفات أو اتصال ببيئات خارجية.

---

## 2. أهداف النظام وسمات الجودة (System Goals and Quality Attributes)

- **الغرض والقدرات الحرجة:**  
  طبقة تكامل محاسبية مستقلة تربط الأنظمة القطاعية (POS / ERP / WMS / MES) بالمحرك المحاسبي `accountant_engine` عبر استقبال الأحداث (`Webhook`, `REST Pull`, `CSV/JSONL`)، توحيدها (`Normalization`)، التحقق منها، تطبيق القواعد والاشتقاق (`UFIS Derivation & Rules`)، ترحيلها للمحرك عبر `ACL` مع ضمانات عدم التكرار (`Idempotency`) والمطابقة (`Reconciliation`) والتنبيه (`Outbox`).
- **المستخدمون والجهات الفاعلة:**  
  الأنظمة القطاعية الخارجية (عبر `cmd/api` أو `PullRunner`)، مشغلو التحكم والتدقيق والمطابقة (عبر `cmd/admin` بأدوار `READ_ONLY_AUDIT`, `REPLAY_OPERATOR`, `CONFIG_ADMIN`)، والمحرك المحاسبي `accountant_engine` (داخل عملية `cmd/worker`).
- **القيود وبيئة التشغيل:**  
  Go `1.26.0`، قاعدة بيانات PostgreSQL مستقلة لطبقة التكامل (`INTEGRATION_DB_DSN`) ومنفصلة عن قاعدة بيانات المحرك (`ENGINE_DB_DSN`)، نشر عبر حاويات غير جذرية (UID/GID `65532`) على Kubernetes أو Docker Compose.

| السمة / الهدف | الحالة | المصدر | السيناريو / معيار الاستجابة | الدعم المعماري / الدليل | المقايضة أو الفجوة (Trade-off / Gap) | الثقة |
| --- | --- | --- | --- | --- | --- | --- |
| **عزل المحرك المحاسبي (ACL Isolation)** | `Explicit` | `README.md`, `tests/contract/architecture_boundaries_test.go` | يجب ألا تستورد أي حزمة إنتاجية خارج `internal/engine/gateway` حزم `accountant_engine` | محققة عبر `internal/engine/port` وفحص آلي في `architecture_boundaries_test.go` | عزل ممتاز، لكنه فرض مسار HTTP متزامن من `admin` إلى `worker` (`ARCH-001`) | High |
| **عدم التكرار والاتساق (Idempotency & Integrity)** | `Explicit` | `README.md`, `migrations/000001..000016`, `internal/contracts/lifecycle_fsm.go` | قبول الحدث المكرر بنفس الحمولة (`202 duplicate`) ورفض الحمولة المختلفة (`409`)؛ منع الترحيل المزدوج | `InboxStore.Save` + `fencing_token` في `inbox_events` + فحص `GetStatus` | غياب `fencing_token` رقمي في `outbox_messages` (`ARCH-004`) | High |
| **فصل مستوى التحكم عن البيانات (Control/Data Plane Separation)** | `Explicit` | `cmd/admin/main.go:30-33`, `deploy/k8s/networkpolicy.yaml` | `cmd/admin` لا يملك `ENGINE_DB_DSN` ولا يستورد `gateway` | منفذ على مستوى الإعدادات والشبكة (`NetworkPolicy`) | `admin` يعتمد وقت التشغيل على جاهزية `worker` (`ARCH-001`) | High |
| **الأمان وعزل المستأجرين (Security & SoD)** | `Explicit` | `internal/security/principal.go`, `internal/netguard/public_http.go` | منع تعارض الأدوار الإدارية (SoD)، منع SSRF في الاتصالات الصادرة، وتشفير رموز OAuth2 بـ AES-GCM | `ActorPrincipal.Validate()`، `netguard.NewPublicHTTPClient`، و`PostgresOAuthTokenStore` | سليم معمارياً في الأجزاء المفحوصة | High |
| **قابلية التعديل والتوسع (Modifiability)** | `Inferred` | `internal/orchestration/`, `internal/admin/` | إضافة أنواع أحداث قطاعية جديدة دون تعديل نواة الترحيل | سجل المحولات في `normalization` وقواعد `UFIS` القابلة للتهيئة | تضخم `internal/admin` وازدواجية `P2`/`UFIS` يرفعان كلفة التغيير (`ARCH-002`, `ARCH-003`) | Medium |
| **التحكم في معدل الطلبات (Rate Limiting)** | `Explicit` | `README.md:93`, `deploy/k8s/ingress.yaml`, `internal/server/rate_limit.go` | حماية كل Pod كـ backstop محلي مع حد موزع على مستوى Ingress | `RateLimiter` في `internal/server` + إعدادات `nginx.ingress` | الحد الداخلي محلي في الذاكرة وغير موزع بين النسخ (`ARCH-006`) | High |

---

## 3. مصفوفة تغطية المستودع (Repository Coverage Matrix)

| المجال | النطاق المتوقع | الحالة | الأدلة المفحوصة | الاستثناءات / الفجوات | السبب / القيود |
| --- | --- | --- | --- | --- | --- |
| **حدود المستودع والتهيئة (`go.mod`, `Makefile`, `Dockerfile`)** | ملفات البناء والاعتماديات | `Inspected` | `go.mod`, `go.work`, `Makefile`, `Dockerfile` | — | مكتمل |
| **نقاط الدخول وجذور التركيب (`cmd/*`)** | `api`, `worker`, `admin`, `migrate` | `Inspected` | `cmd/api/main.go`, `cmd/admin/main.go`, `cmd/worker/main.go`, `cmd/worker/bootstrap.go`, `cmd/worker/pull_scheduler.go` | فحص جزئي لـ `cmd/migrate` و`outbox_runner.go` | كافٍ لتحديد البنية والاقتران |
| **العقود والنواة (`internal/contracts`, `internal/config`, `internal/server`)** | العقود، الإعدادات، دورة حياة HTTP | `Inspected` | `lifecycle_fsm.go`, `config.go`, `lifecycle.go`, `rate_limit.go` | — | مكتمل |
| **التنسيق وبوابة المحرك (`internal/orchestration`, `internal/engine/*`)** | معالجات P2 وUFIS، وبوابة المحرك | `Inspected` | `processor.go`, `processor_engine.go`, `retry.go`, `ufis_processor.go`, `ufis_posting.go`, `gateway/runtime.go`, `statushttp/handler.go`, `statusclient/statusclient.go` | تفاصيل `ufis_groups.go` و`gateway/translation.go` | كافٍ لتقييم الحدود والتدفقات |
| **طبقة التحكم (`internal/admin`)** | المعالجات، الخدمات، التحقق | `Partial` | `handler.go`, `service.go`، مخطط الاعتماديات `go list` | لم تُقرأ كل ملفات `*_http.go` سطراً بسطر | كافٍ لتقييم حدود الحزمة |
| **التخزين والهجرات (`internal/persistence/postgres/*`, `migrations/`)** | المتاجر والهجرات `000001..000016` | `Partial` | `inbox_store.go`, `lifecycle_store.go`, `outbox_store.go`, `connector_runtime_store_secrets.go`, الهجرات `000013..000015` | لم تُفحص كل استعلامات `admin_store.go` و`posting_set_store.go` | كافٍ لرصد أنماط القفل والاستنتاج |
| **الأمان والموثوقية والمطابقة (`internal/security`, `netguard`, `reliability`, `reconciliation`)** | التفويض، SSRF، Replay، المطابقة | `Inspected` | `principal.go`, `public_http.go`, `replay.go`, `reconciliation.go` | — | مكتمل |
| **النشر والـ CI (`deploy/k8s/*`, `.github/workflows/ci.yml`)** | ملفات K8s وخط أنابيب CI | `Inspected` | `worker-deployment.yaml`, `admin-deployment.yaml`, `networkpolicy.yaml`, `ci.yml` | `deploy/compose/` مفحوص جزئياً | كافٍ لتقييم الطوبولوجيا |
| **الاختبارات (`tests/contract`, `tests/integration`, `tests/e2e`)** | اختبارات الحدود والعقود والتكامل | `Partial` | `architecture_boundaries_test.go`، وتشغيل `tests/contract` | اختبارات DB/E2E لم تُشغَّل | عدم توفر خادم PostgreSQL في الجلسة |

> **ملاحظة التغطية:** لا تمثل هذه المصفوفة نسبة مئوية للجودة؛ عدم تشغيل اختبارات PostgreSQL الحية يقيّد التحقق التشغيلي من الأداء تحت الضغط الفعلي.

---

## 4. خريطة النظام والمعمارية (System and Architecture Map)

- **المكونات والمسؤوليات:**
  - `cmd/api` (**Data Plane**): استقبال أحداث Webhook، التحقق من التوقيع (`HMAC-SHA256`)، حفظها في `inbox_events` عبر `internal/ingestion`، وتوفير نقطة استعلام الحالة.
  - `cmd/worker` (**Processing & Relay Plane**): سحب الأحداث من `inbox_events` عبر `internal/orchestration`، تنفيذ خط المعالجة (P2 أو UFIS P6)، الترحيل إلى `accountant_engine` عبر `internal/engine/gateway`، تسليم رسائل `outbox_messages` عبر `internal/outboxhttp`، جدولة سحب الموصلات (`REST_PULL`)، واستضافة خادم الصحة الداخلي (`/metrics` و`/internal/v1/engine/events/status`).
  - `cmd/admin` (**Control Plane**): واجهة إدارية محمية بـ JWT (`HS256`) وفصل المهام (SoD) لإدارة الموصلات، قواعد UFIS، المطابقة (`internal/reconciliation`)، وإعادة التشغيل (`Replay`) مع سجل تدقيق غير قابل للتعديل.
  - `cmd/migrate`: أداة CLI لتطبيق هجرات `migrations/` والتحقق منها.
- **مخازن البيانات والملكية:**
  - قاعدة بيانات التكامل (`INTEGRATION_DB_DSN`): مملوكة حصرياً لطبقة التكامل وتصل إليها جميع الخدمات الثلاث (`api`, `worker`, `admin`).
  - قاعدة بيانات المحرك (`ENGINE_DB_DSN`): مملوكة لـ `accountant_engine` ولا يصل إليها سوى `cmd/worker` عبر `internal/engine/gateway`.
- **نموذج الرسم البياني للاعتماديات (`Dependency Graph`):**
  - **المستوى:** حزم Go (`package-level`).
  - **الاتجاه:** `consumer -> dependency` (المستهلك يعتمد على التبعية).
  - **دلالة الحواف:** حواف استيراد Go ثابتة (`static compile-time imports`) وحواف اتصال شبكي وقت التشغيل (`runtime HTTP/DB`).

```mermaid
flowchart LR
    Ext["External Systems (POS/ERP/WMS)"] -->|"POST /v1/inbound (HTTPS)"| API["cmd/api (Data Plane)"]
    Ops["Admin / Auditor"] -->|"JWT HS256 /admin/v1/*"| Admin["cmd/admin (Control Plane)"]
    API -->|"Read/Write inbox_events"| IntDB[("Integration PostgreSQL")]
    Admin -->|"Read/Write admin, ufis, audit, recon"| IntDB
    Worker["cmd/worker (Worker Plane)"] -->|"Claim/Transition/Outbox"| IntDB
    Admin -->|"HTTP GET /readyz & /status (Coupled!)"| Worker
    Worker -->|"ACL: internal/engine/gateway"| Engine["accountant_engine SDK"]
    Engine -->|"pkg/storage/postgres"| EngDB[("Engine PostgreSQL")]
    Worker -->|"Signed HTTPS + netguard"| OutDest["External Webhook Targets"]
```

---

## 5. نقاط القوة المعمارية المثبتة (Demonstrated Architecture Strengths)

| نقطة القوة | الدليل من الكود | القيمة العملية / سمة الجودة المدعومة |
| --- | --- | --- |
| **عزل صارم لمحرك المحاسبة (`ACL`)** | `internal/engine/port/port.go`، `internal/engine/gateway/*`، واختبار `tests/contract/architecture_boundaries_test.go` | يمنع تسرب نماذج `accountant_engine` الداخلية إلى بقية النظام ويفرض الحدود آلياً في CI |
| **نواة عقود صفرية التبعيات** | `internal/contracts` (`Ca = 13, Ce = 0, I = 0.00`) و`lifecycle_fsm.go` | استقرار عالٍ في العقود وآلة الحالات (13 حالة) دون أي اعتماد على قواعد البيانات أو HTTP |
| **حماية `SSRF` وتشفير الأسرار** | `internal/netguard/public_http.go` (فحص IP لحظة الاتصال ومنع التحويلات) و`connector_runtime_store_secrets.go` (AES-GCM مع AAD) | حماية قوية لعمليات Outbox وOAuth2 ضد هجمات الشبكة الداخلية وتسرب الرموز |
| **إدارة دورة حياة HTTP منضبطة** | `internal/server/lifecycle.go` (مهلات Slowloris، `DrainDelay`، إغلاق عكسي للموارد) | إغلاق آمن (`Graceful Shutdown`) متوافق مع Kubernetes دون قطع الطلبات الجارية |
| **أمن مستوى التحكم وفصل المهام** | `internal/security/principal.go` (`Validate()` يمنع جمع الأدوار المتعارضة) و`internal/admin/service.go` (تدقيق إلزامي قبل التنفيذ) | حوكمة تدقيقية قوية تمنع تضارب الصلاحيات وتضمن تسجيل الرفض والتنفيذ |

---

## 6. المقاييس المعمارية وخط الأساس (Architecture Metrics and Baseline / Trends)

- **خط الأساس:** `Baseline unavailable — this review establishes the initial reference point. No historical improvement or regression is claimed.`
- **نطاق القياس:** 39 حزمة Go إنتاجية في `cmd/` و`internal/` (148 ملف إنتاجي، 20,043 سطر كود؛ و77 ملف اختبار، 15,766 سطر).

| المقياس / السؤال | النطاق ونموذج الرسم | التعريف / الصيغة | الأداة والطريقة | التاريخ / المراجعة | النتيجة | التفسير | مقارنة الأساس | القيود |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| **اقتران الحزم (`Ca`, `Ce`, `Instability`)** | 39 حزمة (`cmd` + `internal`)، حواف استيراد Go المباشرة (`consumer -> dependency`) | `I = Ce / (Ca + Ce)` | `go list -f` + تحليل Python ساكن | 2026-12-08 / `ad1eabf` | `internal/contracts`: `Ca=13, Ce=0, I=0.00`<br>`internal/engine/port`: `Ca=11, Ce=0, I=0.00`<br>`internal/orchestration`: `Ca=4, Ce=11, I=0.73`<br>`internal/admin`: `Ca=3, Ce=8, I=0.73` | النواة والمنافذ مستقرة جداً (`I=0.00`)، بينما `orchestration` و`admin` و`persistence/orchestration` (`Ce=7, I=0.88`) تمثل مراكز التجمع الأعلى | `Baseline unavailable` | يقيس الاستيراد الثابت فقط ولا يعكس الترابط عبر قاعدة البيانات |
| **دورات الاعتماد (`Dependency Cycles`)** | رسم الحزم الكامل (`cmd` + `internal`) | فحص المكونات المتصلة بقوة (`SCC`) | `go list` + المترجم | 2026-12-08 / `ad1eabf` | `0` دورات حزمية | بنية DAG نظيفة على مستوى حزم Go | `Baseline unavailable` | لا يغطي الدورات الدلالية داخل الحزمة الواحدة |
| **حجم الحزم الإنتاجية (LOC)** | الملفات غير الاختبارية في `cmd/` و`internal/` | مجموع الأسطر لكل حزمة | فحص Python للنظام المحلي | 2026-12-08 / `ad1eabf` | `internal/admin`: 2,134 LOC (16 ملف)<br>`persistence/postgres/orchestration`: 1,843 LOC<br>`internal/orchestration`: 1,285 LOC | تركز الكود في `internal/admin` و`orchestration` يطابق نتائج ارتفاع `Ce` فيهما | `Baseline unavailable` | يشمل الأسطر الفارغة والتعليقات |

---

## 7. النتائج المعمارية التفصيلية (Findings)

### ARCH-001 — الاقتران التشغيلي وفشل الانتشار المتسلسل بين `cmd/admin` و`cmd/worker`

- **تصنيف الدليل:** Confirmed finding
- **الخطورة (Severity):** High
- **الثقة (Confidence):** High — الدليل مباشر في نقاط الدخول وملفات النشر.
- **حالة دورة الحياة:** Open
- **الاحتمالية (Likelihood, 1–5):** `4` — أفق 12 شهراً: يحدث في كل عملية ترقية متدرجة (`Rolling Update`)، أو إعادة تشغيل، أو تقليص (`Scale-to-zero`) لـ `worker`، أو عند فشل ربط المنفذ `WORKER_HEALTH_ADDR`.
- **الأثر (Impact, 1–5):** `4` — تعطل كامل لواجهة التحكم الإدارية (`cmd/admin`) وعدم جاهزيتها في Kubernetes حتى للعمليات المستقلة عن المحرك.
- **مؤشر الخطر (Risk Index):** `16` (High)
- **نطاق الانفجار (Blast Radius):** جميع عمليات `Control Plane` (`admin` API).
- **جهد المعالجة:** S (Small) — فصل فحص الجاهزية عن `worker` وتفعيل التدهور التدريجي (`Graceful Degradation`).
- **حالة التحقق:** Static evidence only
- **المكونات المتأثرة:** `cmd/admin`, `cmd/worker`, `internal/engine/statusclient`, `deploy/k8s/admin-deployment.yaml`
- **سمة الجودة / الحدود المتأثرة:** التوافر (`Availability`)، الاستقلالية التشغيلية (`Operational Independence`).
- **الحالة المرصودة:** يفرض `cmd/admin/main.go` نجاح `engineStatus.Ping(startupCtx)` عند الإقلاع وداخل `readinessCheck` (`/readyz`). هذا الفحص يطلب `/readyz` من `cmd/worker`. في المقابل، إذا فشل `cmd/worker` في ربط `WORKER_HEALTH_ADDR` فإنه يستمر بالعمل مع تعطيل خادم الصحة ونقطة الحالة، بينما ينهار أو يفقد جاهزيته `cmd/admin`.
- **الأدلة:**
  - `cmd/admin/main.go:66-72` (فشل الإقلاع إذا فشل `engineStatus.Ping`) و`cmd/admin/main.go:146-152` (إدراج `engineStatus.Ping` في `readinessCheck`).
  - `internal/engine/statusclient/statusclient.go:68-73` (بناء `readyURL` على `/readyz`).
  - `cmd/worker/main.go:99-103` (تحويل فشل ربط `WORKER_HEALTH_ADDR` إلى تحذير فقط).
- **الأدلة المضادة المدروسة (Counter-evidence):** العزل يمنع `cmd/admin` من امتلاك `ENGINE_DB_DSN` (هدف أمني مشروع)، لكن ربط جاهزية `admin` بأكمله بتوفر `worker` ليس شرطاً لتحقيق هذا العزل.
- **سيناريو الفشل:** أثناء نشر نسخة جديدة من `worker` أو دخوله في `DrainDelay` (`5s`)، يتحول `/readyz` الخاص بـ `worker` فوراً إلى `503`، فينعكس ذلك على `/readyz` لـ `admin` فيزيله Load Balancer / Kubernetes من الخدمة، فتتوقف عمليات التدقيق وإدارة الموصلات والتسوية.
- **التوصية:** إزالة `engineStatus.Ping` من `startup` و`/readyz` الحرجين لـ `cmd/admin`، والاكتفاء بفحص صحة اتصال `worker` فقط عند استدعاء نقطة `POST /admin/v1/events/{id}/replay` (مع إرجاع `503 Service Unavailable` لتلك العملية فقط عند غياب `worker`)، وجعل فشل ربط `WORKER_HEALTH_ADDR` خطأً قاتلاً (`fatal`) عندما يكون `ENGINE_STATUS_AUTH_TOKEN` مضبوطاً.
- **معايير القبول والتحقق:** إمكانية إقلاع `cmd/admin` واجتياز `/readyz` وخدمة `GET /admin/v1/events` بنجاح أثناء توقف `cmd/worker` في اختبار تكامل.

---

### ARCH-002 — تداخل المسؤوليات في حزمة `internal/admin` واعتماد طبقة التخزين على حزمة النقل

- **تصنيف الدليل:** Confirmed finding
- **الخطورة (Severity):** High
- **الثقة (Confidence):** High — موثق عبر `go list` وقراءة الحزم.
- **حالة دورة الحياة:** Open
- **الاحتمالية (Likelihood, 1–5):** `4` — أفق 12 شهراً: أي تعديل على عقود لوحة التحكم أو إضافة مسارات إدارية جديدة يمس هذه الحزمة المركزية.
- **الأثر (Impact, 1–5):** `3` — ارتفاع اقتران التغيير (`Change Coupling`) وصعوبة إعادة استخدام منطق التطبيق دون سحب حزمة النقل `net/http`.
- **مؤشر الخطر (Risk Index):** `12` (High)
- **جهد المعالجة:** M (Medium)
- **حالة التحقق:** Static evidence only
- **المكونات المتأثرة:** `internal/admin`, `internal/persistence/postgres/admin`, `internal/persistence/postgres/ufis`
- **الحالة المرصودة:** حزمة `internal/admin` (16 ملفاً، 2,134 LOC، `Ce=8`) تجمع بين HTTP Handlers (`*_http.go`)، ومنطق التطبيق (`Service`)، وتعريفات منافذ التخزين وDTOs (`UFISAdminStore`, `EventStore`). وتستوردها حزم البنية التحتية `internal/persistence/postgres/admin` و`internal/persistence/postgres/ufis`.
- **الأدلة:**
  - مخرجات `go list`: `internal/persistence/postgres/ufis -> internal/admin` و`internal/persistence/postgres/admin -> internal/admin`.
  - `internal/admin/handler.go` و`internal/admin/service.go` و`internal/admin/ufis.go`.
- **الأدلة المضادة المدروسة:** داخل `internal/admin` تم فصل `Service` عن `Handler` في ملفات مختلفة دون دورات استيراد، لكن على مستوى حزم Go تبقى التبعية عكسية من `persistence` نحو حزمة تحتوي على `net/http`.
- **التوصية:** نقل واجهات المنافذ والنماذج الإدارية (`EventStore`, `UFISAdminStore`, `ConnectorAdminStore`) إلى حزمة عقود/منافذ مستقلة أو فرعية (مثل `internal/admin/port` أو `internal/admin/app`) خالية من `net/http`، بحيث تعتمد عليها كل من `internal/admin` (كطبقة نقل) و`internal/persistence/postgres/*`.
- **معايير القبول والتحقق:** عدم استيراد أي حزمة تحت `internal/persistence/postgres/*` لحزمة تحتوي على `net/http`، والتحقق من ذلك عبر قاعدة في `tests/contract/architecture_boundaries_test.go`.

---

### ARCH-003 — ازدواجية خطوط المعالجة في `internal/orchestration` واستدعاء `GetStatus` المزدوج في مسار UFIS

- **تصنيف الدليل:** Confirmed finding
- **الخطورة (Severity):** High
- **الثقة (Confidence):** High — مؤكد بقراءة الشيفرة في `processor.go` و`ufis_posting.go`.
- **حالة دورة الحياة:** Open
- **الاحتمالية (Likelihood, 1–5):** `4` — أفق 12 شهراً: مسار UFIS مفعّل لأنواع الأحداث القطاعية الستة ويُستدعى في كل حدث جديد.
- **الأثر (Impact, 1–5):** `4` — مضاعفة زمن الاستجابة ونداءات المحرك لكل عملية ترحيل UFIS جديدة، إضافة إلى تعقيد صيانة مسارين متوازيين (`Ce=11`).
- **مؤشر الخطر (Risk Index):** `16` (High)
- **جهد المعالجة:** M (Medium)
- **حالة التحقق:** Static evidence only
- **المكونات المتأثرة:** `internal/orchestration/processor.go`, `internal/orchestration/ufis_processor.go`, `internal/orchestration/ufis_posting.go`
- **الحالة المرصودة:**
  1. تحتفظ `internal/orchestration` بمسارين كاملين (`Processor` للـ P2 و`UFISProcessor` للـ P6 بـ 15 معاملاً في `NewUFISProcessor`).
  2. في `ufis_posting.go:16-41`، عندما يكون العضو في حالة `PENDING`، يتم تحويله إلى `SUBMITTED` (السطر 21)، ثم يُحدَّث المتغير المحلي `member.Status = "SUBMITTED"` (السطر 24)، فيدخل مباشرة في الشرط التالي `if member.Status == "SUBMITTED" || ...` (السطر 26) ويستدعي `p.engine.GetStatus(...)` قبل `p.engine.Submit(...)` حتى للطلبات الجديدة كلياً.
- **الأدلة:** `internal/orchestration/ufis_posting.go:15-61` و`internal/orchestration/processor.go:187-248`.
- **الأدلة المضادة المدروسة:** استدعاء `GetStatus` ضروري عند الاستئناف (`Crash Recovery`) إذا كان العضو محفوظاً مسبقاً بحالة `SUBMITTED` أو `RECONCILIATION_REQUIRED`؛ لكن تطبيقه على عضو انتقل للتو من `PENDING` غير ضروري.
- **التوصية:** تتبع ما إذا كان العضو قد تحول للتو من `PENDING` (`wasPending := member.Status == "PENDING"`) لتخطي `GetStatus` في الإرسال الأول والاتجاه مباشرة إلى `Submit`، ووضع خطة لإيقاف مسار P2 القديم أو توحيده خلف واجهة `UFISProcessor`.
- **معايير القبول والتحقق:** تقليل استدعاءات `GetStatus` إلى `0` في المسار الطبيعي (`PENDING -> POSTED`) مع الإبقاء عليها في مسار الاستئناف (`SUBMITTED -> GetStatus`).

---

### ARCH-004 — غياب `fencing_token` الرقمي في جدول `outbox_messages`

- **تصنيف الدليل:** Confirmed finding
- **الخطورة (Severity):** Medium
- **الثقة (Confidence):** High
- **حالة دورة الحياة:** Open
- **الاحتمالية (Likelihood, 1–5):** `2` — يتطلب انتهاء مدة الـ lease وإعادة سحب الرسالة من عامل يحمل نفس `workerID`.
- **الأثر (Impact, 1–5):** `4` — احتمال تضارب تحديث حالة التسليم أو إعادة المحاولة بين نسختين متزامنتين.
- **مؤشر الخطر (Risk Index):** `8` (Moderate)
- **جهد المعالجة:** S (Small)
- **حالة التحقق:** Static evidence only
- **المكونات المتأثرة:** `migrations/000014_outbox_fencing_and_terminal_status.up.sql`, `internal/persistence/postgres/ingestion/outbox_store.go`
- **الحالة المرصودة:** تستخدم `OutboxStore.MarkDelivered` و`MarkRetry` مقارنة `lease_owner=$3` (وهو اسم `workerID`) بدلاً من `fencing_token` متزايد رقمياً كما هو مطبق في `inbox_events`، رغم أن اسم الهجرة `000014` يشير إلى `outbox_fencing`.
- **الأدلة:** `migrations/000014_outbox_fencing_and_terminal_status.up.sql:1-15` و`internal/persistence/postgres/ingestion/outbox_store.go:66-70`.
- **التوصية:** إضافة عمود `fencing_token BIGINT NOT NULL DEFAULT 0` إلى `outbox_messages` وزيادته عند كل `ClaimNext` والتحقق منه في `MarkDelivered` و`MarkRetry`.
- **معايير القبول والتحقق:** فشل `MarkDelivered` إذا تم سحب الرسالة لاحقاً برمز `fencing_token` أعلى حتى لو تطابق `workerID`.

---

### ARCH-005 — استمرار استنتاج الآثار الجانبية في طبقة التخزين (`LifecycleStore.Transition`)

- **تصنيف الدليل:** Confirmed finding
- **الخطورة (Severity):** Medium
- **الثقة (Confidence):** High
- **حالة دورة الحياة:** Open
- **الاحتمالية (Likelihood, 1–5):** `3` — يظهر عند تعديل آلة الحالات أو إضافة انتقالات جديدة.
- **الأثر (Impact, 1–5):** `3` — تسرب منطق الأعمال/التنسيق إلى طبقة SQL.
- **مؤشر الخطر (Risk Index):** `9` (Moderate)
- **جهد المعالجة:** XS
- **المكونات المتأثرة:** `internal/persistence/postgres/ingestion/lifecycle_store.go:146-155`, `internal/orchestration/processor.go:70-74`
- **الحالة المرصودة:** رغم وجود علامات صريحة (`RecordAttempt`, `RecordDeadLetter`, `EnqueueOutboxNotify`) في `EventTransition`، لا تزال `LifecycleStore.Transition` تتحقق من `|| transition.To == contracts.StatusSubmitted || transition.From == contracts.StatusSubmitted || transition.EngineResult != nil`.
- **التوصية:** إلغاء الشروط الضمنية من `LifecycleStore.Transition` والاعتماد فقط على الأعلام الصريحة، مع التأكد من ضبطها في جميع مستدعي `Transition`.
- **معايير القبول والتحقق:** تمرير جميع اختبارات `lifecycle_store` و`orchestration` بعد إزالة الشروط الضمنية.

---

### ARCH-006 — محدودية محدد المعدل المحلي (`RateLimiter`) وتشتت قراءة متغيرات البيئة

- **تصنيف الدليل:** Confirmed finding
- **الخطورة (Severity):** Medium
- **الثقة (Confidence):** High
- **حالة دورة الحياة:** Open
- **الاحتمالية (Likelihood, 1–5):** `3` — عند التوسع الأفقي لـ `cmd/api` أو إضافة متغيرات تشغيلية جديدة.
- **الأثر (Impact, 1–5):** `2` — حماية غير موزعة عند غياب Ingress، أو صعوبة تتبع الإعدادات.
- **مؤشر الخطر (Risk Index):** `6` (Moderate)
- **جهد المعالجة:** S
- **المكونات المتأثرة:** `internal/server/rate_limit.go:134-146`, `cmd/worker/bootstrap.go:88`, `internal/config/config.go`
- **الحالة المرصودة:** (1) عند بلوغ `maxBuckets` (`10,000`) في `RateLimiter`، يتم البحث خطياً عن أقدم مفتاح تحت القفل `l.mu.Lock()`. (2) قراءة `os.Getenv("WORKER_ACTOR_ID")` في `cmd/worker/bootstrap.go:88` خارج `config.Load`.
- **التوصية:** نقل `WORKER_ACTOR_ID` إلى `internal/config/config.go` مع قيمة افتراضية والتحقق منه، والإبقاء على `RateLimiter` كحماية محلية مع تحسين الإخلاء أو توثيق الاعتماد الإلزامي على Ingress.
- **معايير القبول والتحقق:** خلو `cmd/` من استدعاءات `os.Getenv` المباشرة.

---

### ARCH-007 — كلفة استعلام فحص القافلة (`Convoy Ordering`) عند نمو `inbox_events`

- **تصنيف الدليل:** Risk hypothesis
- **الخطورة (Severity):** Low
- **الثقة (Confidence):** Medium — يعتمد الأثر الفعلي على حجم الجدول وتوزيع `ordering_key` في الإنتاج.
- **حالة دورة الحياة:** Open
- **الاحتمالية (Likelihood, 1–5):** `2` — **الأثر (Impact, 1–5):** `3` — **مؤشر الخطر:** `6` (Moderate triage, Low architectural severity لأن المعالجة تتطلب تحقق أداء أولاً).
- **المكونات المتأثرة:** `internal/persistence/postgres/ingestion/lifecycle_store.go:53-61`
- **الحالة المرصودة:** ينفذ `ClaimNext` استعلاماً مترابطاً `NOT EXISTS` على `inbox_events` للتحقق من عدم وجود أحداث أقدم غير مكتملة لنفس `ordering_key`.
- **التوصية:** مراقبة خطة التنفيذ (`EXPLAIN ANALYZE`) على بيانات بحجم إنتاجي والتأكد من وجود فهرس يغطي `(ordering_key, received_at, event_id)` للأحداث غير النهائية.

---

### ARCH-008 — انحراف زمني طفيف بين لقطة الحالة الموثقة (`CURRENT_PROJECT_STATUS.md`) وآخر مراجعة

- **تصنيف الدليل:** Informational
- **الخطورة (Severity):** Informational
- **الثقة (Confidence):** High
- **الحالة المرصودة:** يشير `CURRENT_PROJECT_STATUS.md:9` إلى `HEAD eccfaf0` بينما رأس المستودع الفعلي هو `ad1eabf` مع تعديل مفتوح في `docs/analysis/proposals/console-architecture-proposal-ar.md`.

---

## 8. تحليل حدود المسؤوليات (Responsibility Boundary Analysis)

- **الحدود الناجحة:** فصل `internal/contracts` (العقود والـ FSM)، و`internal/engine/gateway` (ترجمة أوامر المحرك)، و`internal/connectors` (التحقق والسحب من الموصلات).
- **الانتهاكات المرصودة:**
  - `internal/admin` (`ARCH-002`) يتحمل مسؤوليات النقل والتطبيق وتعريف منافذ التخزين في حزمة واحدة.
  - `cmd/worker` يجمع بين معالجة الأحداث الخلفية واستضافة نقطة HTTP متزامنة يعتمد عليها إقلاع وجاهزية `cmd/admin` (`ARCH-001`).
  - `LifecycleStore` (`ARCH-005`) لا يزال يستنتج الآثار الجانبية من حالات دورة الحياة.

## 9. تحليل الترابط والتماسك (Coupling and Cohesion Analysis)

- **الترابط العالي (`High Fan-out`):** `internal/orchestration` (`Ce=11`) و`internal/admin` (`Ce=8`) و`internal/persistence/postgres/orchestration` (`Ce=7`) هي أعلى الحزم ارتباطاً.
- **التماسك:** حزم مثل `internal/netguard`, `internal/tracecontext`, `internal/identity`, و`internal/contracts` ذات تماسك عالٍ وسبب تغيير واحد. في المقابل، تفتقد `internal/admin` إلى التماسك على مستوى الحزمة لجمعها بين 3 مجالات فرعية (Events/Replay، Connectors، UFIS Admin) وطبقة HTTP.

## 10. تحليل الاعتماديات والطبقات (Dependency and Layering Analysis)

- اتجاه الاعتماديات العام سليم (`cmd/* -> internal/* -> internal/contracts` و`internal/engine/port`) دون أي دورات استيراد (`0 cycles`).
- الاستثناء الطبقي الرئيسي هو استيراد حزم `internal/persistence/postgres/admin` و`ufis` لحزمة `internal/admin` (`ARCH-002`).

## 11. تحليل حدود المجال والبيانات والتكامل (Domain, Data, and Integration Boundaries)

- **ملكية البيانات:** قاعدة بيانات التكامل منفصلة بوضوح عن قاعدة بيانات المحرك، و`cmd/admin` لا يملك بيانات اعتماد قاعدة المحرك.
- **التكامل مع المحرك:** يتم عبر `internal/engine/port` و`internal/engine/gateway`، مع وجود نقطة ضعف في الأداء داخل `ufis_posting.go` (`ARCH-003`) بسبب استدعاء `GetStatus` قبل `Submit` حتى للأعضاء الجدد.
- **المطابقة (`Reconciliation`):** معزولة في `internal/reconciliation` وتعمل على السجلات المحلية والمقارنات المزودة دون اختراق قاعدة المحرك.

## 12. دورة الحياة التشغيلية والمعمارية (Runtime Lifecycle and Operational Architecture)

- دورة حياة HTTP في `internal/server/lifecycle.go` محكمة (تغطي مهلات Slowloris، `DrainDelay`، إغلاق عكسي للموارد).
- فشل ربط `WORKER_HEALTH_ADDR` في `cmd/worker/main.go:99-103` يُعامل كتحذير صامت مما يعطل `/metrics` و`/internal/v1/engine/events/status` دون تنبيه عملية الإقلاع (`ARCH-001`).

## 13. الموثوقية والأمان والتنفيذ الآمن (Reliability, Security, and Safe-Execution)

- **إخفاء البيانات الحساسة (Sensitive evidence sanitized):** Yes — لم تُطبع أي أسرار أو سلاسل اتصال حقيقية.
- **الأوامر المنفذة فعلياً:**
  - `git rev-parse --short HEAD && git status -s` — 2026-12-08 — نجاح (`ad1eabf`).
  - `go list -f ... ./cmd/... ./internal/... ./tests/...` — 2026-12-08 — نجاح (حصر 39 حزمة).
  - `go vet ./...` — 2026-12-08 — نجاح (خروج 0).
  - `go test -count=1 ./tests/contract` — 2026-12-08 — نجاح (`0.013s`).
- **الفحوص غير المنفذة:** اختبارات PostgreSQL الحية (`tests/integration`, `tests/e2e`, `internal/persistence/postgres`) — `Not run` لعدم توفر خادم PostgreSQL وDSNs في بيئة التدقيق الساكنة.
- **عدم تنفيذ آثار جانبية غير مصرح بها:** Yes.

## 14. قابلية الاختبار واللياقة المعمارية (Testability and Architecture Fitness)

- **نقطة قوة بارزة:** وجود `tests/contract/architecture_boundaries_test.go` الذي يفحص قواعد الاستيراد آلياً (مثل حظر استيراد `accountant_engine` خارج `gateway`، وحظر استيراد `cmd/admin -> gateway`).
- **فجوة اللياقة:** لا توجد قاعدة في `architecture_boundaries_test.go` تمنع `internal/persistence/postgres/*` من استيراد حزم النقل (`internal/admin`)، ولا تمنع `cmd/*` من قراءة `os.Getenv` مباشرة خارج `internal/config`.

## 15. الانجراف بين التوثيق والكود (Documentation-to-Code Drift)

- **تطابق عالٍ** في وصف العزل، والمنافذ، والهجرات (`000001..000016`)، وإعدادات K8s.
- **انحرافات مرصودة:**
  1. تعليق `ARCH-002` في `processor.go:70` يذكر أن التخزين يجب أن يعتمد على الأعلام الصريحة بدلاً من استنتاجها من `To`، لكن `lifecycle_store.go:146-155` لم يكتمل تنظيفه (`ARCH-005`).
  2. اسم الهجرة `000014_outbox_fencing_and_terminal_status.up.sql` يوحي بوجود `fencing` لـ `outbox_messages` بينما تحتوي الهجرة على قيد `DEAD_LETTER` فقط (`ARCH-004`).
  3. اختلاف طفيف في رقم المراجعة المرجعي (`eccfaf0` في `CURRENT_PROJECT_STATUS.md` مقابل `ad1eabf` الحالي، `ARCH-008`).

## 16. خارطة طريق المعالجة ذات الأولوية (Prioritized Remediation Roadmap)

| الأولوية | معرف النتيجة | الإجراء الموصى به | الاعتماديات | الجهد | المالك | معيار التحقق |
| --- | --- | --- | --- | --- | --- | --- |
| **P1 (عاجل)** | `ARCH-001` | فصل جاهزية وإقلاع `cmd/admin` عن `worker /readyz` وحصر فحص `worker` في مسار `Replay` | لا يوجد | S | — | اختبار تكامل يثبت عمل `admin /readyz` عند توقف `worker` |
| **P1 (عاجل)** | `ARCH-003` | تخطي `GetStatus` الأولي عند انتقال العضو للتو من `PENDING` في `ufis_posting.go` | لا يوجد | S | — | اختبار وحدة يثبت استدعاء `Submit` مباشرة للمرة الأولى |
| **P2 (مهم)** | `ARCH-002` | استخراج عقود ومنافذ `admin` إلى `internal/admin/port` خالٍ من `net/http` وإضافة قاعدة في `architecture_boundaries_test.go` | لا يوجد | M | — | نجاح `go test ./tests/contract` مع حظر استيراد `persistence -> internal/admin` |
| **P2 (مهم)** | `ARCH-004` | إضافة `fencing_token` رقمي لجدول `outbox_messages` وتحديث `OutboxStore` | هجرة SQL `000017` | S | — | اختبار تكامل يرفض `MarkDelivered` برمز قديم |
| **P3 (تحسيني)** | `ARCH-005`, `ARCH-006` | إزالة الاستنتاج الضمني في `LifecycleStore.Transition` ونقل `WORKER_ACTOR_ID` إلى `internal/config` | لا يوجد | XS | — | نجاح `go test ./...` وخلو `cmd/` من `os.Getenv` |
| **P3 (تحسيني)** | `ARCH-007`, `ARCH-008` | فحص `EXPLAIN ANALYZE` لاستعلام القافلة وتحديث لقطة `CURRENT_PROJECT_STATUS.md` | بيئة PostgreSQL | XS | — | تقرير `EXPLAIN` يثبت استخدام Index Scan |

## 17. مخاطر التغيير والترحيل (Change and Migration Risks)

- تعديل `LifecycleStore.Transition` (`ARCH-005`) قد يكشف أي مستدعٍ نسي ضبط `RecordAttempt`؛ يجب تدقيق جميع مواضع الاستدعاء قبل إزالة الشرط الضمني.
- إضافة `fencing_token` إلى `outbox_messages` (`ARCH-004`) يتطلب هجرة متوافقة مع الترقية المتدرجة (`DEFAULT 0`).
- إعادة هيكلة `internal/admin` (`ARCH-002`) تمس 3 حزم (`admin`, `persistence/admin`, `persistence/ufis`) ولكنها داخلية بالكامل ولا تغير عقود OpenAPI الخارجية.

## 18. المجهولات والتحقق المطلوب (Unknowns and Required Validation)

1. أداء استعلام `ClaimNext` (`ARCH-007`) على جدول `inbox_events` بملايين الصفوف وتوزيعات `ordering_key` غير المتوازنة (`Not validated` لغياب بيانات الإنتاج وPostgreSQL في هذه الجلسة).
2. السلوك الداخلي لمستودع `../accountant_engine` تحت ضغط التزامن في بيئة الإنتاج (`Out of scope`).

## 19. الحكم المعماري النهائي (Final Architecture Verdict)

- **ما هو سليم ومثبت:** عزل المحرك المحاسبي (`ACL` في `internal/engine/gateway`)، نواة العقود الصفرية التبعيات (`internal/contracts`)، الانضباط الأمني (`netguard`, `AES-GCM`, `SoD`)، ووجود اختبارات حدود معمارية آلية.
- **ما هو هش:** الاعتماد التشغيلي الكامل لجاهزية `cmd/admin` على `cmd/worker` (`ARCH-001`)، وتمركز `internal/admin` كطبقة نقل ومنافذ معاً (`ARCH-002`)، وازدواجية وتكلفة النداء المزدوج في مسار `UFIS` (`ARCH-003`).
- **ما يحدّ من الثقة الكاملة:** غياب التحقق الحي على PostgreSQL 16 في هذه الجلسة وغياب بيانات الأداء الإنتاجية لاستعلام القافلة.
- **ما يجب معالجته أولاً:** فك الارتباط التشغيلي في جاهزية `cmd/admin` (`ARCH-001`)، وإزالة النداء المزدوج `GetStatus` في `ufis_posting.go` (`ARCH-003`)، ثم فصل منافذ `internal/admin` (`ARCH-002`).
- **المقايضات المقبولة أو التي تتطلب قراراً:** قبول `RateLimiter` المحلي في الذاكرة كـ backstop فقط بشرط إلزامية سياسة Ingress الموزعة في الإنتاج، وحسم الجدول الزمني لإيقاف مسار `P2` القديم لصالح `UFIS`.

## 20. إغلاق مراجعة المعالجة المعمارية v2

- نُفذت معالجة P3-01 لتوحيد Submit/status lookup وإضافة خطة إيقاف تدريجي لمسار P2.
- نُفذت قاعدة اللياقة لمنع `os.Getenv` و`os.LookupEnv` في إنتاج `cmd/*`.
- فحص `ARCH-007` مسجل صراحةً كـ `NOT_RUN` لأن بيئة الجلسة لا توفر PostgreSQL بمتغيرات DSN؛ لا توجد ادعاءات بخطة Index Scan ولا إضافة فهرس غير مثبت.
- نُفذت نتيجة `ARCH-008` بتحديث لقطة الحالة المرجعية وتسجيل migration `000017`.
- الأدلة المعتمدة: [ARD-P3-remediation-v2-01.md](../../ard/ARD-P3-remediation-v2-01.md) و[ARD-P3-remediation-v2-02.md](../../ard/ARD-P3-remediation-v2-02.md).
