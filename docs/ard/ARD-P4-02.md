# سجل القرار والتنفيذ — `P4-02`

- **المهمة:** `P4-02` — `Check-Before-Replay` و`Transactional Outbox`
- **المرحلة:** `P4`
- **تاريخ الإتمام:** 2026-12-02
- **الحالة عند الإغلاق:** منفذة
- **البيئة:** PostgreSQL محلي مع مخططات اختبار معزولة.

## التنفيذ

- يفحص `ReplayService` حالة المحرك عبر `GetStatus` قبل تغيير الحدث. إذا أكد المحرك `POSTED`، يحدّث التكامل إلى `POSTED` ويسجل الإرسال والإشعار دون استدعاء `Submit`.
- يرفض replay عند حالة محرك مجهولة أو قيد التنفيذ. يقبل إعادة التشغيل فقط بعد عدم وجود سجل محرك أو تأكيد فشل؛ ويدوّر مفتاح idempotency بعد الرفض المحاسبي المؤكد.
- يضيف `LifecycleStore.Transition` إشعار الحالة إلى `outbox_messages` في نفس معاملة انتقال الحالة وكتابة DLQ.
- يستخدم `OutboxStore` قفل `FOR UPDATE SKIP LOCKED` وتأجير الرسالة؛ يعيد جدولة الفشل، ويوقع المحتوى بـHMAC-SHA256، ويثبت التسليم بعد استجابة ناجحة.
- يربط `cmd/worker` relay عند ضبط `OUTBOX_HMAC_SECRET`.

## أدلة القبول

| المعيار | الدليل | النتيجة |
| --- | --- | --- |
| المحرك سبق أن رحّل القيد؛ لا إعادة Submit | `TestP4ReplayChecksPostedStatusBeforeUpdatingLifecycle` | الحالة والإرسال وoutbox حُدثت بعد استعلام واحد؛ Submit لم يتكرر |
| ذرية انتقال الحالة وDLQ وoutbox | `TestP4OutboxFailureRollsBackTheLifecycleTransition` يفرض فشل CHECK على outbox | عادت المعاملة كلها؛ لم يبق انتقال أو DLQ جزئي |
| تحمل عطل شبكة عابر | `TestP4OutboxRelayPersistsRetryAndCompletesDelivery` | حفظ `RETRY_WAIT` والخطأ، ثم `DELIVERED` مع توقيع بعد نجاح المحاولة التالية |
| توقيع الرسالة ومفتاح عدم التكرار | `TestSigningPublisherSignsAndSendsIdempotentRequest` | تحقق رأسا `X-Integration-Signature` و`Idempotency-Key` |

## الملفات والتنفيذ

- `internal/reliability/replay.go`, `internal/reliability/outbox.go`
- `internal/persistence/postgres/replay_store.go`, `internal/persistence/postgres/ingestion/outbox_store.go`, `internal/persistence/postgres/ingestion/lifecycle_store.go`
- `internal/engine/gateway/gateway.go` (قارئ الحالة للواجهة الإدارية)
- `cmd/admin/main.go`, `cmd/worker/main.go`, `internal/config/config.go`
- ترحيل `000003_p4_reliability_governance`.

نجح `go test ./... -count=1` مع PostgreSQL ونجح `go build ./...`.

## متطلبات التفعيل

يحتاج relay إلى `OUTBOX_HMAC_SECRET` بطول لا يقل عن 32 بايت وإلى `connected_systems.notification_url`. عند غياب السر تبقى الرسائل محفوظة في outbox ولا تُرسل.
