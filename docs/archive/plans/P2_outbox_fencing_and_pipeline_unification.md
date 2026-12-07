# المرحلة `P2` — تحصين Outbox وتوحيد التمهيد ومواءمة التوثيق

> [!NOTE]
> **وثيقة مؤرشفة:** الخطة والمهام مكتملتان تاريخيًا؛ الحالة المعتمدة في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md)، والأدلة في [docs/ard](../../ard/).

- **المرجع الرئيسي:** [architecture_remediation_impl_plan.md](architecture_remediation_impl_plan.md)
- **الاعتمادية:** اكتمال جميع مهام `P1` واعتماد المرحلة `P1` في سجل الاعتماد.
- **حالة الاعتماد:** `APPROVED` — اعتمدت المرحلة بعد التحقق الناجح من الاختبارات والفحص الساكن وروابط التوثيق في 2026-12-06.
- **هدف المرحلة:** حماية `OutboxStore` ضد سباقات انتهاء الـ lease، إنهاء التكرار الأبدي لرسائل Outbox المستنفدة، إزالة تكرار خط التمهيد في `orchestration`، وتصحيح توثيق `cmd/migrate`.

---

## `P2-01` — إضافة Fencing إلى `OutboxStore` ومعالجة نهائية لاستنفاد محاولات Outbox

- **المشكلة التي تحلها:**
  1. دالتا `MarkDelivered` و`MarkRetry` في [outbox_store.go](../../../internal/persistence/postgres/ingestion/outbox_store.go#L62-L96) تتحققان من `WHERE id=$1 AND status='PROCESSING'` فقط دون `lease_owner` أو `fencing_token`، مما يسمح لعامل انتهى ترخيصه بتعديل حالة رسالة التقطها عامل آخر.
  2. في [outbox.go](../../../internal/reliability/outbox.go#L74-L79)، عند بلوغ `MaxAttempts` تُجدول الرسالة في `RETRY_WAIT` كل 24 ساعة إلى الأبد بدل نقلها إلى حالة نهائية.
- **الهدف الذي تحققه:**
  ضمان ملكية التحديث عبر `lease_owner` (أو `fencing_token`)، ونقل رسائل Outbox المستنفدة للمحاولات إلى حالة نهائية (`DEAD_LETTER` أو `FAILED`) مدعومة بهجرة SQL آمنة.
- **نطاق المهمة:**
  - يشمل: إنشاء هجرة `migrations/000014_outbox_fencing_and_terminal_status.{up,down}.sql`، تحديث `internal/persistence/postgres/ingestion/outbox_store.go` و`internal/reliability/outbox.go` (واجهة `OutboxStore` ومنفذها) و`outbox_test.go`.
  - لا يشمل: تعديل `internal/orchestration/` أو `cmd/api/`.
- **خطوات التنفيذ:**
  1. الحصول على موافقة المستخدم الصريحة على تغيير مخطط `outbox_messages` وسلوك الحالة النهائية، ثم تنفيذ فحص `execution-safety`.
  2. تصميم الهجرة `000014` لتحديث قيد `CHECK` على `outbox_messages.status` لإضافة الحالة النهائية المعتمدة (وإضافة عمود `fencing_token` إن اختير على مستوى الصف، أو استخدام `lease_owner` + `attempt_count`).
  3. تحديث `OutboxStore.MarkDelivered` و`MarkRetry` وإضافة `MarkDeadLetter`/`MarkFailed` مع التحقق من الملكية (`lease_owner` / `fencing_token`) وإرجاع خطأ lease قديم عند عدم التطابق.
  4. تحديث `OutboxRelay.ProcessOne` لاستدعاء الحالة النهائية عند `message.AttemptCount >= r.policy.MaxAttempts`.
  5. إضافة اختبارات وحدة وتكامل تغطي تنافس عاملين بعد انتهاء الـ lease واستنفاد `MaxAttempts`، وإجراء مراجعة مستقلة، ثم إنشاء `docs/ard/ARD-P2-01.md`.
- **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] وجود هجرتي `000014_*.up.sql` و`000014_*.down.sql` قابلتين للتطبيق والتراجع بأمان.
  - [x] رفض تحديث `OutboxStore` عندما يتغير مالك الـ lease، مع اختبار يثبت ذلك.
  - [x] انتقال رسالة Outbox إلى الحالة النهائية بعد استنفاد `MaxAttempts` بدل تكرار 24 ساعة.
  - [x] نجاح `go test -race -count=1 ./internal/reliability ./internal/persistence/postgres/...` وإتمام المراجعة المستقلة وإنشاء `docs/ard/ARD-P2-01.md`.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P2-02` و`P2-03` ضمن المجموعة `B`؛ يُحظر تعديل `internal/orchestration/` أو `README.md`.

---

### `P2-02` — توحيد خط أنابيب التمهيد بين `Processor` و`UFISProcessor`

- **المشكلة التي تحلها:**
  يكرر `UFISProcessor.ProcessClaimed` ([ufis_processor.go](../../../internal/orchestration/ufis_processor.go#L114-L158)) نفس منطق التمهيد الموجود في `Processor.ProcessOne` ([processor.go](../../../internal/orchestration/processor.go#L185-L230)): التطبيع، التحقق، حفظ الحدث المعياري (`SaveCanonicalEvent`)، تحليل الهوية، واختيار المسار.
- **الهدف الذي تحققه:**
  استخراج مرحلة تمهيد موحدة داخل `internal/orchestration` لمنع انحراف السلوك المستقبلي بين المسارين دون تغيير أي عقود خارجية.
- **نطاق المهمة:**
  - يشمل: إنشاء دالة/ملف مشترك داخل `internal/orchestration` (مثل `prepare.go`) واستدعاؤه من `Processor` و`UFISProcessor`، وتحديث اختبارات `internal/orchestration`.
  - لا يشمل: تعديل `cmd/worker/` أو `internal/persistence/postgres/` أو تغيير السلوك المالي/المحاسبي.
- **خطوات التنفيذ:**
  1. تطبيق فحوصات ما قبل التنفيذ في `execution-safety` وتسجيل خط الأساس لاختبارات `internal/orchestration`.
  2. استخراج مرحلة التمهيد (`Normalize` → `Validate` → `SaveCanonicalEvent` → `identity.Resolve` → `router.Select`) في مساعد مشترك مع الحفاظ الدقيق على رموز الفشل وفئاتها (`NORMALIZATION_FAILED`, `VALIDATION_FAILED`, `INVALID_COMPANY_ID`, `UNAUTHORIZED_SOURCE_BINDING`, `UNSUPPORTED_PROCESSING_ROUTE`).
  3. استدعاء المساعد الموحد من كلا المعالجين (`Processor` و`UFISProcessor`).
  4. تشغيل `go test -race -count=1 ./internal/orchestration/...` والتحقق من عدم وجود أي تغيير سلوكي غير مقصود، ثم إنشاء `docs/ard/ARD-P2-02.md`.
- **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] إزالة التكرار بين `processor.go` و`ufis_processor.go` عبر مساعد مشترك واحد داخل `internal/orchestration`.
  - [x] الحفاظ على جميع رموز الأخطاء وحالات الانتقال كما هي.
  - [x] نجاح `go test -race -count=1 ./internal/orchestration/...` و`go vet ./...`.
  - [x] إنشاء `docs/ard/ARD-P2-02.md`.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P2-01` و`P2-03` ضمن المجموعة `B`؛ يُحظر تعديل `internal/persistence/postgres/` أو `internal/reliability/` أو `README.md`.

---

### `P2-03` — مواءمة توثيق `cmd/migrate` في `README.md` مع الكود الفعلي

- **المشكلة التي تحلها:**
  يدّعي [README.md](../../../README.md#L23) أن `cmd/migrate` يدعم `(up/down/version/force)`، بينما [cmd/migrate/main.go](../../../cmd/migrate/main.go#L59-L81) لا يدعم سوى `up` و`status`.
- **الهدف الذي تحققه:**
  إزالة التضارب التوثيقي لكي يعكس `README.md` الأوامر المدعومة فعلياً وطريقة التراجع المعتمدة.
- **نطاق المهمة:**
  - يشمل: تحديث `README.md` (وفحص أي إشارة مماثلة في `docs/` إن وجدت ضمن نطاق `cmd/migrate`).
  - لا يشمل: تعديل `cmd/migrate/main.go` أو إضافة أوامر CLI جديدة.
- **خطوات التنفيذ:**
  1. البحث في المستودع عن أي إشارات أخرى إلى `down/version/force` لـ `cmd/migrate`.
  2. تحديث [README.md](../../README.md#L23) ليوضح أن `cmd/migrate` يدعم `up` و`status`، وتوثيق كيفية التراجع اليدوي عبر ملفات `migrations/*.down.sql` عند الضرورة.
  3. تشغيل `python3 scripts/check_docs_links.py` للتحقق من سلامة الروابط، وإنشاء `docs/ard/ARD-P2-03.md`.
- **الاعتماديات:** `P1` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] `README.md` يطابق الأوامر المدعومة فعلياً في `cmd/migrate/main.go` (`up`, `status`).
  - [x] نجاح فحص الروابط `scripts/check_docs_links.py` (إن كان متاحاً).
  - [x] إنشاء `docs/ard/ARD-P2-03.md`.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P2-01` و`P2-02` ضمن المجموعة `B`؛ تقتصر الملكية على `README.md`.
