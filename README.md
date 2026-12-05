# accountant-integration

طبقة تكامل مستقلة بلغة Go تربط الأنظمة القطاعية (POS / ERP / التصنيع / الزراعة / الخدمات) بالمحرك المحاسبي [`accountant_engine`](../accountant_engine) عبر واجهاته العامة المنشورة فقط (`pkg/sdk`, `pkg/api/v1`, `pkg/spi/*`).

يعتمد البناء المحلي الحالي على المستودع الشقيق `../accountant_engine`. للتطوير المتزامن، أنشئ workspace محلياً عبر `go work init . ../accountant_engine`؛ تتطلب إزالة `replace` إصداراً موسوماً منشوراً وقابلاً للوصول من CI. التفاصيل في [تقرير P13](docs/ard/P13-completion-report.md).

## البنية والتوثيق

- [مواصفة المكونات والحدود السياقية](docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)
- [دراسة التصميم الموجّه بالمجال (DDD)](docs/references/ddd-study-ar.md)
- [تحليل التكامل والمحرك المحاسبي](docs/analysis/INTEGRATION_AND_ENGINE_ANALYSIS_AR.md)
- [تحليل المكونات بـ DDD (الاستراتيجي 100% + التكتيكي الانتقائي 20–30%)](docs/analysis/ddd-components/README.md)

## حالة التنفيذ

| المرحلة | الحالة | الدليل |
| --- | --- | --- |
| `P1` — العقود والمخطط | معتمدة بتاريخ 2026-12-02 | [تقرير إتمام المرحلة](docs/ard/P1-completion-report.md) |
| `P2` — المسار العمودي MVP | معتمدة بتاريخ 2026-12-02 بعد إعادة التحقق من `P2-04` | [تقرير إتمام المرحلة](docs/ard/P2-completion-report.md) · [ARD-P2-04](docs/ard/ARD-P2-04.md) |
| `P3` — اختبارات التكامل الحرجة | معتمدة بتاريخ 2026-12-02؛ `E2E` و`Idempotency` و`Anti-BOLA + GetStatus` ناجحة | [تقرير إتمام المرحلة](docs/ard/P3-completion-report.md) · [الخطة الرئيسية](docs/plans/vertical_slice_impl_plan.md) |
| `P4` — الاعتمادية والحوكمة | معتمدة بتاريخ 2026-12-02؛ اكتملت المهام الأربع | [تقرير إتمام المرحلة](docs/ard/P4-completion-report.md) · [خطة P4](docs/plans/P4-reliability-and-governance.md) |
| `P5` — تأسيس UFIS والمستودعات المعرفية | معتمدة بتاريخ 2026-12-03؛ حُسمت `ADQ-01`..`ADQ-07` واكتملت المهام الأربع | [تقرير إتمام المرحلة](docs/ard/P5-completion-report.md) · [خطة P5](docs/plans/P5-ufis-foundations-and-dictionaries.md) · [المواصفة](docs/architecture/UFIS_DICTIONARIES_SPEC_AR.md) |
| `P6` — الاشتقاق والقواعد والترحيل | معتمدة بتاريخ 2026-12-03؛ تدفق UFIS وreplay والتعويض اجتازت اختبارات PostgreSQL الحية | [تقرير إتمام المرحلة](docs/ard/P6-completion-report.md) · [ARD-P6-04](docs/ard/ARD-P6-04.md) · [خطة P6](docs/plans/P6-ufis-derivation-and-rules.md) |
| `P7` — الحوكمة الإدارية والمطابقة الثلاثية | معتمدة بتاريخ 2026-12-03؛ اكتملت P7-01 وP7-02 | [تقرير إتمام المرحلة](docs/ard/P7-completion-report.md) · [خطة P7](docs/plans/P7-ufis-governance-and-admin.md) |
| `P8` — التحقق التكاملي والانتقال التدريجي | معتمدة بتاريخ 2026-12-03؛ اختبارات 0/1/N وrace والبناء ناجحة | [تقرير إتمام المرحلة](docs/ard/P8-completion-report.md) · [خطة P8](docs/plans/P8-ufis-verification-and-rollout.md) |
| `P9` — تحصين LedgerID وOutbox SSRF | معتمدة بتاريخ 2026-12-04؛ أُغلقت BOLA وSSRF/DNS rebinding | [تقرير إتمام المرحلة](docs/ard/P9-completion-report.md) · [خطة P9](docs/plans/P9-security-hardening-ledger-and-ssrf.md) |
| `P10` — التطبيع والتحقق والتوجيه متعدد القطاعات | مكتملة بتاريخ 2026-12-04؛ تسجيل ستة أنواع أحداث واختبار مسار المرتجعات عبر UFIS | [تقرير إتمام المرحلة](docs/ard/P10-completion-report.md) · [خطة P10](docs/plans/P10-multi-sector-normalization-validation-routing.md) |
| `P11` — العملات المتعددة وأسعار الصرف | مكتملة ومتحقق منها بتاريخ 2026-12-04؛ مزود FX مخزّن وISO 4217 وتحويل 1:1 و1:N | [تقرير إتمام المرحلة](docs/ard/P11-completion-report.md) · [خطة P11](docs/plans/P11-multi-currency-and-fx-accounting.md) |
| `P12` — منظومة الموصلات وإدارة الأنظمة المتصلة | مكتملة ومتحقق منها بتاريخ 2026-12-04؛ إدارة `connected_systems`، تدوير HMAC، REST Pull وCSV/JSONL وOAuth2 | [تقرير إتمام المرحلة](docs/ard/P12-completion-report.md) · [خطة P12](docs/plans/P12-connector-framework-and-system-admin.md) |
| `P13` — تهيئة النشر والتشغيل واسع النطاق | جزئية؛ إصدار المحرك المنشور وsoak مراقب في بيئة إنتاجية متبقيان؛ راجع [تقرير حالة P13](docs/ard/P13-completion-report.md) | [خطة P13](docs/plans/P13-production-operations-and-modular-deploy.md) |
| `P14-03` — حاويات النشر | مكتملة ومتحقق منها؛ Dockerfile متعدد المراحل وMakefile Docker وصور API/Worker/Admin | [ARD-P14-03](docs/ard/ARD-P14-03.md) · [خطة P14-03](docs/plans/P14-03-execution-plan.md) |

## هيكل المشروع

- `cmd/api`: خادم استقبال الأحداث (`Data Plane`) وواجهات الصحة والجاهزية.
- `cmd/worker`: المعالج الخلفي للأحداث (`Inbox Worker`) والمضيف الوحيد لـ `sdk.Engine` عبر `internal/engine/gateway`.
- `cmd/admin`: خادم التحكم الإداري والمطابقة (`Control Plane`) المعزول عن مسار الاستقبال والمحرك.
- `internal/contracts`: العقود الموحدة (`EventEnvelope`, `EconomicEvent`, `EventStatus`) معزولة عن البنية التحتية والـ SDK (نواة صفرية التبعيات).
- `internal/server`: مكوّن دورة الحياة المشترك (مهلات HTTP، فحوص `livez`/`readyz`/`startupz`، `Drain`، `Shutdown`، و`Cleanup` بترتيب عكسي).
- `internal/engine/gateway`: طبقة مكافحة الفساد (`ACL`) الوحيدة التي تستورد `accountant_engine/pkg/sdk`.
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
docker run --rm -p 8080:8080 -e INTEGRATION_DB_DSN='...' -e ENGINE_DB_DSN='...' \
  -e ADMIN_TOKEN_HMAC_SECRET='replace-with-a-32-byte-secret' accountant-integration/admin:latest
```

## إعدادات دورة الحياة

| المتغير | الافتراضي | الوصف |
| --- | --- | --- |
| `HTTP_READ_TIMEOUT` | `5s` | مهلة قراءة الطلب الكامل. |
| `HTTP_READ_HEADER_TIMEOUT` | `2s` | حماية من Slowloris. |
| `HTTP_WRITE_TIMEOUT` | `10s` | مهلة كتابة الاستجابة. |
| `HTTP_IDLE_TIMEOUT` | `120s` | مهلة إبقاء الاتصال الخامل. |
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

تشغيل Go محلياً يتطلب توفر المستودع الشقيق المشار إليه أعلاه؛ لا يُعد هذا تكوين بناء معزولاً لـ CI.

اختبارات PostgreSQL تحتاج `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` إلى قواعد اختبار. عند توفيرهما، شغّل `go test ./... -count=1`؛ تنشئ اختبارات التكامل مخططات معزولة وتنظفها عند الإغلاق. يشمل ذلك اختبارات دورة حياة P4 وهجرات P6–P13.

تُصدّر مقاييس التشغيل من `/metrics` في خادم صحة العامل عند ضبط `WORKER_HEALTH_ADDR`، ويجب حصر العنوان على شبكة المراقبة. `RetryBudget` و`CircuitBreaker` محليان لكل عملية: عند حد عالمي مستهدف `G` و`N` نسخ عامل، اضبط `RETRY_BUDGET_LIMIT = floor(G / N)` لكل نسخة (مع هامش للنسخ الاحتياطية/التوسع)، وراقب حاصل `N × RETRY_BUDGET_LIMIT` أثناء التوسع. فتح الدائرة محلي ويُظهر القياس حالة كل نسخة، وليس قاطعاً عالمياً.

## تشغيل مسار P2

- يتطلب `cmd/api` قيمة `INTEGRATION_DB_DSN` ومخطط التكامل مطبقاً بالترتيب حتى `000012_p15_connector_pull_leases.up.sql` على الأقل (ويوصى بتطبيق كامل السلسلة حتى `000013_p19_inbox_events_pagination_index.up.sql` عبر `make migrate-up`)؛ يفحص `/readyz` اكتمال المخطط بما يشمل أعمدة `connector_checkpoints.pull_lease_*`.
- يتطلب `cmd/worker` كلاً من `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`. يطبق العامل مخطط محرك `accountant_engine` عند بدء التشغيل، لكنه لا يطبق هجرات قاعدة التكامل.
- عرّف سراً لكل موصل في `CONNECTOR_<SOURCE>_HMAC_SECRET`؛ يحول اسم المصدر إلى أحرف كبيرة ويستبدل `-` بـ `_`، مثل `CONNECTOR_POS_HMAC_SECRET`.
- يرسل الموصل `POST /v1/inbound/{connector}/events` مع `X-Webhook-Timestamp` (Unix seconds) و`X-Webhook-Signature` (قيمة HMAC-SHA256 سداسية، اختيارياً ببادئة `sha256=`). التوقيع يحسب على `timestamp + "." + raw_body` والنافذة المقبولة خمس دقائق.
- يجب أن يطابق `Idempotency-Key` في الرأس القيمة الموجودة في جسم الحدث عند إرسال كليهما. يُعاد `202` بعد الحفظ الدائم، و`409` عند إعادة المفتاح مع حمولة مختلفة.
- تُدار الأنظمة المتصلة من `cmd/admin` عبر `/admin/v1/connectors/systems`؛ يتطلب الإنشاء `company_id`, و`allowed_ledger_ids` صريحة غير فارغة، و`secret_ref` لمخزن أسرار خارجي. لا تقبل الواجهة السر نفسه ولا تعرض مراجع الأسرار.
- مرجع السر `vault/pos` يتحول في البيئة إلى `CONNECTOR_SECRET_REF_VAULT_POS`. يُستخدم النمط نفسه لمراجع OAuth Client Secret ورمز التحديث الابتدائي.
- فعّل REST Pull بضبط `CONNECTOR_PULL_INTERVAL` وبإنشاء موصل `REST_PULL` ذي `base_url` و`allowed_hosts` صريحة وHTTPS إلزامي؛ تمر جميع السجلات إلى `Inbox` عبر `ingestion.InboundPort`، ويحفظ الـcheckpoint بعد قبول الدفعة فقط.
- تدعم استيرادات الملفات CSV/JSONL وتسجيل checksum، وتشفّر رموز OAuth2 المخزنة؛ لا تدعم Parquet في P12. إعداد OAuth2 يتطلب مرجع سر العميل، ومراجع تدوير refresh token عند استخدام `refresh_token`.
- مسار P2 الحالي يدعم حدث `commerce.sale.completed` للإصدار `1.0`، ويشترط أن تطابق عملة الحدث العملة الوظيفية وأن يكون سعر الصرف `1`؛ إعدادات الربط الفعالة تُحفظ في `mapping_configs`.
- مسار UFIS يدعم في P10 أنواع الأحداث المسجلة `pos/commerce.sale.completed`, `pos/commerce.return.completed`, `pos/commerce.proforma.issued`, `erp/procurement.invoice.posted`, `wms/inventory.movement.posted`, و`mes/manufacturing.order.completed`، جميعها بعقد `1.0`. تستخدم المحولات القطاعية الحقول المالية المشتركة (`currency`, `lines`, `taxes`, `discounts`, `totals`) وتنتج `EconomicEvent`؛ يرفض السجل المصدر/النوع/الإصدار غير المسجل، ويرفض المدقق نوع الحدث غير المسجل أو غلافاً بلا `occurred_at` و`effective_at`. تفاصيل خطة التوسع وإغلاقها في [خطة P10](docs/plans/P10-multi-sector-normalization-validation-routing.md) و[تقرير الإتمام](docs/ard/P10-completion-report.md).

تفاصيل التهيئة والعقد والأدلة في [خطة المرحلة P2](docs/plans/P2-vertical-slice-mvp.md) و[تقرير إتمامها](docs/ard/P2-completion-report.md).

## تشغيل الاعتمادية والتحكم الإداري `P4`

- طبّق هجرات التكامل `000001` إلى `000013_p19_inbox_events_pagination_index.up.sql` (عبر `make migrate-up` أو `go run ./cmd/migrate up`) قبل تشغيل العامل أو `cmd/admin`. يتحقق `/readyz` من المخطط حتى `000012`؛ وتضيف `000013` فهارس الترقيم؛ تشغيل UFIS نفسه اختياري.
- يتطلب `cmd/admin` المتغير `ADMIN_TOKEN_HMAC_SECRET` بطول 32 بايت على الأقل، إضافة إلى `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`. تقبل الواجهة رمز JWT موقّعاً بـ`HS256` عبر `Authorization: Bearer ...`، ويجب أن يحمل `sub`, `tenant_id`, `company_ids`, `roles`, و`exp`. الأدوار المسموحة: `READ_ONLY_AUDIT`, `REPLAY_OPERATOR`, و`CONFIG_ADMIN`؛ يمنع التحقق جمع الأدوار المتعارضة وفق فصل المهام.
- يوفر `cmd/admin` المسارات `GET /admin/v1/events?company_id=...`, `POST /admin/v1/events/{id}/replay?company_id=...`, `POST /admin/v1/reconciliation/runs`, و`POST /admin/v1/reconciliation/items/{id}/resolve?company_id=...`. يتطلب replay سبباً، وتتطلب التسوية سبباً ومرجع إثبات. سجلات التدقيق إلزامية قبل تنفيذ العمليات، ومحمية من `UPDATE` و`DELETE` في قاعدة البيانات.
- يضيف العامل تسليم `outbox_messages` عند ضبط `OUTBOX_HMAC_SECRET` (32 بايت على الأقل). عرّف `connected_systems.notification_url` لوجهة HTTPS الموثوقة. يرسل العامل `X-Integration-Signature: sha256=...` و`Idempotency-Key`؛ وعند غياب السر يبقى outbox محفوظاً لكن relay لا يعمل.
- يحتفظ `RetryBudget` و`CircuitBreaker` بالعدادات في ذاكرة كل عملية عامل؛ اضبط حد الميزانية ونافذتها وعتبة الدائرة من المتغيرات أعلاه، وفعّل `WORKER_HEALTH_ADDR` لنقاط الصحة والمقاييس.

التفاصيل وسجلات قرارات كل مهمة في [تقرير P4](docs/ard/P4-completion-report.md) و[الخطة التفصيلية](docs/plans/P4-reliability-and-governance.md).

## تشغيل UFIS والترحيل الجزئي `P6`

- طبّق الهجرات `000001` إلى `000013_p19_inbox_events_pagination_index.up.sql` عبر `make migrate-up` قبل تشغيل العامل؛ العامل لا يطبق هجرات التكامل.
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
