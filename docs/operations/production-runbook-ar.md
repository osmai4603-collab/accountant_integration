# دليل التشغيل والاسترداد الإنتاجي (`Production Runbook`)

- **الحالة:** نشط
- **المالك:** Operations/SRE Owner
- **آخر مراجعة:** 2026-12-05
- **المصدر المعتمد (Canonical Source):** ./production-runbook-ar.md
- **النطاق:** دليل تشغيل واسترداد وإجراءات الإنتاج.

- **النظام:** `accountant_integration`
- **المرجع التنظيمي:** [CURRENT_PROJECT_STATUS.md](../../CURRENT_PROJECT_STATUS.md)
- **قوالب النشر:** [README.md](../../deploy/k8s/README.md) | [docker-compose.prod.yml](../../deploy/compose/docker-compose.prod.yml)
- **المراقبة والتنبيهات:** [alerts.yaml](../../deploy/monitoring/alerts.yaml) | [dashboard.json](../../deploy/monitoring/dashboard.json) | [README.md](../../deploy/monitoring/README.md)

---

## 1. معمارية التشغيل وفصل المستويات

يتكوّن النظام من ثلاث خدمات مستقلة تعمل جميعها بالمستخدم غير المميز `65532` (مستخرجة عبر [Dockerfile](../../Dockerfile)):

| المستوى | الخدمة | الوظيفة | المنافذ ونقاط الفحص |
| --- | --- | --- | --- |
| `Data Plane` | `api` | استقبال الأحداث الواردة (`/v1/inbound/...`) واستعلام الحالة | `HTTP_ADDR` (`:8080`): `/startupz`، `/readyz`، `/livez` (مقاييس HTTP/429 عبر Ingress) |
| `Worker Plane` | `worker` | معالجة `inbox_events`، تصريف `Outbox`، جدولة `REST_PULL`، والمصالحة | `WORKER_HEALTH_ADDR` (`:8081`): `/startupz`، `/readyz`، `/livez`، `/metrics` |
| `Control Plane` | `admin` | واجهة الإدارة (`/admin/v1/...`): الأحداث، `Replay`، الموصلات، `UFIS`، المصالحة | `HTTP_ADDR` (`:8080`): `/startupz`، `/readyz`، `/livez` (معزولة عن Ingress العام) |

> **ضبط الحافة (`Edge Rate Limiting`):** يجب وضع بوابة API / Ingress أمام النسخ المتعددة من `api` لتحديد المعدل الموزع (انظر [ingress.yaml](../../deploy/k8s/ingress.yaml)) مع ضبط `HTTP_TRUSTED_PROXY_CIDRS` بدقة لعناوين البروكسي الموثوقة فقط، وإبقاء خدمة `admin` معزولة عن الإنترنت العام.

---

## 2. إجراءات التشغيل اليومي (`Daily Operations`)

### 2.1 فحص صحة الخدمات اليومي

1. التحقق من استجابة `/readyz` و`/livez` على كل خدمة (`200 OK`):
   - `api`: منفذ `8080`
   - `admin`: منفذ `8080`
   - `worker`: منفذ `WORKER_HEALTH_ADDR` (`8081`)
2. مراجعة لوحة المراقبة [dashboard.json](../../deploy/monitoring/dashboard.json) والتأكد من:
   - استقرار `accountant_integration_inbox_depth` و`accountant_integration_outbox_depth`.
   - بقاء `accountant_integration_dead_letter_depth` عند `0`.
   - بقاء `accountant_integration_circuit_breaker_state{state="open"}` عند `0`.
   - بقاء نسبة استهلاك ميزانية الإعادة (`retry_budget_used / retry_budget_limit`) أقل من `80%`.
3. مراجعة التنبيهات النشطة في Prometheus وفق [alerts.yaml](../../deploy/monitoring/alerts.yaml).

### 2.2 متغيرات البيئة الحرجة عند التشغيل الإنتاجي

تُحمّل الإعدادات عبر [config.go](../../internal/config/config.go) مع فصل الأسرار (`Secret`) عن الإعدادات غير الحساسة (`ConfigMap`) كما في [configmap.yaml](../../deploy/k8s/configmap.yaml) و[secret.example.yaml](../../deploy/k8s/secret.example.yaml):

- **أسرار إلزامية:** `INTEGRATION_DB_DSN`، `ENGINE_DB_DSN` (لـ`worker` فقط)، `ENGINE_STATUS_AUTH_TOKEN` (سري مشترك بين `worker` و`admin`)، `ADMIN_TOKEN_HMAC_SECRET`، `OUTBOX_HMAC_SECRET`، `CONNECTOR_TOKEN_ENCRYPTION_KEY`، إضافة إلى متغيرات أسرار الموصلات `CONNECTOR_SECRET_REF_*` عند تفعيل موصلات Webhook أو OAuth/REST Pull (تُدار في Kubernetes عبر `accountant-integration-connector-secrets`).
- **فصل قاعدة المحرك حسب مستوى التشغيل:** يُخصص `ENGINE_DB_DSN` لدور/سرّ `worker` الذي يحتاج قراءة وكتابة حالة المحرك وتطبيق الهجرات عند التشغيل المصرح به. لا يتلقى `cmd/admin` أي DSN لقاعدة المحرك؛ بل يستخدم `ENGINE_STATUS_BASE_URL` و`ENGINE_STATUS_AUTH_TOKEN` لقراءة الحالة عبر نقطة `cmd/worker` الداخلية `GET /internal/v1/engine/events/status`.
- **ترحيل قاعدة البيانات:** تُطبّق هجرات التكامل (`000001`–`000016`) عبر `make migrate-up` (أو `cmd/migrate up`) الذي يتتبع الإصدارات في `schema_migrations` ويمنع التنفيذ المتوازي.
- **إعدادات الشبكة والمهل:** `APP_ENV=production`، `SHUTDOWN_GRACE_PERIOD`، `DRAIN_DELAY`، `HTTP_READ_TIMEOUT`، `HTTP_READ_HEADER_TIMEOUT`، `HTTP_WRITE_TIMEOUT`، `HTTP_IDLE_TIMEOUT`.
- **إعدادات الحماية والموثوقية:** `HTTP_RATE_LIMIT_RPS`، `HTTP_RATE_LIMIT_BURST`، `HTTP_TRUSTED_PROXY_CIDRS`، `OUTBOX_ALLOWED_HOSTS`، `RETRY_BUDGET_LIMIT`، `RETRY_BUDGET_WINDOW`، `CIRCUIT_BREAKER_THRESHOLD`، `CIRCUIT_BREAKER_COOLDOWN`.

---

### 2.3 عزل `cmd/admin` عن قاعدة بيانات المحرك

لا يملك `cmd/admin` أي اتصال مباشر بقاعدة `accountant_engine`. تُنفَّذ قراءة حالة Idempotency المطلوبة لـ`Check-Before-Replay` عبر نقطة داخلية في `cmd/worker`:

- المسار: `GET /internal/v1/engine/events/status` على `WORKER_HEALTH_ADDR` (منفذ `:8081` افتراضياً).
- الحماية: ترويسة `Authorization: Bearer <ENGINE_STATUS_AUTH_TOKEN>`، ويجب أن يكون الرمز عشوائياً بطول 32 بايت على الأقل.
- الشبكة: أبقِ منفذ العامل غير عام، واسمح فقط لـ`cmd/admin` ومساحة أسماء المراقبة بالوصول إليه عبر `NetworkPolicy` ([networkpolicy.yaml](../../deploy/k8s/networkpolicy.yaml)).
- التدوير: دوّر الرمز دورياً وحدّث السر المشترك في `worker` و`admin` معاً؛ غياب الرمز يعطّل نقطة الحالة ويفشل بدء `cmd/admin`.

تحقق من أن حاوية `admin` لا تتلقى أي DSN لقاعدة بيانات المحرك ولا أي بيانات اعتماد مباشرة لها.

---

## 3. التعامل مع `DLQ` وإعادة التشغيل (`Replay`) والاختناقات

### 3.1 تراكم قائمة الرسائل الميتة (`DLQ`)

عند تفعيل تنبيه `AccountantIntegrationDeadLetterQueueNonEmpty` أو `AccountantIntegrationDeadLetterQueueGrowing` (`accountant_integration_dead_letter_depth > 0`):

1. استعرض الأحداث الفاشلة عبر واجهة الإدارة باستخدام ترقيم المؤشر الموقّع (`cursor`):
   - `GET /admin/v1/events?company_id=<COMPANY_ID>&limit=50`
   - للانتقال للصفحة التالية استخدم `next_cursor` المعاد من الاستجابة.
2. افحص سبب الفشل (`TERMINAL_FAILED` أو `ENGINE_REJECTED` أو `PARTIALLY_POSTED`) في سجلات `worker` أو جدول `dead_letter_events`:
   - إذا كان السبب خطأ بيانات أو قاعدة `UFIS` ناقصة: صحح القاعدة أو التعيين عبر `/admin/v1/ufis/...` أولاً.
   - إذا كان السبب عطل عارض في `accountant_engine` أو تجاوز ميزانية الإعادة: تأكد من تعافي `accountant_engine` وإغلاق قاطع الدائرة (`circuit_breaker_state{state="closed"} == 1`) قبل إعادة التشغيل.
3. أعد تشغيل الحدث بعد توثيق السبب:
   - `POST /admin/v1/events/<EVENT_ID>/replay?company_id=<COMPANY_ID>`
   - جسم الطلب: `{"reason": "<سبب_المراجعة_والتحقق>"}`

### 3.2 تأخر أو تراكم `Outbox` و`RETRY_WAIT`

عند تفعيل تنبيهات `Outbox` (`AccountantIntegrationOutboxBacklogHigh` أو `AccountantIntegrationOutboxRetryWaitAccumulating`):

1. تحقق من صلاحية المضيفين المسموح بهم في `OUTBOX_ALLOWED_HOSTS` واتصال الشبكة بالوجهات الخارجية.
2. تحقق من حالة قواطع الدائرة عبر مقياس `accountant_integration_circuit_breaker_state`:
   - إذا كان القاطع في حالة `open`، فسيعود تلقائياً إلى `half_open` بعد انقضاء `CIRCUIT_BREAKER_COOLDOWN`، ثم إلى `closed` عند نجاح المحاولات.
3. تحقق من عدم استنزاف `RETRY_BUDGET_LIMIT` خلال `RETRY_BUDGET_WINDOW`.
4. عند الحاجة لتسريع تصريف `Outbox` دون مضاعفة التكرار، يمكن زيادة نسخ `worker` (يعتمد `Outbox` على `FOR UPDATE SKIP LOCKED` وعقود الإيجار).

### 3.3 المصالحة المحاسبية (`Reconciliation`)

عند تفعيل تنبيه `AccountantIntegrationReconciliationOpenItems` أو `AccountantIntegrationReconciliationRunFailed`:

1. تشغيل جولة مصالحة يدوية عند الحاجة:
   - `POST /admin/v1/reconciliation/runs`
2. مراجعة الفروقات المفتوحة وإغلاقها مع إرفاق المرجع الدليلي:
   - `POST /admin/v1/reconciliation/items/<ITEM_ID>/resolve?company_id=<COMPANY_ID>`
   - جسم الطلب: `{"reason": "<سبب_التسوية>", "evidence_reference": "<مرجع_الدليل>"}`

---

## 4. تدوير الأسرار والمفاتيح (`Secret Rotation`)

يجب تنفيذ تدوير الأسرار دورياً أو فور الاشتباه بتسرب أي مفتاح:

1. **`ADMIN_TOKEN_HMAC_SECRET`** (توقيع رموز الإدارة ومؤشرات `cursor` الموقّعة بـ `HMAC-SHA256`):
   - حدّث السر في نظام إدارة الأسرار (`Kubernetes Secret` أو مدير الأسرار السحابي).
   - أعد نشر `admin` بتدوير تدريجي (`Rolling Restart`).
   - ملاحظة: تدوير هذا المفتاح يُبطل رموز الإدارة ومؤشرات الترقيم (`cursor`) النشطة الصادرة قبل التدوير، وعلى العملاء إعادة المصادقة/إعادة طلب الصفحة الأولى.
2. **`OUTBOX_HMAC_SECRET`** (توقيع رسائل `Outbox` الصادرة):
   - نسّق نافذة التدوير مع الأنظمة المستقبلة للـ Webhook قبل استبدال السر وإعادة تشغيل `worker`.
3. **`CONNECTOR_TOKEN_ENCRYPTION_KEY`** (تشفير رموز اعتماد الموصلات في قاعدة البيانات):
   - احتفظ بنسخة مشفرة آمنة من المفتاح السابق أثناء الترحيل، وأعد تشفير رموز الموصلات النشطة قبل إزالة المفتاح القديم.
4. **أسرار الموصلات الفردية (`Webhook` / `REST_PULL`)**:
   - استخدم نقطة التدوير المخصصة:
     - `POST /admin/v1/connectors/systems/<SYSTEM_ID>/rotate-secret?company_id=<COMPANY_ID>`
   - للتحقق من سلامة الموصل بعد التدوير:
     - `POST /admin/v1/connectors/systems/<SYSTEM_ID>/check?company_id=<COMPANY_ID>`

---

## 5. النسخ الاحتياطي والاسترداد (`Backup & Recovery`)

### 5.1 النسخ الاحتياطي لقواعد البيانات

- **النطاق الإلزامي:** أخذ نسخ احتياطية آلية يومية مع تفعيل `WAL Archiving` (`PITR`) لكل من:
  - قاعدة بيانات التكامل (`INTEGRATION_DB_DSN`)
  - قاعدة بيانات المحرك (`ENGINE_DB_DSN`) الخاصة بـ`worker` فقط
- **التحقق الدوري:** اختبار استعادة النسخة الاحتياطية أسبوعياً على بيئة معزولة والتحقق من سلامة الجداول الحرجة (`inbox_events`، `outbox_events`، `dead_letter_events`، `audit_logs`، `connector_systems`).

### 5.2 تطبيق الهجرات والتراجع عنها (`Migration Rollback`)

توجد أزواج الهجرات (`*.up.sql` و`*.down.sql`) من `000001` حتى `000016` داخل مجلد `migrations/` (انظر آخر هجرات مثل [000016_engine_submission_failure_details.up.sql](../../migrations/000016_engine_submission_failure_details.up.sql)).

- **تطبيق الهجرات للأمام** (أمر من جذر المستودع):

  ```bash
  INTEGRATION_DB_DSN="<DSN>" make migrate-up
  ```

- **التراجع عن هجرة محددة** (أمر من جذر المستودع بعد أخذ نسخة احتياطية وإيقاف الكتابة على الجدول المعني):

  ```bash
  psql "$INTEGRATION_DB_DSN" -v ON_ERROR_STOP=1 -f migrations/<MIGRATION_NAME>.down.sql
  ```

- **بعد التراجع:** أعد التحقق من خطط الاستعلام وفهارس الجداول، ثم أعد تشغيل `api` و`worker` و`admin` وتحقق من `/readyz`.

---

## 6. ملكية التشغيل والتصعيد (`Operational Ownership`)

| الدور | المسؤوليات والمسؤول المباشر | قناة التصعيد |
| --- | --- | --- |
| `SRE / Platform Operations` | مراقبة [alerts.yaml](../../deploy/monitoring/alerts.yaml)، فحص `/readyz` و`/metrics`، إدارة البنية التحتية والنسخ الاحتياطي وتدوير الأسرار (المسؤول: فريق SRE الرئيسي) | Slack `#sre-oncall` / PagerDuty Level 1 |
| `Integration / Backend On-Call` | تشخيص `DLQ`، إعادة تشغيل الأحداث (`Replay`)، معالجة أعطال الموصلات و`accountant_engine` (المسؤول: مهندس التكامل النوبائي) | Slack `#integration-backend` / PagerDuty Level 2 |
| `Accounting / Operations Lead` | مراجعة واعتماد تسوية فروقات المصالحة (`/admin/v1/reconciliation/...`) وتغييرات قواعد `UFIS` (المسؤول: قائد فريق الماليّات والعمليات) | Slack `#finance-ops` |
| `Security Reviewer` | تدقيق `audit_logs`، مراجعة صلاحيات الإدارة، والتحقق من سياسات `HTTP_TRUSTED_PROXY_CIDRS` و`OUTBOX_ALLOWED_HOSTS` (المسؤول: ضابط أمن المعلومات) | Slack `#secops` |
