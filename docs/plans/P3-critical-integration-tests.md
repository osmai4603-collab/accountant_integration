# تفاصيل المرحلة `P3` — اختبارات التكامل الحرجة (قبل أي توسع)

- **المرجع الرئيسي:** [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md)
- **هدف المرحلة:** إثبات سلامة «المسار العمودي الأول» فعلياً عبر 3 اختبارات إلزامية في `tests/e2e/` و`tests/integration/` قبل إضافة أي موصلات أو قدرات توسع (`P4`).
- **الاعتماد على المرحلة السابقة:** لا تبدأ أي مهمة في `P3` قبل اعتماد المرحلة `P2` رسمياً.

---

### `P3-01` — اختبار المسار الكامل (`E2E`): من `cmd/api` إلى ترحيل القيد في `accountant_engine`

- **المشكلة التي تحلها:** نجاح اختبارات الوحدة لكل حزمة منفردة لا يثبت تكامل الـ HTTP مع PostgreSQL مع `sdk.Engine` في التدفق الحقيقي.
- **الهدف الذي تحققه:** إثبات مرور حدث `commerce.sale.completed` موقّع بـ `HMAC-SHA256` عبر `cmd/api` $\to$ `inbox_events` $\to$ `cmd/worker` $\to$ `SDKGateway` $\to$ `accountant_engine` وظهور قيد مرحّل فعلي (`POSTED`).
- **نطاق المهمة:**
  - *داخل النطاق:* إنشاء `tests/e2e/sale_completed_e2e_test.go` مع تهيئة قاعدة التكامل وقاعدة المحرك (أو ذاكرة المحرك الاختبارية الموثقة حسب بيئة الاختبار) وتجهيز `connected_systems` و`mapping_configs` وبيانات الشركة/الدفتر في `MasterDataStore`.
  - *خارج النطاق:* تعديل منطق الإنتاج في `internal/*` (إلا إذا كشف الاختبار خللاً حقيقياً يُسجل ويُعالج وفق `CHG`).
- **خطوات التنفيذ:**
  1. تجهيز بيئة اختبار معزولة بـ `CompanyID` و`TenantID` مخصصين للاختبار.
  2. إرسال طلب HTTP `POST /v1/inbound/pos/events` بتوقيع `HMAC-SHA256` صالح والتحقق من رد `202 Accepted`.
  3. تشغيل دورة `Processor.ProcessOne` في `worker` والتحقق من تحول حالة الحدث في `inbox_events` إلى `POSTED` ووجود سجل في `engine_submissions` مع `engine_entry_id`.
- **الاعتماديات:** `P2` (معتمدة).
- **معايير القبول:**
  - [ ] اجتياز `go test -v ./tests/e2e/... -run TestSaleCompletedE2E` دون تخطي أو تخفيف لأي `Assertion`.
  - [ ] التحقق من تطابق المبلغ والعملة والأبعاد بين الحدث الموحد والقيد المرحّل في `accountant_engine`.
- **ملاحظة التوازي:** متوازية مع `P3-02` و`P3-03` بشرط استخدام `TenantID` و`CompanyID` فريدين وعدم مشاركة سجلات الاختبار.

---

### `P3-02` — اختبار منع التكرار الذري (`Idempotency`) عند الدخول وعند المحرك

- **المشكلة التي تحلها:** في الأنظمة المالية، تكرار إرسال الحدث نفسه أو إعادة المحاولة المتزامنة قد يخلق قيدين محاسبيين أو يتلف الحمولة عند اختلاف المحتوى.
- **الهدف الذي تحققه:** إثبات عمل آلية `Idempotency` في نقطتين: بوابة `Ingestion` (منع السجل المكرر وكشف `409 Conflict` عند اختلاف الحمولة)، وبوابة `EngineGateway / accountant_engine` (منع القيد المزدوج).
- **نطاق المهمة:**
  - *داخل النطاق:* إنشاء `tests/integration/idempotency_test.go`.
  - *خارج النطاق:* قدرات `Replay` الإدارية (تُختبر في `P4-02`).
- **خطوات التنفيذ:**
  1. إرسال الحدث نفسه مرتين متتاليتين (وبشكل متزامن عبر `goroutines`) بنفس `IdempotencyKey` والحمولة نفسها؛ التحقق من وجود صف واحد فقط في `inbox_events` وقيد واحد فقط في `accountant_engine`.
  2. إرسال طلب ثالث بنفس `IdempotencyKey` مع تغيير المبلغ في الحمولة؛ التحقق من الرفض الصريح (`409 Conflict` / `IDEMPOTENCY_PAYLOAD_MISMATCH`).
- **الاعتماديات:** `P2` (معتمدة).
- **معايير القبول:**
  - [ ] اجتياز `go test -v ./tests/integration/... -run TestIdempotency` بنجاح كامل.
  - [ ] إثبات وجود قيد محاسبي واحد فقط في `accountant_engine` رغم الإرسال المكرر والمتزامن.
- **ملاحظة التوازي:** مستقلة في ملفها مع بيانات عزل خاصة بها.

---

### `P3-03` — اختبار عزل المستأجرين (`Anti-BOLA`) وغموض النتيجة (`Timeout -> RECONCILIATION_REQUIRED -> GetStatus`)

- **المشكلة التي تحلها:** أخطر ثغرتين في التكامل المالي هما حقن حدث لشركة غير مخوّلة (`BOLA`)، وافتراض فشل أو نجاح طلب انقطعت نتيجته (`Timeout`) قبل التحقق من المحرك.
- **الهدف الذي تحققه:** إثبات رفض أي `company_id` غير مصرح به للمصدر، وإثبات انتقال الحدث عند غموض الرد إلى `RECONCILIATION_REQUIRED` ثم حسمه عبر `EngineGateway.GetStatus`.
- **نطاق المهمة:**
  - *داخل النطاق:* إنشاء `tests/integration/isolation_and_ambiguous_outcome_test.go`.
  - *خارج النطاق:* محرك `Retry` التلقائي (`P4-01`).
- **خطوات التنفيذ:**
  1. إرسال حدث يحمل في حمولته `company_id` تابعاً لشركة أخرى غير مربوطة بـ `source_system` في `connected_systems`؛ التحقق من رفضه فوراً (`UNAUTHORIZED_SOURCE_BINDING`) وعدم وصوله للمحرك.
  2. محاكاة انقطاع سياق التنفيذ (`context.DeadlineExceeded` / Timeout) أثناء/بعد `Submit` عبر Mock/Wrapper على المنفذ؛ التحقق من تحول الحالة إلى `RECONCILIATION_REQUIRED` (وليس `POSTED` ولا `ENGINE_REJECTED`).
  3. استدعاء `EngineGateway.GetStatus` لحسم النتيجة المؤكدة (`POSTED` أو `RETRYABLE_FAILURE`) والتحقق من عدم إعادة الإرسال العمياء.
- **الاعتماديات:** `P2` (معتمدة).
- **معايير القبول:**
  - [ ] اجتياز `go test -v ./tests/integration/... -run TestTenantIsolationAndAmbiguousOutcome`.
  - [ ] إثبات عدم إنشاء أي قيد في الشركة غير المخوّلة، وعدم إعلان `POSTED` قبل حسم `GetStatus`.
- **ملاحظة التوازي:** مستقلة في ملفها مع بيانات عزل خاصة بها.
