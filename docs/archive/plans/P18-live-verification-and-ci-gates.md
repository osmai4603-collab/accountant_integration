# المرحلة `P18` — إغلاق بوابات التحقق الحي و`CI` والحاويات واعتماد `P17`

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الخطة الأم:** [production_hardening_and_scale_impl_plan.md](production_hardening_and_scale_impl_plan.md)
- **المهام:** `P18-01`، `P18-02`، `P18-03`، `P18-04`
- **اعتماد المرحلة:** لا تعتمد على مراحل سابقة من هذه الخطة؛ تبدأ مباشرةً على خط الأساس `37bbd30`.

---

## تفاصيل المهام

### `P18-01` — توحيد تنسيق الشيفرة وتعزيز بوابات `CI`

- **المشكلة التي تحلها:** ملف [sale_completed_e2e_test.go](../../../tests/e2e/sale_completed_e2e_test.go) غير منسق وفق `gofmt`، كما أن [ci.yml](../../../.github/workflows/ci.yml) لا يشغّل صراحةً `gofmt` ولا `./tests/e2e` ولا التحقق الآلي من مواصفات `OpenAPI`.
- **الهدف الذي تحققه:** ضمان نظافة التنسيق على كامل المستودع، وتغطية `E2E` و`OpenAPI` و`gofmt` تلقائياً في كل تشغيل `CI`.
- **نطاق المهمة:** يشمل تنسيق [sale_completed_e2e_test.go](../../../tests/e2e/sale_completed_e2e_test.go) وتحديث [ci.yml](../../../.github/workflows/ci.yml) فقط؛ لا يشمل تعديل منطق الإنتاج أو الاختبارات.
- **خطوات التنفيذ:**
  1. تشغيل `gofmt -w tests/e2e/sale_completed_e2e_test.go` والتحقق من خلو مخرجات `gofmt -l cmd internal tests`.
  2. إضافة خطوة فحص `gofmt -l cmd internal tests` في [ci.yml](../../../.github/workflows/ci.yml) تفشل عند وجود أي ملف غير منسق.
  3. توسيع خطوة اختبارات التكامل الحية في `ci.yml` لتشمل `./tests/e2e` بجانب `./tests/integration` و`./internal/persistence/postgres`.
  4. إضافة خطوة تحقق لمواصفتي [openapi-admin.yaml](../../api/openapi-admin.yaml) و[openapi-inbound.yaml](../../api/openapi-inbound.yaml).
- **الاعتماديات:** لا شيء.
- **معايير القبول:**
  - [ ] مخرجات `gofmt -l cmd internal tests` فارغة تماماً.
  - [ ] نجاح `git diff --check` و`go vet ./...` و`go test -race -count=1 ./...`.
  - [ ] توثيق خطوات `gofmt` و`./tests/e2e` و`OpenAPI` في [ci.yml](../../../.github/workflows/ci.yml).

---

### `P18-02` — التحقق الحي لاختبارات PostgreSQL و`E2E` (`GAP-004`)

- **المشكلة التي تحلها:** تعطل التحقق المحلي من `32` اختباراً في `internal/persistence/postgres`، و`15` اختباراً في `tests/integration`، و`TestSaleCompletedE2E`، و`TestP2VerticalSlicePostsSignedSaleThroughSDK` لغياب `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` في بيئة التدقيق (`GAP-004`).
- **الهدف الذي تحققه:** إثبات صحة المعاملات، الأقفال، `Outbox`، `UFIS`، `P17-01`، `P17-02`، ومسار `E2E` على PostgreSQL حي بعد التزام `37bbd30`.
- **نطاق المهمة:** تهيئة قواعد اختبار PostgreSQL معزولة، تطبيق الهجرات `000001`–`000012`، وتشغيل الحزم الحية دون تعديل الشيفرة الإنتاجية.
- **خطوات التنفيذ:**
  1. توفير قاعدتي اختبار معزولتين وتعيين `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`.
  2. تطبيق الهجرات والتحقق من اختبارات الترجيع (`TestP4MigrationRollsBackAndReappliesCleanly` و`TestP5MigrationRollsBackAndReappliesCleanly`).
  3. تشغيل `go test -race -count=1 ./internal/persistence/postgres ./cmd/api ./tests/integration ./tests/e2e` والتحقق من عدم تخطي أي اختبار وظيفي (عدا اختبارات `Soak` الاختيارية التي تغطيها `P18-03`).
- **الاعتماديات:** `P18-01`.
- **معايير القبول:**
  - [ ] نجاح 100% من اختبارات `internal/persistence/postgres` دون `SKIP`.
  - [ ] نجاح `TestP2VerticalSlicePostsSignedSaleThroughSDK` و`TestSaleCompletedE2E` دون `SKIP`.
  - [ ] نجاح اختبارات التكامل غير التحملية في `tests/integration` دون `SKIP` مع توثيق السجل الكامل في `ARD-P18-02`.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P18-03` شريطة عزل قواعد بيانات الاختبار لكل مهمة.

---

### `P18-03` — التحقق من اختبار التحمل `Soak` والحاويات وفحص الثغرات (`GAP-005` و`GAP-006`)

- **المشكلة التي تحلها:** لم يُتحقق على النسخة النهائية بعد `P17` من اختبار التحمل متعدد العمال (`GAP-005`) ولا من بناء وتشغيل صور Docker وفحص `govulncheck` ونتيجة `CI` البعيد (`GAP-006`).
- **الهدف الذي تحققه:** إثبات الاستقرار تحت الحمل طويل الأمد (`>= 10,000` حدث)، وسلامة صور الحاويات غير الجذرية، وخلو التبعيات من الثغرات المعروفة.
- **نطاق المهمة:** تشغيل أوامر `Soak` و`make docker-build && make docker-smoke` و`govulncheck ./...` ومتابعة تشغيل `CI` البعيد؛ لا يشمل تعديل كود التطبيق.
- **خطوات التنفيذ:**
  1. تشغيل `P15_SOAK_EVENTS=10000 go test -count=1 -run TestP15SoakOutboxMultiWorker -v ./tests/integration -timeout 40m` و`TestP13SoakPostingPath` وتوثيق معدلات الذاكرة والروتينات وعدم تكرار القيود.
  2. تشغيل `make docker-build && make docker-smoke` للصور الثلاث (`api`، `worker`، `admin`).
  3. تشغيل `govulncheck ./...` والتأكد من خلو النتائج من ثغرات حرجة أو عالية.
  4. التحقق من نجاح تشغيل `GitHub Actions` (`ci.yml`) على الالتزام النهائي.
- **الاعتماديات:** `P18-01`.
- **معايير القبول:**
  - [ ] نجاح `TestP15SoakOutboxMultiWorker` بحمل لا يقل عن `10,000` حدث مع `0` قيود مكررة و`0` رسائل `DLQ` وتصريف `100%` من `Outbox`.
  - [ ] نجاح `make docker-build` و`make docker-smoke` للخدمات الثلاث.
  - [ ] نجاح `govulncheck ./...` ونجاح تشغيل `CI` البعيد.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P18-02` عند عزل قاعدة بيانات الـ `Soak` عن قاعدة اختبارات التكامل السريعة.

---

### `P18-04` — استكمال الاعتماد الرسمي للمرحلة `P17` وتحديث حالة المشروع

- **المشكلة التي تحلها:** لا تزال المرحلة `P17` مسجلة كـ `غير معتمدة` في [post_evaluation_remediation_impl_plan.md](post_evaluation_remediation_impl_plan.md)، كما تبقى الفجوات `GAP-004`–`GAP-006` مفتوحة في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md).
- **الهدف الذي تحققه:** إغلاق دورة الحوكمة للمرحلة `P17` بأدلة محققة على آخر التزام، وتحديث حالة المشروع بدقة.
- **نطاق المهمة:** تحديث الوثائق المرجعية للحالة واعتماد المراحل فقط بعد تسلم تقارير `ARD-P18-02` و`ARD-P18-03`.
- **خطوات التنفيذ:**
  1. التحقق من اكتمال تقارير `ARD-P18-01`..`ARD-P18-03` ومطابقة نتائجها.
  2. تحديث سجل اعتماد المراحل في [post_evaluation_remediation_impl_plan.md](post_evaluation_remediation_impl_plan.md) لاعتماد `P17`.
  3. تحديث [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) لإغلاق `GAP-004`–`GAP-006` وعكس النتائج المحدثة.
- **الاعتماديات:** `P18-02`، `P18-03`.
- **معايير القبول:**
  - [ ] تسجيل اعتماد `P17` في [post_evaluation_remediation_impl_plan.md](post_evaluation_remediation_impl_plan.md) مع إرفاق الأدلة.
  - [ ] تحديث [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) والتحقق من قابلية نقل الروابط عبر `markdown-portability`.
