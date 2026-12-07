# accountant-integration

طبقة تكامل مستقلة بلغة Go تربط الأنظمة القطاعية (POS / ERP / التصنيع / الزراعة / الخدمات) بالمحرك المحاسبي `accountant_engine` عبر واجهاته العامة المنشورة فقط (`pkg/sdk`, `pkg/api/v1`, `pkg/spi/*`, `pkg/storage/postgres`).

يعتمد `go.mod` على `accountant_engine v1.1.0` بصورة مستقلة (دون توجيه `replace`). يجب نشر هذا الإصدار في المستودع الشقيق قبل بناء CI أو صور الحاويات من الشجرة النظيفة. للتطوير المتزامن محلياً فقط، يمكن استخدام `go work` مع `replace` خاص بالإصدار نحو `../accountant_engine` كخيار تطويري لا يغيّر تبعية البناء المعتمدة. التفاصيل في [ARD-P14-01](docs/ard/ARD-P14-01.md).

## البنية والتوثيق

- [مواصفة المكونات والحدود السياقية](docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)
- [دراسة التصميم الموجّه بالمجال (DDD)](docs/references/ddd-study-ar.md)
- [تحليل التكامل والمحرك المحاسبي](docs/archive/analysis/INTEGRATION_AND_ENGINE_ANALYSIS_AR.md) (مؤرشف)
- [تحليل المكونات بـ DDD (الاستراتيجي 100% + التكتيكي الانتقائي 20–30%)](docs/analysis/ddd-components/README.md)

## حالة التنفيذ

اكتملت المراحل `P1`–`P21` واعتمدت الجاهزية الإنتاجية (Production Readiness Sign-off). المرجع المعتمد الوحيد لحالة التنفيذ الحالية ودليل الأدلة هو [CURRENT_PROJECT_STATUS.md](CURRENT_PROJECT_STATUS.md) (وفق `PSG-001`). تفاصيل إتمام كل مرحلة موثقة في تقارير `docs/ard/P*-completion-report.md` وسجلات `docs/ard/ARD-P*.md`.

## هيكل المشروع

- `cmd/api`: خادم استقبال الأحداث (`Data Plane`) وواجهات الصحة والجاهزية.
- `cmd/worker`: المعالج الخلفي للأحداث (`Inbox Worker`)؛ يربط `EngineGateway`/`ReversalGateway` من `internal/engine/port` بتنفيذ `internal/engine/gateway`، ولا يستورد SDK المحرك أو تخزينه مباشرة.
- `cmd/admin`: خادم التحكم الإداري والمطابقة (`Control Plane`) المعزول عن مسار الاستقبال وقاعدة بيانات المحرك؛ يقرأ حالة المحرك عبر نقطة داخلية مقيدة في `cmd/worker` باستخدام `internal/engine/statusclient`، ولا يستورد `internal/engine/gateway` ولا يفتح اتصالاً بقاعدة المحرك.
- `cmd/migrate`: أداة تطبيق هجرات قاعدة بيانات التكامل والتحقق من حالتها (`up`/`status`). للتراجع اليدوي يمكن تنفيذ ملفات `migrations/*.down.sql` المعتمدة في البيئة، دون اعتبار أوامر CLI غير المدعومة هنا.
- `internal/contracts`: العقود الموحدة (`EventEnvelope`, `EconomicEvent`, `EventStatus`) معزولة عن البنية التحتية والـ SDK (نواة صفرية التبعيات).
- `internal/engine/port`: عقد إرسال المحرك (`EngineCommand`, `DraftLine`, `EngineResult`، الحالات والواجهات)؛ تستورده حزم التطبيق دون اعتماد على SDK أو تخزين المحرك.
- `internal/server`: مكوّن دورة الحياة المشترك (مهلات HTTP، فحوص `livez`/`readyz`/`startupz`، `Drain`، `Shutdown`، و`Cleanup` بترتيب عكسي).
- `internal/engine/gateway`: محول طبقة مكافحة الفساد (`ACL`) الوحيد في كود الإنتاج الذي يستورد حزم `accountant_engine` العامة (`pkg/sdk`, `pkg/api/v1/*`, `pkg/spi/*`, `pkg/storage/postgres`)؛ ينفذ منافذ `internal/engine/port` ويتولى إنشاء دورة حياة المحرك وتخزينه وإغلاقها. لا يستورد أي حزمة من `accountant_engine/storage/*`.
- `internal/engine/statusclient` و`internal/engine/statushttp`: محوّل HTTP داخلي ونقطة قراءة محمية لتبادل حالة المحرك بين `cmd/admin` و`cmd/worker` دون مشاركة قاعدة المحرك أو بياناتها الاعتمادية.
- `internal/persistence/postgres`: محول البنية التحتية المنفّذ لمنافذ التخزين المعرفة داخل حزم المجال (`Ports & Adapters`).
- `migrations/`: مخطط قاعدة PostgreSQL المستقلة لطبقة التكامل.

## البناء والحاويات

توفر الأهداف التالية أوامر موحدة للمشروع:

```bash
make build
make test
make test-race
make vet
make migrate-up INTEGRATION_DB_DSN='postgres://...'
make docker-build
make docker-smoke
```

يُبنى [Dockerfile](Dockerfile) متعدد المراحل بثلاثة أهداف (`api` و`worker` و`admin`). تعمل الحاويات
كمستخدم غير جذري (UID/GID `65532`) وتشمل شهادات CA لنظام Alpine. أمثلة البناء والصور:

```bash
make docker-build-api
make docker-build-worker
make docker-build-admin
docker run --rm -p 8080:8080 -e INTEGRATION_DB_DSN='...' accountant-integration/api:latest
docker run --rm -e INTEGRATION_DB_DSN='...' -e ENGINE_DB_DSN='...' accountant-integration/worker:latest
docker run --rm -p 8080:8080 -e INTEGRATION_DB_DSN='...' \
  -e ENGINE_STATUS_BASE_URL='http://worker:8081' -e ENGINE_STATUS_AUTH_TOKEN='replace-with-a-32-byte-internal-token' \
  -e ADMIN_TOKEN_HMAC_SECRET='replace-with-a-32-byte-secret' accountant-integration/admin:latest
```

## إعدادات دورة الحياة

| المتغير | الافتراضي | الوصف |
| --- | --- | --- |
| `HTTP_READ_TIMEOUT` | `5s` | مهلة قراءة الطلب الكامل. |
| `HTTP_READ_HEADER_TIMEOUT` | `2s` | حماية من Slowloris. |
| `HTTP_WRITE_TIMEOUT` | `10s` | مهلة كتابة الاستجابة. |
| `HTTP_IDLE_TIMEOUT` | `120s` | مهلة إبقاء الاتصال الخامل. |
| `HTTP_RATE_LIMIT_RPS` / `HTTP_RATE_LIMIT_BURST` | `20` / `40` | حد token bucket داخل كل نسخة لـ `cmd/api` و`cmd/admin`; لا يوزع تلقائياً بين النسخ وهو backstop فقط، بينما حد Ingress الموزع يُضبط في `deploy/k8s/ingress.yaml`. |
| `DRAIN_DELAY` | `5s` إنتاج / `0s` محلي | انتظار إزالة الـ Load Balancer قبل `Shutdown`. |
| `SHUTDOWN_GRACE_PERIOD` | `15s` | سقف زمن `Shutdown` وانتظار مهام العامل. |
| `WORKER_HEALTH_ADDR` | فارغ (معطّل) | عنوان خادم فحوص العامل الاختياري، مثل `:8081`. |
| `RETRY_BUDGET_LIMIT` / `RETRY_BUDGET_WINDOW` | `100` / `1m` | حد إعادة المحاولة لكل نسخة عامل ضمن نافذتها المتحركة. |
| `CIRCUIT_BREAKER_THRESHOLD` / `CIRCUIT_BREAKER_COOLDOWN` | `5` / `30s` | عتبة فتح الدائرة المحلية لكل نسخة ومدة التهدئة. |
| `OUTBOX_ALLOWED_HOSTS` | فارغ (اختياري) | أسماء مضيفين مفصولة بفواصل؛ عند ضبطها لا يرسل Outbox إلا إليها. |
| `CONNECTOR_PULL_INTERVAL` | `0s` (معطل) | تشغيل مجدول REST Pull؛ الفترة الموجبة تفعّل اكتشاف الموصلات النشطة وتنفيذها. |
| `CONNECTOR_TOKEN_ENCRYPTION_KEY` | فارغ | مفتاح base64 بطول 32 بايت مطلوب لموصل OAuth2؛ يشفّر access/refresh tokens بـ AES-GCM. |

## التشغيل والاختبار

```bash
go mod tidy
go build ./...
go test ./...
go test -race ./...
```

يعتمد `go.mod` على `accountant_engine v1.1.0` بصورة مستقلة. يجب نشر الإصدار `v1.1.0` (الذي يضم `pkg/storage/postgres`) قبل بناء الشجرة النظيفة. للتطوير المتزامن المحلي مع الشيفرة المصدرية للمحرك فقط يمكن استخدام `go work` مع `replace` خاص بالإصدار (خيار تطويري لا يُلزم به CI).

اختبارات PostgreSQL تحتاج `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` إلى قواعد اختبار. عند توفيرهما، شغّل `go test ./... -count=1`؛ تنشئ اختبارات التكامل مخططات معزولة وتنظفها عند الإغلاق. يشمل ذلك اختبارات دورة حياة P4 وهجرات P6–P13.

تُصدّر مقاييس التشغيل من `/metrics` في خادم صحة العامل عند ضبط `WORKER_HEALTH_ADDR`، ويجب حصر العنوان على شبكة المراقبة. `RetryBudget` و`CircuitBreaker` محليان لكل عملية: عند حد عالمي مستهدف `G` و`N` نسخ عامل، اضبط `RETRY_BUDGET_LIMIT = floor(G / N)` لكل نسخة (مع هامش للنسخ الاحتياطية/التوسع)، وراقب حاصل `N × RETRY_BUDGET_LIMIT` أثناء التوسع. فتح الدائرة محلي ويُظهر القياس حالة كل نسخة، وليس قاطعاً عالمياً.

حماية HTTP ذات مستويين: حد Ingress الموزع في `deploy/k8s/ingress.yaml` (`nginx.ingress.kubernetes.io/limit-rps: "100"` افتراضياً) يحد حركة كل النسخ معاً، بينما `HTTP_RATE_LIMIT_RPS` و`HTTP_RATE_LIMIT_BURST` موجودان داخل كل Pod وتعملان كـ backstop محلي لـ `cmd/api` و`cmd/admin`. عند تشغيل `N` نسخ، يكون السقف المحلي التقريبي `N × HTTP_RATE_LIMIT_RPS`؛ مثلاً، افتراضياً تتراوح السعة المحلية من `40 RPS` عند نسختي `api` إلى `200 RPS` عند عشر نسخ. لا يعد حاصل التحجيم بدلاً عن سياسة Ingress الموزعة. عند تشغيل خلف Load Balancer دون Ingress rate-limiting، يبقى كل Pod محدوداً بقيمته المحلية فقط ويكون إجمالي حركة الطلبات أقرب إلى مجموع الحدود المحلية، لا إلى حد موزع. عرّف دائماً `HTTP_TRUSTED_PROXY_CIDRS` وفق شبكة Nginx أو الـ LB حتى يستخرج المُحدِّد عنوان العميل الصحيح بدلاً من معاملته كعنوان مصدر موحد.

## تشغيل مسار P2

- يتطلب `cmd/api` قيمة `INTEGRATION_DB_DSN` ومخطط التكامل مطبقاً بالترتيب حتى `000012_p15_connector_pull_leases.up.sql` على الأقل (ويجب تطبيق السلسلة الكاملة حتى `000016_engine_submission_failure_details.up.sql` عبر `make migrate-up`)؛ يفحص `/readyz` اكتمال المخطط بما يشمل أعمدة `connector_checkpoints.pull_lease_*`.
- يتطلب `cmd/worker` كلاً من `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`. يطبق العامل مخطط محرك `accountant_engine` عند بدء التشغيل، لكنه لا يطبق هجرات قاعدة التكامل. عند ضبط `ENGINE_STATUS_AUTH_TOKEN` يعرّض العامل نقطة القراءة الداخلية `GET /internal/v1/engine/events/status` على خادم الصحة (`WORKER_HEALTH_ADDR`) لاستخدام `cmd/admin` فقط.
- عرّف سراً لكل موصل في `CONNECTOR_<SOURCE>_HMAC_SECRET`؛ يحول اسم المصدر إلى أحرف كبيرة ويستبدل `-` بـ `_`، مثل `CONNECTOR_POS_HMAC_SECRET`.
- يرسل الموصل `POST /v1/inbound/{connector}/events` مع `X-Webhook-Timestamp` (Unix seconds) و`X-Webhook-Signature` (قيمة HMAC-SHA256 سداسية، اختيارياً ببادئة `sha256=`). التوقيع يحسب على `timestamp + "." + raw_body` والنافذة المقبولة خمس دقائق.
- يجب أن يطابق `Idempotency-Key` في الرأس القيمة الموجودة في جسم الحدث عند إرسال كليهما. يُعاد `202` بعد الحفظ الدائم، و`409` عند إعادة المفتاح مع حمولة مختلفة.
- تُدار الأنظمة المتصلة من `cmd/admin` عبر `/admin/v1/connectors/systems`؛ يتطلب الإنشاء `company_id`, و`allowed_ledger_ids` صريحة غير فارغة، و`secret_ref` لمخزن أسرار خارجي. لا تقبل الواجهة السر نفسه ولا تعرض مراجع الأسرار.
- مرجع السر `vault/pos` يتحول في البيئة إلى `CONNECTOR_SECRET_REF_VAULT_POS`. يُستخدم النمط نفسه لمراجع OAuth Client Secret ورمز التحديث الابتدائي.
- فعّل REST Pull بضبط `CONNECTOR_PULL_INTERVAL` وبإنشاء موصل `REST_PULL` ذي `base_url` و`allowed_hosts` صريحة وHTTPS إلزامي؛ تمر جميع السجلات إلى `Inbox` عبر `ingestion.InboundPort`، ويحفظ الـcheckpoint بعد قبول الدفعة فقط.
- تدعم استيرادات الملفات CSV/JSONL وتسجيل checksum، وتشفّر رموز OAuth2 المخزنة؛ لا تدعم Parquet في P12. إعداد OAuth2 يتطلب مرجع سر العميل، ومراجع تدوير refresh token عند استخدام `refresh_token`.
- مسار P2 الحالي يدعم حدث `commerce.sale.completed` للإصدار `1.0`، ويشترط أن تطابق عملة الحدث العملة الوظيفية وأن يكون سعر الصرف `1`؛ إعدادات الربط الفعالة تُحفظ في `mapping_configs`.
- مسار UFIS يدعم في P10 أنواع الأحداث المسجلة `pos/commerce.sale.completed`, `pos/commerce.return.completed`, `pos/commerce.proforma.issued`, `erp/procurement.invoice.posted`, `wms/inventory.movement.posted`, و`mes/manufacturing.order.completed`، جميعها بعقد `1.0`. تستخدم المحولات القطاعية الحقول المالية المشتركة (`currency`, `lines`, `taxes`, `discounts`, `totals`) وتنتج `EconomicEvent`؛ يرفض السجل المصدر/النوع/الإصدار غير المسجل، ويرفض المدقق نوع الحدث غير المسجل أو غلافاً بلا `occurred_at` و`effective_at`. تفاصيل خطة التوسع وإغلاقها في [خطة P10](docs/archive/plans/P10-multi-sector-normalization-validation-routing.md) (مؤرشفة) و[تقرير الإتمام](docs/ard/P10-completion-report.md).

تفاصيل التهيئة والعقد والأدلة في [خطة المرحلة P2](docs/archive/plans/P2-vertical-slice-mvp.md) (مؤرشفة) و[تقرير إتمامها](docs/ard/P2-completion-report.md).

## تشغيل الاعتمادية والتحكم الإداري `P4`

- طبّق هجرات التكامل `000001` إلى `000016_engine_submission_failure_details.up.sql` (عبر `make migrate-up` أو `go run ./cmd/migrate up`) قبل تشغيل العامل أو `cmd/admin`. تضيف `000013` فهارس الترقيم، و`000014` تحصين Lease وحالة Outbox النهائية `DEAD_LETTER`، وتضيف الهجرتان الأخيرتان إشارات Convoy وتفاصيل فشل تسليم المحرك؛ تشغيل UFIS نفسه اختياري.
- يتطلب `cmd/admin` المتغير `ADMIN_TOKEN_HMAC_SECRET` بطول 32 بايت على الأقل، إضافة إلى `INTEGRATION_DB_DSN` و`ENGINE_STATUS_BASE_URL` و`ENGINE_STATUS_AUTH_TOKEN`. لا يتطلب `ENGINE_DB_DSN` ولا أي بيانات اعتماد لقاعدة المحرك. تقبل الواجهة رمز JWT موقّعاً بـ`HS256` عبر `Authorization: Bearer ...`، ويجب أن يحمل `sub`, `tenant_id`, `company_ids`, `roles`, و`exp`. الأدوار المسموحة: `READ_ONLY_AUDIT`, `REPLAY_OPERATOR`, و`CONFIG_ADMIN`؛ يمنع التحقق جمع الأدوار المتعارضة وفق فصل المهام.
- يوفر `cmd/admin` المسارات `GET /admin/v1/events?company_id=...`, `POST /admin/v1/events/{id}/replay?company_id=...`, `POST /admin/v1/reconciliation/runs`, و`POST /admin/v1/reconciliation/items/{id}/resolve?company_id=...`. يتطلب replay سبباً، وتتطلب التسوية سبباً ومرجع إثبات. سجلات التدقيق إلزامية قبل تنفيذ العمليات، ومحمية من `UPDATE` و`DELETE` في قاعدة البيانات.
- يضيف العامل تسليم `outbox_messages` عند ضبط `OUTBOX_HMAC_SECRET` (32 بايت على الأقل). عرّف `connected_systems.notification_url` لوجهة HTTPS الموثوقة. يرسل العامل `X-Integration-Signature: sha256=...` و`Idempotency-Key`؛ وعند غياب السر يبقى outbox محفوظاً لكن relay لا يعمل.
- يحتفظ `RetryBudget` و`CircuitBreaker` بالعدادات في ذاكرة كل عملية عامل؛ اضبط حد الميزانية ونافذتها وعتبة الدائرة من المتغيرات أعلاه، وفعّل `WORKER_HEALTH_ADDR` لنقاط الصحة والمقاييس.

التفاصيل وسجلات قرارات كل مهمة في [تقرير P4](docs/ard/P4-completion-report.md) و[الخطة التفصيلية](docs/archive/plans/P4-reliability-and-governance.md) (مؤرشفة).

## تشغيل UFIS والترحيل الجزئي `P6`

- طبّق الهجرات `000001` إلى `000016_engine_submission_failure_details.up.sql` عبر `make migrate-up` قبل تشغيل العامل؛ العامل لا يطبق هجرات التكامل.
- يعرض العامل مقاييس Inbox وOutbox وDLQ والمطابقة وزمن المعالجة/معدل الاستيعاب، وحالة `RetryBudget` و`CircuitBreaker`، عند تفعيل `WORKER_HEALTH_ADDR`. تقيّد نقطة `/metrics` على شبكة مراقبة موثوقة.
- املأ `ufis_derivation_plans` وقواميس الإصدارات والقواعد والخرائط المؤرخة قبل تفعيل نوع حدث جديد. لا توجد خطة ضمنية عند غياب بيانات التخطيط.
- اضبط `UFIS_EVENT_TYPES` بقائمة مفصولة بفواصل لأنواع الأحداث المفعّلة، مثل `commerce.sale.completed`. الأنواع غير المدرجة تستمر على مسار P2 القديم.
- يستأنف العامل مجموعات الترحيل وقرارات UFIS المحفوظة حتى بعد إزالة نوع الحدث من القائمة. تبقى نتيجة المجموعة `ATOMIC` قابلة للتعويض والمصالحة؛ والمجموعات `INDEPENDENT` تسمح بالنجاح الجزئي.
- تفاصيل التنفيذ والاختبارات في [تقرير إغلاق P6](docs/ard/P6-completion-report.md) و[ARD-P6-04](docs/ard/ARD-P6-04.md).

## إعدادات الأمان `P9`

- أضف `allowed_ledger_ids` إلى كل اتصال في `connected_systems` بقيم الدفاتر المعتمدة له تحديداً. تضيف الهجرة `000008` قائمة فارغة افتراضياً عمداً؛ الاتصال غير المهيأ يرفض كل دفتر حتى إسناد الصلاحيات.
- يفرض العامل `HTTPS` تلقائياً عندما تكون `APP_ENV` غير `local` أو `development` أو `test`. يمكن ضبط `OUTBOX_ALLOWED_HOSTS` لقائمة مضيفين دقيقة مفصولة بفواصل.
- يمنع Outbox عناوين IP غير العامة لحظة الاتصال، بما فيها عناوين loopback/private/link-local/metadata وCGNAT، ولا يتبع تحويلات HTTP.
- التفاصيل التشغيلية ونتائج التحقق في [تقرير إغلاق P9](docs/ard/P9-completion-report.md).
