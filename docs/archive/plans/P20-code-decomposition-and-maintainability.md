# المرحلة `P20` — تفكيك الملفات الكبيرة وتحسين قابلية الصيانة

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الخطة الأم:** [production_hardening_and_scale_impl_plan.md](production_hardening_and_scale_impl_plan.md)
- **المهام:** `P20-01`، `P20-02`، `P20-03`
- **اعتماد المرحلة:** تتطلب اكتمال المرحلة `P18` واعتمادها قبل البدء.

---

## تفاصيل المهام

### `P20-01` — تفكيك `cmd/worker/main.go` إلى وحدات مسؤولة مفصولة

- **المشكلة التي تحلها:** يبلغ حجم [main.go](../../../cmd/worker/main.go) `735` سطراً، ويجمع تهيئة التبعيات، دورة حياة الخادم، حلقة تصريف `Outbox`، وجدولة `REST Pull` في ملف واحد، مما يصعّب القراءة والمراجعة والاختبار المعزول.
- **الهدف الذي تحققه:** فصل `cmd/worker` إلى ملفات صغيرة واضحة المسؤولية دون أي تغيير في السلوك الخارجي أو الإعدادات.
- **نطاق المهمة:** إعادة هيكلة داخلية ضمن حزمة `cmd/worker` فقط (`bootstrap.go`، `outbox_runner.go`، `pull_scheduler.go`، `main.go`) مع إبقاء ملفات `internal/` دون تعديل.
- **خطوات التنفيذ:**
  1. استخراج بناء التبعيات والتهيئة إلى `cmd/worker/bootstrap.go`.
  2. استخراج منطق معالجة وتصريف `Outbox` إلى `cmd/worker/outbox_runner.go`.
  3. استخراج جدولة ومزامنة موصلات `REST Pull` إلى `cmd/worker/pull_scheduler.go`.
  4. التحقق من أن كل ملف ناتج أقل من `300` سطر وأن جميع اختبارات `cmd/worker` و`tests/integration` تمر دون تعديل العقود.
- **الاعتماديات:** `P18` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] تقليص [main.go](../../../cmd/worker/main.go) إلى أقل من `200` سطر وكل ملف مستخرج إلى أقل من `300` سطر.
  - [x] نجاح `go vet ./...` و`go build ./...` و`go test -race -count=1 ./cmd/worker ./tests/integration`.
  - [x] عدم تغير أي متغير بيئة أو سلوك إقلاع أو إغلاق رشيق.

---

### `P20-02` — تفكيك ملفات الإدارة الكبيرة في `internal/admin`

- **المشكلة التي تحلها:** تتجاوز ثلاثة ملفات في `internal/admin` حاجز `470` سطراً: [handler.go](../../../internal/admin/handler.go) (`537`)، [ufis_handler.go](../../../internal/admin/ufis_http.go) (`508`)، و[connectors.go](../../../internal/admin/connectors_http.go) (`471`)، مما يزيد تعقيد الصيانة.
- **الهدف الذي تحققه:** تقسيم معالجات الإدارة ومفككات الطلب/الاستجابة والتحقق إلى ملفات متماسكة داخل `internal/admin` دون تغيير أي مسار HTTP أو عقد `OpenAPI`.
- **نطاق المهمة:** إعادة هيكلة داخلية في `internal/admin/` فقط مع الإبقاء على `openapi-admin.yaml` ومسارات HTTP كما هي.
- **خطوات التنفيذ:**
  1. فصل الترقيم والمؤشر ومساعدات الاستجابة/التدقيق عن [handler.go](../../../internal/admin/handler.go) إلى ملفات متخصصة (مثل `events_handler.go` و`cursor.go` و`http_helpers.go`).
  2. فصل نماذج الطلبات/الاستجابات والتحقق عن `ufis_handler.go` و`connectors.go`.
  3. التحقق من سلامة جميع اختبارات `internal/admin` و`cmd/admin`.
- **الاعتماديات:** `P18` (اكتمال جميع مهامها واعتماد المرحلة)، وتُنفذ تتابعياً بعد `P19-02`.
- **معايير القبول:**
  - [x] عدم تجاوز أي ملف إنتاجي في `internal/admin/` حد `350` سطراً.
  - [x] نجاح `go test -race -count=1 ./internal/admin ./cmd/admin` و`go vet ./...`.
  - [x] تطابق 100% مع مسارات واستجابات [openapi-admin.yaml](../../api/openapi-admin.yaml).
- **ملاحظة التوازي:** تشترك في [handler.go](../../../internal/admin/handler.go) مع `P19-02`؛ لذلك يجب تنفيذها بعد إغلاق `P19-02` ودمجها.

---

### `P20-03` — تفكيك مخازن PostgreSQL الكبيرة وبوابة المحرك (`ACL`)

- **المشكلة التي تحلها:** تجاوز حجم [connector_runtime_store.go](../../../internal/persistence/postgres/connectors/connector_runtime_store.go) (`517` سطراً)، و[rules_store.go](../../../internal/persistence/postgres/orchestration/rules_store.go) (`488` سطراً)، و[gateway.go](../../../internal/engine/gateway/gateway.go) (`470` سطراً) الحد المريح للصيانة والمراجعة.
- **الهدف الذي تحققه:** فصل الاستعلامات والتحويلات داخل كل حزمة إلى ملفات أصغر وأوضح مع الحفاظ الصارم على حدود `ACL` وعقود `Ports & Adapters`.
- **نطاق المهمة:** إعادة هيكلة داخلية ضمن `internal/persistence/postgres/` و`internal/engine/gateway/` فقط دون تعديل `internal/contracts` أو مخطط قاعدة البيانات.
- **خطوات التنفيذ:**
  1. تقسيم `connector_runtime_store.go` إلى ملفات للأسرار/التوكنات وملفات لحالة المزامنة ونقاط التحقق.
  2. تقسيم `rules_store.go` إلى تحميل/انتقاء القواعد وتخزين قرارات التقييم.
  3. تقسيم `gateway.go` إلى الترجمة (`translation.go`)، الإرسال والحالة (`gateway.go`)، ومعالجة الأخطاء.
  4. التحقق من بقاء `accountant_engine` محصوراً داخل `internal/engine/gateway/` و`cmd/worker/` فقط.
- **الاعتماديات:** `P18` (اكتمال جميع مهامها واعتماد المرحلة).
- **معايير القبول:**
  - [x] عدم تجاوز أي من الملفات المفككة `350` سطراً.
  - [x] نجاح `go test -race -count=1 ./internal/engine/gateway ./tests/contract ./internal/persistence/postgres` (مع `INTEGRATION_DB_DSN`).
  - [x] عدم إضافة أي استيراد جديد لـ `accountant_engine` خارج `internal/engine/gateway` و`cmd/worker`.
