# المرحلة `P2` — فصل حدود الطبقات وتحصين Outbox وتنظيف التخزين

> [!NOTE]
> **وثيقة مؤرشفة:** تفاصيل التنفيذ تاريخية بعد إغلاق الخطة. راجع [الخطة الرئيسية](../architecture_remediation_v2_impl_plan.md) و[حالة المشروع المعتمدة](../../../../CURRENT_PROJECT_STATUS.md).

- **الخطة الأم:** [architecture_remediation_v2_impl_plan.md](../architecture_remediation_v2_impl_plan.md)
- **الحالة:** معتمدة رسمياً في 2026-12-08
- **الاعتمادية:** اكتمال واعتماد المرحلة `P1` رسمياً.
- **المهام:** `P2-01`، `P2-02`، `P2-03` (مجموعة `G-P2`: مسموح بالتوازي المشروط مع الالتزام الصارم بجدول ملكية الملفات).

---

## `P2-01` — استخراج منافذ وعقود `internal/admin/port` (`ARCH-002`)

### السياق الفني الدقيق

تستورد حزم البنية التحتية [admin_store.go](../../../../internal/persistence/postgres/admin/admin_store.go) و[ufis_admin_store.go](../../../../internal/persistence/postgres/ufis/ufis_admin_store.go) حزمة `internal/admin` للحصول على واجهات `EventStore`, `UFISAdminStore`, و`UFISVersion`, `EventSummary`, `EventQuery`؛ بينما تحتوي `internal/admin` على `net/http` (`handler.go`, `*_http.go`).

### خطوات التنفيذ التفصيلية

1. **إنشاء حزمة `internal/admin/port`:**
   - نقل الواجهات والنماذج غير المعتمدة على HTTP من `internal/admin/ufis.go` و`internal/admin/types_events.go` و`internal/admin/connectors_http.go`/`service_connectors.go` (واجهات `EventStore`, `ConvoyUnblocker`, `UFISAdminStore`, `ConnectorAdminStore`, `ConnectorSystemChecker` وأنواعها) إلى `internal/admin/port/`.
   - التحقق من أن `internal/admin/port` لا تستورد `net/http` أبداً.
2. **تحديث المستهلكين:**
   - تحديث `internal/persistence/postgres/admin/*` و`internal/persistence/postgres/ufis/*` لاستيراد `internal/admin/port` بدلاً من `internal/admin`.
   - تحديث `internal/admin` لاستخدام أنواع وواجهات `internal/admin/port` (مع توفير type aliases في `internal/admin` مؤقتاً إذا لزم لتقليل ضجيج التعديل في الاختبارات الداخلية).
3. **إضافة حارس حدود آلي:**
   - تحديث [architecture_boundaries_test.go](../../../../tests/contract/architecture_boundaries_test.go) لمنع أي ملف إنتاجي تحت `internal/persistence/postgres/` من استيراد `internal/admin` (أو أي حزمة تحتوي على `net/http`).
   - إضافة fixture test يثبت أن القاعدة تلتقط المخالفة عند محاكاتها.

### خطة التراجع (Rollback)

- إعادة الأنواع إلى `internal/admin` وحذف `internal/admin/port`؛ لا يمس قاعدة البيانات أو عقود OpenAPI.

---

## `P2-02` — إضافة `fencing_token` رقمي لجدول `outbox_messages` (`ARCH-004`)

### السياق الفني الدقيق

في [outbox_store.go](../../../../internal/persistence/postgres/ingestion/outbox_store.go#L48-L114)، تعتمد `MarkDelivered`, `MarkRetry`, `MarkDeadLetter` على `WHERE id=$1 AND status='PROCESSING' AND lease_owner=$3`؛ وإذا استُعيدت الرسالة بعد انتهاء الـ lease من عامل له نفس `workerID`، فلن يمنع `lease_owner` التعارض.

### خطوات التنفيذ التفصيلية

1. **إنشاء هجرة SQL متوافقة مع الترقية المتدرجة:**
   - `migrations/000017_outbox_fencing_token.up.sql`:

     ```sql
     ALTER TABLE outbox_messages
         ADD COLUMN IF NOT EXISTS fencing_token BIGINT NOT NULL DEFAULT 0;
     ```

   - `migrations/000017_outbox_fencing_token.down.sql`:

     ```sql
     ALTER TABLE outbox_messages
         DROP COLUMN IF EXISTS fencing_token;
     ```

2. **تحديث عقد `reliability.OutboxMessage` و`OutboxStore`:**
   - إضافة `FencingToken int64` إلى `reliability.OutboxMessage` في `internal/reliability/outbox.go`.
   - تحديث `OutboxStore.ClaimNext` لزيادة `fencing_token = fencing_token + 1` وإرجاع القيمة الجديدة.
   - تحديث `MarkDelivered`, `MarkRetry`, `MarkDeadLetter` (وواجهتها في `reliability`) لقبول `fencingToken int64` والتحقق من `AND fencing_token=$...`.
3. **الاختبار:**
   - تحديث اختبارات `internal/reliability/outbox_test.go` وإضافة اختبار يثبت فشل التحديث عند تمرير `fencingToken` قديم حتى مع تطابق `workerID`.

### خطة التراجع (Rollback)

- تطبيق `000017_outbox_fencing_token.down.sql` والتراجع عن تعديل `OutboxStore` و`OutboxRelay`.

---

## `P2-03` — إزالة استنتاج الآثار الجانبية في `LifecycleStore` وتوحيد `WORKER_ACTOR_ID` (`ARCH-005`, `ARCH-006`)

### السياق الفني الدقيق

1. في [lifecycle_store.go](../../../../internal/persistence/postgres/ingestion/lifecycle_store.go#L146-L155)، لا يزال الشرط الضمني `|| transition.To == contracts.StatusSubmitted || transition.From == contracts.StatusSubmitted || transition.EngineResult != nil` يتحكم في `recordAttempt` و`recordSubmission`.
2. في [cmd/worker/bootstrap.go](../../../../cmd/worker/bootstrap.go#L88)، يُقرأ `os.Getenv("WORKER_ACTOR_ID")` مباشرة.

### خطوات التنفيذ التفصيلية

1. إضافة `RecordSubmission bool` إلى `orchestration.EventTransition` في `internal/orchestration/processor.go`.
2. تدقيق جميع استدعاءات `Transition(...)` في `internal/orchestration/` للتأكد من ضبط `RecordAttempt` و`RecordSubmission` صراحةً في كل انتقال ذي صلة.
3. تبسيط `lifecycle_store.go:146-155` ليصبح:
   - `if transition.RecordAttempt { ... }`
   - `if transition.RecordSubmission { ... }`
4. إضافة `WorkerActorID string` إلى `config.Config` في `internal/config/config.go` وقراءة `WORKER_ACTOR_ID` داخل `config.Load`، ثم استبدال `os.Getenv("WORKER_ACTOR_ID")` في `cmd/worker/bootstrap.go:88` بـ `cfg.WorkerActorID`.

### خطة التراجع (Rollback)

- استعادة الشرط الضمني في `lifecycle_store.go` وحذف الحقل من `config.Config`؛ تغيير معزول وقابل للعكس فوراً.
