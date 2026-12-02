# accountant-integration

طبقة تكامل مستقلة بلغة Go تربط الأنظمة القطاعية (POS / ERP / التصنيع / الزراعة / الخدمات) بالمحرك المحاسبي [`accountant_engine`](../accountant_engine) عبر واجهاته العامة المنشورة فقط (`pkg/sdk`, `pkg/api/v1`, `pkg/spi/*`).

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
| `P4` — الاعتمادية والحوكمة | معلقة؛ تبدأ بعد اعتماد P3 | [خطة P4](docs/plans/P4-reliability-and-governance.md) |

## هيكل المشروع

- `cmd/api`: خادم استقبال الأحداث (`Data Plane`) وواجهات الصحة والجاهزية.
- `cmd/worker`: المعالج الخلفي للأحداث (`Inbox Worker`) والمضيف الوحيد لـ `sdk.Engine` عبر `internal/engine/gateway`.
- `cmd/admin`: خادم التحكم الإداري والمطابقة (`Control Plane`) المعزول عن مسار الاستقبال والمحرك.
- `internal/contracts`: العقود الموحدة (`EventEnvelope`, `EconomicEvent`, `EventStatus`) معزولة عن البنية التحتية والـ SDK (نواة صفرية التبعيات).
- `internal/server`: مكوّن دورة الحياة المشترك (مهلات HTTP، فحوص `livez`/`readyz`/`startupz`، `Drain`، `Shutdown`، و`Cleanup` بترتيب عكسي).
- `internal/engine/gateway`: طبقة مكافحة الفساد (`ACL`) الوحيدة التي تستورد `accountant_engine/pkg/sdk`.
- `internal/persistence/postgres`: محول البنية التحتية المنفّذ لمنافذ التخزين المعرفة داخل حزم المجال (`Ports & Adapters`).
- `migrations/`: مخطط قاعدة PostgreSQL المستقلة لطبقة التكامل.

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

## التشغيل والاختبار

```bash
go mod tidy
go build ./...
go test ./...
```

اختبارات P3 تحتاج `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` إلى PostgreSQL اختبار. عند توفيرهما، شغّل `go test ./tests/... -v -count=1`؛ ينشئ كل اختبار مخططات معزولة وينظفها عند الإغلاق.

## تشغيل مسار P2

- يتطلب `cmd/api` قيمة `INTEGRATION_DB_DSN` ومخطط التكامل مطبقاً عبر `migrations/000001_init_integration_core.up.sql` ثم `migrations/000002_align_lifecycle_and_idempotency.up.sql`.
- يتطلب `cmd/worker` كلاً من `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`. يطبق العامل مخطط محرك `accountant_engine` عند بدء التشغيل، لكنه لا يطبق هجرات قاعدة التكامل.
- عرّف سراً لكل موصل في `CONNECTOR_<SOURCE>_HMAC_SECRET`؛ يحول اسم المصدر إلى أحرف كبيرة ويستبدل `-` بـ `_`، مثل `CONNECTOR_POS_HMAC_SECRET`.
- يرسل الموصل `POST /v1/inbound/{connector}/events` مع `X-Webhook-Timestamp` (Unix seconds) و`X-Webhook-Signature` (قيمة HMAC-SHA256 سداسية، اختيارياً ببادئة `sha256=`). التوقيع يحسب على `timestamp + "." + raw_body` والنافذة المقبولة خمس دقائق.
- يجب أن يطابق `Idempotency-Key` في الرأس القيمة الموجودة في جسم الحدث عند إرسال كليهما. يُعاد `202` بعد الحفظ الدائم، و`409` عند إعادة المفتاح مع حمولة مختلفة.
- مسار P2 الحالي يدعم حدث `commerce.sale.completed` للإصدار `1.0`، ويشترط أن تطابق عملة الحدث العملة الوظيفية وأن يكون سعر الصرف `1`؛ إعدادات الربط الفعالة تُحفظ في `mapping_configs`.

تفاصيل التهيئة والعقد والأدلة في [خطة المرحلة P2](docs/plans/P2-vertical-slice-mvp.md) و[تقرير إتمامها](docs/ard/P2-completion-report.md).
