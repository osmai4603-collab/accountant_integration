# المرحلة `P3` — توحيد التنسيق وفحص الأداء وتحديث اللياقة والتوثيق

> [!NOTE]
> **وثيقة مؤرشفة:** تفاصيل التنفيذ تاريخية بعد إغلاق الخطة. راجع [الخطة الرئيسية](../architecture_remediation_v2_impl_plan.md) و[حالة المشروع المعتمدة](../../../../CURRENT_PROJECT_STATUS.md).

- **الخطة الأم:** [architecture_remediation_v2_impl_plan.md](../architecture_remediation_v2_impl_plan.md)
- **الاعتمادية:** اكتمال واعتماد المرحلة `P2` رسمياً.
- **المهام:** `P3-01` ثم `P3-02` (تنفيذ تتابعي `SEQUENTIAL`).

---

## `P3-01` — تقليص اقتران `internal/orchestration` وتوحيد بوابة الإرسال للمحرك (`ARCH-003`)

### السياق الفني الدقيق

تبلغ تبعيات الخروج لحزمة `internal/orchestration` قيمة `Ce=11`، وتتكرر آلية استدعاء `engine.GetStatus` / `CircuitBreaker.Allow()` / `engine.Submit` / `ReleaseProbe()` / معالجة `DeadlineExceeded` في كل من [processor_engine.go](../../../../internal/orchestration/processor_engine.go) و[ufis_posting.go](../../../../internal/orchestration/ufis_posting.go).

### خطوات التنفيذ التفصيلية

1. إنشاء مساعد داخلي موحد في `internal/orchestration/engine_executor.go` يغلف:
   - `submitWithCircuit(ctx, circuit, engine, timeout, cmd)` (فحص `circuit.Allow()`, تنفيذ `Submit` بمهلة، استدعاء `ReleaseProbe()` عند النتائج الغامضة).
   - `lookupStatusWithTimeout(ctx, engine, timeout, companyID, source, key)` (توحيد مهلة الاستعلام وتصنيف `InProgress` و`ErrStatusNotFound`).
2. استبدال الكود المكرر في `processor_engine.go` و`ufis_posting.go` بهذا المساعد الموحد.
3. توثيق خطة الإيقاف التدريجي لمسار `P2` في تعليق الحزمة تمهيداً لإزالته عند استكمال ترحيل جميع أنواع الأحداث إلى `UFIS`.

### خطة التراجع (Rollback)

- استعادة `processor_engine.go` و`ufis_posting.go` وحذف `engine_executor.go`.

---

## `P3-02` — التحقق من فهرسة القافلة، قواعد اللياقة الآلية، وتحديث التوثيق (`ARCH-007`, `ARCH-008`)

### خطوات التنفيذ التفصيلية

1. **توسيع قواعد اللياقة المعمارية:**
   - إضافة قاعدة في [architecture_boundaries_test.go](../../../../tests/contract/architecture_boundaries_test.go) تمنع استخدام `os.Getenv` أو `os.LookupEnv` في ملفات الإنتاج تحت `cmd/*` (لضمان مركزية التهيئة في `internal/config`).
2. **فحص أداء فهرسة القافلة (`ARCH-007`):**
   - في حال توفر قاعدة بيانات PostgreSQL اختبارية، تنفيذ `EXPLAIN (ANALYZE, BUFFERS)` لاستعلام `ClaimNext` الموجود في `lifecycle_store.go:41-64`، والتحقق من عدم وجود `Seq Scan` مكلف على `inbox_events`؛ وإذا لزم الأمر اقتراح فهرس جزئي في هجرة لاحقة بموافقة صريحة.
   - في حال عدم توفر PostgreSQL في بيئة التنفيذ، يُوثق الفحص كـ `NOT_RUN` مع السبب الصريح دون اختلاق نتائج.
3. **تحديث التوثيق المرجعي:**
   - تحديث `CURRENT_PROJECT_STATUS.md` ليعكس المراجعة الحديثة، وحالة الهجرات (`000017`)، وإغلاق نتائج `ARCHITECTURE_AUDIT_REPORT_AR.md`.

### خطة التراجع (Rollback)

- التراجع عن القاعدة المضافة في `architecture_boundaries_test.go` أو تعديلات التوثيق عبر `git`.
