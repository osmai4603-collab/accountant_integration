# سجل القرار والتنفيذ — `P2-01`

- **الحالة:** منفذة.
- **النتيجة:** أصبح مسار `POST /v1/inbound/{connector}/events` يتحقق من توقيع الموصل على البايتات الخام قبل تحليلها، ثم يحفظ الحمولة والبصمة ومعرّفات الحدث في `inbox_events` قبل إرجاع `202`.

## التنفيذ والقرارات

- أضيف `WebhookVerifier` بتوقيع HMAC-SHA256 على `timestamp + "." + raw_body`، ومقارنة ثابتة الزمن، والتحقق من حداثة الطابع الزمني ضمن خمس دقائق. تُحل الأسرار من `CONNECTOR_<SOURCE>_HMAC_SECRET` ولا تدخل السجلات.
- يتولى `ingestion.Service` التحقق من غلاف الحدث ومفتاح idempotency وتوليد `event_id` و`correlation_id` وحساب SHA-256 للبايتات الأصلية.
- يستخدم `InboxStore` معاملة PostgreSQL، ويحفظ JSONB للقراءة والبايتات الأصلية كما وردت. يعيد التكرار المطابق معرّفات الحدث المسجل، ويرفض إعادة المفتاح مع بصمة مختلفة.
- يربط `cmd/api` المسار ويفحص جاهزية قاعدة التكامل؛ لا يستورد SDK أو `accountant_engine`.

## دليل القبول

- اجتازت اختبارات webhook حالات التوقيع الصحيح والخاطئ والطابع الزمني القديم، واختبارات API رفض التوقيع دون استدعاء منفذ الاستيعاب.
- اجتازت اختبارات PostgreSQL حفظ البايتات الأصلية، والتكرار المطابق، وتعارض البصمة، واستمرار الحالة بعد المعاملة.
- اجتاز `go test ./... -count=1` مع تشغيل اختبارات PostgreSQL وE2E عبر DSN مؤقت ومعزول.
- أظهر `go list -f '{{.ImportPath}} {{join .Imports " "}}' ./cmd/api` أن استيرادات API المباشرة تقتصر على حزم التكامل و`pgx` وخادم HTTP، دون أي حزمة من المحرك.

## الملفات الأساسية

- `internal/connectors/webhook.go`
- `internal/ingestion/service.go`
- `internal/persistence/postgres/inbox_store.go`
- `cmd/api/main.go`
- `cmd/api/main_test.go`
- `cmd/api/p2_e2e_integration_test.go`

## ملحق المرحلة التمهيدية الجديدة P2 — تحصين Outbox

- أضيفت [000014_outbox_fencing_and_terminal_status.up.sql](../../migrations/000014_outbox_fencing_and_terminal_status.up.sql) و[000014_outbox_fencing_and_terminal_status.down.sql](../../migrations/000014_outbox_fencing_and_terminal_status.down.sql).
- تطبق [outbox_store.go](../../internal/persistence/postgres/ingestion/outbox_store.go) فحص ملكية `lease_owner` للتسليم وإعادة الجدولة والحالة النهائية.
- ينقل [outbox.go](../../internal/reliability/outbox.go) الرسائل المستنفدة إلى `DEAD_LETTER` بدل تكرار جدولة 24 ساعة.
- نجح فحص `go test -race -count=1 ./internal/reliability ./internal/persistence/postgres/...`.
