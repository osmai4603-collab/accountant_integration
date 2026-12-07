# المرحلة `P16` — تعزيز العزل المعماري وتغطية الاختبارات وتوثيق العقود وتفكيك التعقيد

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الخطة الأم:** [post_evaluation_remediation_impl_plan.md](post_evaluation_remediation_impl_plan.md)
- **المهام:** `P16-01`، `P16-02`، `P16-03`، `P16-04`
- **اعتماد المرحلة:** تتطلب اكتمال المرحلة `P14` واعتمادها قبل البدء.

---

## `P16-01` — فك ارتباط `cmd/admin` المباشر بـ `accounting_engine/storage/postgres`

- **المشكلة التي تحلها:** يستورد [main.go](../../../cmd/admin/main.go#L22) حزمة `accounting_engine/storage/postgres` ويتصل مباشرة بـ `ENGINE_DB_DSN` لقراءة حالة Idempotency من المحرك، مما يكسر العزل النظيف لـ Control Plane ويجعله معتمداً على مخطط قاعدة بيانات المحرك.
- **الهدف الذي تحققه:** حصر أي تعامل مع حزم المحرك أو مخزنه داخل `internal/engine/gateway` (أو عبر جدول الحالة المزامَن في قاعدة التكامل)، وإزالة استيراد `accounting_engine/storage/postgres` من `cmd/admin`.
- **نطاق المهمة:** يشمل `cmd/admin/main.go`، `internal/engine/gateway/`، و`internal/reliability/replay.go` عند الحاجة. لا يشمل تغيير سلوك واجهات `/admin/v1/*`.
- **خطوات التنفيذ:**
  1. مراجعة اعتماد `reliability.ReplayService` على `StatusReader` في `cmd/admin/main.go` و`internal/engine/gateway`.
  2. نقل تهيئة مزود القراءة أو تغليف الوصول إلى حالة المحرك داخل `internal/engine/gateway` (أو الاعتماد على منفذ `IdempotencyStatusReader` المعرف في بوابة المحرك دون استيراد `storage/postgres` في `cmd/admin`).
  3. تحديث `cmd/admin/main.go` للتحقق من خلوه من أي استيراد مباشر لـ `accounting_engine/*`.
  4. التحقق من عمل `Replay` وفحص الحالة عبر الاختبارات.
- **الاعتماديات:** `P14` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] خلو `cmd/admin/` بالكامل من أي استيراد لحزم `accounting_engine/*`.
  - [x] استمرار عمل مسار `POST /admin/v1/events/{id}/replay` وفحص حالة المحرك بنجاح.
  - [x] نجاح `go build ./...` و`go test -race ./...`.
- **ملاحظة التنفيذ:** نُقلت قراءة حالة المحرك لاحقاً ضمن `ARCH-001` إلى [statusclient.go](../../../internal/engine/statusclient/statusclient.go) عبر نقطة داخلية في `cmd/worker`؛ لم يعد `cmd/admin` يستورد `internal/engine/gateway` أو يتصل بقاعدة المحرك. الأدلة في [ARD-P16-01.md](../../ard/ARD-P16-01.md).
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P15-03` و`P16-03` و`P16-04`.

---

### `P16-02` — إضافة اختبارات `cmd/admin` وتفعيل حزمة `tests/contract`

- **المشكلة التي تحلها:** حزمة `cmd/admin` لا تحتوي على أي ملفات اختبار، ومجلد `tests/contract` فارغ (`[no test files]`) رغم دوره الحاسم في التحقق من العقود مع المحرك والأنظمة المصدرية.
- **الهدف الذي تحققه:** إنشاء اختبارات شاملة لـ `cmd/admin` (التشغيل، الصلاحيات، فصل المهام SoD، وBOLA) وتفعيل اختبارات العقود الآلية في `tests/contract`.
- **نطاق المهمة:** يشمل إنشاء ملفات `*_test.go` في `cmd/admin/` و`tests/contract/`. لا يشمل تعديل منطق الأعمال الأساسي.
- **خطوات التنفيذ:**
  1. إنشاء `cmd/admin/main_test.go` لاختبار تهيئة الخادم، نقاط الصحة، رفض التوكنات غير الصالحة أو المتعارضة (`SoD`)، ورفض الوصول غير المصرح به لشركة أخرى (`BOLA`).
  2. إنشاء اختبارات عقود في `tests/contract/` تتحقق من توافق `EventEnvelope` و`EconomicEvent` و6 أنواع أحداث `UFIS` المسجلة مع محولات التطبيع (`Normalization`) وبوابة المحرك (`EngineGateway`).
  3. تشغيل `go test -race -count=1 ./cmd/admin ./tests/contract`.
- **الاعتماديات:** `P16-01`.
- **معايير القبول:**
  - [x] عدم ظهور `[no test files]` لحزمتي `cmd/admin` و`tests/contract` عند تشغيل `go test ./...`.
  - [x] تغطية حالات SoD وBOLA وتهيئة `cmd/admin` في الاختبارات.
  - [x] تغطية عقود الأحداث الـ 6 المسجلة وعقد `EngineGateway` في `tests/contract`.
- **ملاحظة التنفيذ:** أُنشئ [main_test.go](../../../cmd/admin/main_test.go) لاختبار رفض تهيئة `cmd/admin` عند نقص DSNs أو قصر سرّ HMAC أو فشل تهيئة محرك الحالة، ودورة حياة `/livez` و`/readyz` و`/startupz`، ورفض التوكنات المفقودة/غير الصالحة/المتعارضة (SoD)، وحظر شركة أخرى (BOLA). وأُنشئ في `tests/contract/` اختبار عقد `EventEnvelope` و`EconomicEvent` والأنواع الستة المسجلة عبر محول التطبيع، وعقد `EngineGateway` (`Submit` و`GetStatus` و`HealthCheck`). الأدلة في [ARD-P16-02.md](../../ard/ARD-P16-02.md).

---

### `P16-03` — نشر مواصفات `OpenAPI 3.x` لواجهتي `cmd/api` و`cmd/admin`

- **المشكلة التي تحلها:** رغم جودة التوثيق المعماري العربي، لا توجد مواصفة `OpenAPI` آلية موحدة توثق المسارات والمدخلات والمخرجات ورموز الأخطاء للأنظمة المتكاملة والمشغلين.
- **الهدف الذي تحققه:** إنشاء ملفات `OpenAPI 3.0/3.1` دقيقة ومطابقة للشيفرة الفعلية لكل من `Data Plane` (`cmd/api`) و`Control Plane` (`cmd/admin`).
- **نطاق المهمة:** يشمل إنشاء ملفات المواصفة داخل `docs/api/` (مثل `openapi-inbound.yaml` و`openapi-admin.yaml`) والتحقق من صحتها نحوياً. لا يشمل توليد كود تلقائي يغير المعالجات الحالية.
- **خطوات التنفيذ:**
  1. جرد كافة المسارات، الترويسات (`X-Webhook-Timestamp`، `X-Webhook-Signature`، `Idempotency-Key`، `traceparent`، `Authorization`)، وأجسام الطلبات والاستجابات من `cmd/api/main.go` و`internal/admin/*.go`.
  2. كتابة مواصفتي `docs/api/openapi-inbound.yaml` و`docs/api/openapi-admin.yaml`.
  3. التحقق من صحة الملفين باستخدام مدقق قياسي (مثل `openapi` validator أو أداة YAML/OpenAPI في CI).
- **الاعتماديات:** `P14` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] وجود ملفات OpenAPI صالحة في `docs/api/` تغطي 100% من مسارات `cmd/api` و`cmd/admin`.
  - [x] مطابقة أمثلة الطلبات ورموز الحالة (`202`، `400`، `401`، `403`، `409`، `503`) للتنفيذ الفعلي في الكود.
- **ملاحظة التنفيذ:** أُنشئت [openapi-inbound.yaml](../../api/openapi-inbound.yaml) (6 عمليات) و[openapi-admin.yaml](../../api/openapi-admin.yaml) (25 عملية) بصيغة `OpenAPI 3.0.3`، ووُلّدت من جرد فعلي لمسارات `cmd/api/main.go` و`cmd/admin/main.go` و`internal/admin/*.go`. تحقق المدقق القياسي `openapi-spec-validator 0.9.0` من الملفين، وأكد فحص جرد آلي عدم وجود مسارات ناقصة أو زائدة. الأدلة في [ARD-P16-03.md](../../ard/ARD-P16-03.md).
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P15-03` و`P16-01` و`P16-04`.

---

### `P16-04` — تفكيك الملفات المتضخمة إلى وحدات أصغر

- **المشكلة التي تحلها:** تركز ملفات مثل [ufis_processor.go](../../../internal/orchestration/ufis_processor.go) (638 سطراً)، [rules.go](../../../internal/rules/rules.go) (625 سطراً)، و[reconciliation.go](../../../internal/reconciliation/reconciliation.go) (523 سطراً) مسؤوليات متعددة في ملف واحد، مما يصعّب القراءة والصيانة والمراجعة.
- **الهدف الذي تحققه:** إعادة تنظيم هذه الحزم داخلياً إلى ملفات أصغر ذات مسؤولية واضحة دون تغيير أي واجهات عامة (`Exported APIs`) أو سلوك وظيفي.
- **نطاق المهمة:** يشمل إعادة التنظيم الداخلي داخل `internal/orchestration/`، `internal/rules/`، و`internal/reconciliation/` فقط. يُحظر تغيير `internal/contracts` أو تغيير السلوك المحاسبي.
- **خطوات التنفيذ:**
  1. تقسيم `ufis_processor.go` إلى ملفات متماسكة (مثل: التحضير والاشتقاق، الترحيل والتعويض، وإدارة الحالة/الأخطاء).
  2. تقسيم `rules.go` و`reconciliation.go` بالمثل إلى ملفات ذات مسؤولية واحدة.
  3. تشغيل كامل حزمة الاختبارات `go test -race -count=1 ./...` لضمان عدم حدوث أي انحدار.
- **الاعتماديات:** `P14` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] انخفاض حجم كل ملف في الحزم المستهدفة إلى ما دون 300–350 سطراً مع وضوح تقسيم المسؤوليات.
  - [x] عدم تغيير أي توقيع دالة عامة أو ثابت محاسبي.
  - [x] نجاح `go test -race -count=1 ./...` دون تعديل أو إضعاف أي اختبار قائم.
- **ملاحظة التوازي:** يمكن تنفيذها بالتوازي مع `P15-03` و`P16-01` و`P16-03`.
- **ملاحظة التنفيذ:** قُسّمت الملفات الثلاثة المتضخمة إلى وحدات متماسكة: `ufis_processor.go` (+ `ufis_groups.go`، `ufis_posting.go`، `ufis_helpers.go`)، و`rules.go` (+ `rule.go`، `knowledge_release.go`، `evaluation.go`، `service.go`، `no_impact.go`)، و`reconciliation.go` (+ `types.go`، `reconcile.go`، `discrepancy.go`، `posting_lines.go`). كما قُسّم `processor.go` إلى `processor.go` + `processor_engine.go`. تحقق عدم تغيّر واجهات الحزم المصدرة بمقارنة `go doc -all` مع `HEAD`. التفاصيل في [ARD-P16-04.md](../../ard/ARD-P16-04.md).
