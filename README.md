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
| `P4` — الاعتمادية والحوكمة | معتمدة بتاريخ 2026-12-02؛ اكتملت المهام الأربع | [تقرير إتمام المرحلة](docs/ard/P4-completion-report.md) · [خطة P4](docs/plans/P4-reliability-and-governance.md) |
| `P5` — تأسيس UFIS والمستودعات المعرفية | معتمدة بتاريخ 2026-12-03؛ حُسمت `ADQ-01`..`ADQ-07` واكتملت المهام الأربع | [تقرير إتمام المرحلة](docs/ard/P5-completion-report.md) · [خطة P5](docs/plans/P5-ufis-foundations-and-dictionaries.md) · [المواصفة](docs/architecture/UFIS_DICTIONARIES_SPEC_AR.md) |
| `P6` — الاشتقاق والقواعد والترحيل | معتمدة بتاريخ 2026-12-03؛ تدفق UFIS وreplay والتعويض اجتازت اختبارات PostgreSQL الحية | [تقرير إتمام المرحلة](docs/ard/P6-completion-report.md) · [ARD-P6-04](docs/ard/ARD-P6-04.md) · [خطة P6](docs/plans/P6-ufis-derivation-and-rules.md) |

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

اختبارات PostgreSQL تحتاج `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` إلى قواعد اختبار. عند توفيرهما، شغّل `go test ./... -count=1`؛ تنشئ اختبارات التكامل مخططات معزولة وتنظفها عند الإغلاق. يشمل ذلك اختبارات دورة حياة P4 وهجرة P6.

## تشغيل مسار P2

- يتطلب `cmd/api` قيمة `INTEGRATION_DB_DSN` ومخطط التكامل مطبقاً بالترتيب حتى `000005_p6_orchestration.up.sql`؛ يفحص `/readyz` جداول P1–P6.
- يتطلب `cmd/worker` كلاً من `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`. يطبق العامل مخطط محرك `accountant_engine` عند بدء التشغيل، لكنه لا يطبق هجرات قاعدة التكامل.
- عرّف سراً لكل موصل في `CONNECTOR_<SOURCE>_HMAC_SECRET`؛ يحول اسم المصدر إلى أحرف كبيرة ويستبدل `-` بـ `_`، مثل `CONNECTOR_POS_HMAC_SECRET`.
- يرسل الموصل `POST /v1/inbound/{connector}/events` مع `X-Webhook-Timestamp` (Unix seconds) و`X-Webhook-Signature` (قيمة HMAC-SHA256 سداسية، اختيارياً ببادئة `sha256=`). التوقيع يحسب على `timestamp + "." + raw_body` والنافذة المقبولة خمس دقائق.
- يجب أن يطابق `Idempotency-Key` في الرأس القيمة الموجودة في جسم الحدث عند إرسال كليهما. يُعاد `202` بعد الحفظ الدائم، و`409` عند إعادة المفتاح مع حمولة مختلفة.
- مسار P2 الحالي يدعم حدث `commerce.sale.completed` للإصدار `1.0`، ويشترط أن تطابق عملة الحدث العملة الوظيفية وأن يكون سعر الصرف `1`؛ إعدادات الربط الفعالة تُحفظ في `mapping_configs`.

تفاصيل التهيئة والعقد والأدلة في [خطة المرحلة P2](docs/plans/P2-vertical-slice-mvp.md) و[تقرير إتمامها](docs/ard/P2-completion-report.md).

## تشغيل الاعتمادية والتحكم الإداري `P4`

- طبّق هجرات التكامل `000001` إلى `000005_p6_orchestration.up.sql` قبل تشغيل العامل أو `cmd/admin`. يتحقق `/readyz` من مخطط P6؛ تشغيل UFIS نفسه اختياري.
- يتطلب `cmd/admin` المتغير `ADMIN_TOKEN_HMAC_SECRET` بطول 32 بايت على الأقل، إضافة إلى `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`. تقبل الواجهة رمز JWT موقّعاً بـ`HS256` عبر `Authorization: Bearer ...`، ويجب أن يحمل `sub`, `tenant_id`, `company_ids`, `roles`, و`exp`. الأدوار المسموحة: `READ_ONLY_AUDIT`, `REPLAY_OPERATOR`, و`CONFIG_ADMIN`؛ يمنع التحقق جمع الأدوار المتعارضة وفق فصل المهام.
- يوفر `cmd/admin` المسارات `GET /admin/v1/events?company_id=...`, `POST /admin/v1/events/{id}/replay?company_id=...`, `POST /admin/v1/reconciliation/runs`, و`POST /admin/v1/reconciliation/items/{id}/resolve?company_id=...`. يتطلب replay سبباً، وتتطلب التسوية سبباً ومرجع إثبات. سجلات التدقيق إلزامية قبل تنفيذ العمليات، ومحمية من `UPDATE` و`DELETE` في قاعدة البيانات.
- يضيف العامل تسليم `outbox_messages` عند ضبط `OUTBOX_HMAC_SECRET` (32 بايت على الأقل). عرّف `connected_systems.notification_url` لوجهة HTTPS الموثوقة. يرسل العامل `X-Integration-Signature: sha256=...` و`Idempotency-Key`؛ وعند غياب السر يبقى outbox محفوظاً لكن relay لا يعمل.
- يحتفظ `RetryBudget` و`CircuitBreaker` بالعدادات في ذاكرة كل عملية عامل؛ مؤشرات الحالة للـ worker اختيارية عبر `WORKER_HEALTH_ADDR`.

التفاصيل وسجلات قرارات كل مهمة في [تقرير P4](docs/ard/P4-completion-report.md) و[الخطة التفصيلية](docs/plans/P4-reliability-and-governance.md).

## تشغيل UFIS والترحيل الجزئي `P6`

- طبّق الهجرات `000001` إلى `000005_p6_orchestration.up.sql` يدوياً قبل تشغيل العامل؛ العامل لا يطبق هجرات التكامل.
- املأ `ufis_derivation_plans` وقواميس الإصدارات والقواعد والخرائط المؤرخة قبل تفعيل نوع حدث جديد. لا توجد خطة ضمنية عند غياب بيانات التخطيط.
- اضبط `UFIS_EVENT_TYPES` بقائمة مفصولة بفواصل لأنواع الأحداث المفعّلة، مثل `commerce.sale.completed`. الأنواع غير المدرجة تستمر على مسار P2 القديم.
- يستأنف العامل مجموعات الترحيل وقرارات UFIS المحفوظة حتى بعد إزالة نوع الحدث من القائمة. تبقى نتيجة المجموعة `ATOMIC` قابلة للتعويض والمصالحة؛ والمجموعات `INDEPENDENT` تسمح بالنجاح الجزئي.
- تفاصيل التنفيذ والاختبارات في [تقرير إغلاق P6](docs/ard/P6-completion-report.md) و[ARD-P6-04](docs/ard/ARD-P6-04.md).
