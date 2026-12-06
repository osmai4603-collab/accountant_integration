# تفاصيل المرحلة `P2` — بناء «المسار العمودي الأول» (`MVP End-to-End`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **المرجع الرئيسي:** [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md)
- **هدف المرحلة:** تشغيل حدث اقتصادي واحد (`commerce.sale.completed`) من بوابة الاستقبال HTTP في `cmd/api` حتى ترحيل قيده في `accountant_engine` عبر `cmd/worker` و`SDKGateway`.
- **الاعتماد على المرحلة السابقة:** لا تبدأ أي مهمة في `P2` قبل اعتماد المرحلة `P1` رسمياً في [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md).
- **حالة المرحلة:** معتمدة بتاريخ 2026-12-02 بعد اجتياز بوابة البناء والاختبارات وفحص الحدود والمسار الطرفي. الأدلة في [P2-completion-report.md](../../ard/P2-completion-report.md).

---

### `P2-01` — الحافة والاستيعاب الدائم (`connectors` + `ingestion` + `postgres` + `cmd/api`)

- **المشكلة التي تحلها:** `cmd/api` يعيد حالياً `501 Not Implemented` على مسار `POST /v1/inbound/{connector}/events`، ولا يوجد تحقق توقيع `HMAC-SHA256` أو حفظ ذري في `inbox_events`.
- **الهدف الذي تحققه:** استقبال الحدث الخام، والتحقق التشفيري ثابت الزمن منه، وحفظه ذرياً في `inbox_events` مع قيد تفرد وبصمة حمولة، وإرجاع `202 Accepted`.
- **نطاق المهمة:**
  - *داخل النطاق:*
    - `internal/connectors`: قراءة البايتات الخام قبل التحليل، التحقق من `HMAC-SHA256` (`subtle.ConstantTimeCompare`) ونافذة الطابع الزمني (3–5 دقائق)، وتغليف `RawInboundMessage`.
    - `internal/ingestion`: تعريف `InboundPort` و`InboxStore`، حساب `PayloadDigest` (SHA-256)، توليد `InternalEventID` و`CorrelationID`، ومعالجة التكرار (`202` لنفس البصمة، `409` لتعارض البصمة).
    - `internal/persistence/postgres/inbox_store.go`: تنفيذ `InboxStore` باستخدام `jackc/pgx/v5` (تُضاف إلى `go.mod`).
    - `cmd/api/main.go`: ربط المسار الفعلي و`/v1/health/ready` بفحص قاعدة التكامل.
  - *خارج النطاق:* التطبيع، التحقق الاقتصادي، أو استيراد `accountant_engine`.
- **خطوات التنفيذ:**
  1. إضافة `github.com/jackc/pgx/v5` إلى `go.mod` وتشغيل `go mod tidy`.
  2. تنفيذ `internal/connectors` (`WebhookVerifier` + `RawInboundMessage`) مع اختبارات وحدة للتوقيع والنافذة الزمنية.
  3. تنفيذ `internal/ingestion` (`Service` + `InboxStore` interface) مع اختبارات وحدة بـ Mock Store.
  4. تنفيذ `internal/persistence/postgres/inbox_store.go` (إدراج ذري + كشف `UniqueViolation`).
  5. ربط `cmd/api/main.go` والتحقق من عدم استيراده لـ `accounting_engine`.
- **الاعتماديات:** `P1` (معتمدة).
- **معايير القبول:**
  - [x] رفض الطلبات ذات التوقيع الخاطئ أو منتهية المهلة بـ `401`/`400` قبل الوصول لـ `Inbox`.
  - [x] إرجاع `202 Accepted` فقط بعد الحفظ الدائم في `inbox_events`، و`409 Conflict` عند تكرار `IdempotencyKey` بحمولة مختلفة.
  - [x] إثبات خلو `cmd/api` من استيراد `accounting_engine` عبر `go list`.
- **ملاحظة التوازي:** تملك `P2-01` حق تعديل `go.mod` وإضافة `pgx/v5`. يجب تنسيق `P2-03` معها قبل لمس `internal/persistence/postgres/`.

---

### `P2-02` — التطبيع والتحقق الاقتصادي لحدث `commerce.sale.completed` (`normalization` + `validation`)

- **المشكلة التي تحلها:** حزم `internal/normalization` و`internal/validation` فارغة حالياً ولا تملك محوّلاً أو قواعد اتزان اقتصادي.
- **الهدف الذي تحققه:** ترجمة الحمولة الخام لحدث `commerce.sale.completed` إلى `contracts.EconomicEvent` مع حفظ الأنساب، ثم التحقق الشكلي والحسابي من اتزان البنود والضرائب والإجماليات بنمط `Notification Pattern`.
- **نطاق المهمة:**
  - *داخل النطاق:*
    - `internal/normalization`: واجهة `Normalizer`، سجل محوّلات مفهرس بـ `(source_system, event_type, schema_version)`، ومحوّل `commerce.sale.completed` يحول المبالغ عبر `contracts.NewMoney` دون أي `float`.
    - `internal/validation`: واجهة `Validator`، تجميع جميع الأخطاء في `ValidationReport` (`RFC 9457` + `JSON Pointer`) دون تعديل الحمولة، وفحص معادلات `EN 16931` (`Subtotal`, `Discount`, `Tax`, `Total`).
  - *خارج النطاق:* فحص أرصدة الحسابات أو الفترات المحاسبية أو الاتصال بالشبكة/المحرك.
- **خطوات التنفيذ:**
  1. تنفيذ `internal/normalization` وإرجاع خطأ مصنف صريح (`MISSING_TRANSFORMER` / `UNSUPPORTED_CONTRACT_VERSION`) عند غياب المحوّل.
  2. تنفيذ `internal/validation` بفحص تركيبي أولاً ثم حسابي/دلالي، وتجميع كل المخالفات في تمريرة واحدة.
  3. كتابة اختبارات وحدة حتمية لكلا الحزمتين (تشمل حالة نجاح، وغياب محوّل، وعدم اتزان إجمالي).
- **الاعتماديات:** `P1` (معتمدة).
- **معايير القبول:**
  - [x] نجاح اختبارات الوحدة لـ `normalization` و`validation` بنسبة 100%.
  - [x] إثبات تجميع عدة أخطاء في تقرير واحد (`Notification Pattern`) دون تعديل `EconomicEvent` أو الحمولة الخام.
- **ملاحظة التوازي:** مستقلة تماماً عن `P2-01` و`P2-03`؛ لا تلمس `go.mod` ولا `postgres`.

---

### `P2-03` — الهوية والتوجيه والربط المؤرخ (`identity` + `routing` + `mapping`)

- **المشكلة التي تحلها:** لا توجد آلية لحل `(TenantID, CompanyID, LedgerID)` من مصدر موثوق (منع `BOLA`) ولا ربط مؤرخ (`Effective-Dated Crosswalk`) يجهز `gateway.EngineCommand` عبر مسار `JournalDraft`.
- **الهدف الذي تحققه:** التحقق من أهلية المصدر للشركة والدفتر من `connected_systems`، واختيار مسار المعالجة، وتطبيق خريطة `mapping_configs` السارية في `EffectiveAt` مع تثبيت نسختها وإنتاج `gateway.EngineCommand`.
- **نطاق المهمة:**
  - *داخل النطاق:*
    - `internal/identity`: حل `TenantContext` والتحقق من أهلية `source_system` على `company_id` (رفض `UNAUTHORIZED_SOURCE_BINDING` عند التضارب).
    - `internal/routing`: اختيار `ProcessingRoute` (`JournalDraft` path لـ `commerce.sale.completed`).
    - `internal/mapping`: تطبيق قواعد `mapping_configs` وفق `effective_from <= EffectiveAt < effective_to` وتثبيت `(mapping_id, version)` وبناء `gateway.EngineCommand` (`DraftLine` متزنة مع الأبعاد والعملة).
    - `internal/persistence/postgres/orchestration/mapping_store.go`: استعلام `connected_systems` و`mapping_configs`.
  - *خارج النطاق:* تعديل `internal/engine/gateway/gateway.go` أو إنشاء سياسات محاسبية بديلة.
- **خطوات التنفيذ:**
  1. تعريف منافذ `IdentityResolver`, `RouteSelector`, `MappingStore` داخل حزم المجال.
  2. تنفيذ منطق التحقق من الأهلية (رفض أي `company_id` قادم من الحمولة إذا لم يطابق `connected_systems`).
  3. تنفيذ `MappingStore` في `postgres` مع اختبار وحدة للمنطق المؤرخ (`Effectivity`) وتثبيت النسخة.
- **الاعتماديات:** `P1` (معتمدة)؛ والتنسيق مع `P2-01` على `go.mod`.
- **معايير القبول:**
  - [x] رفض أي حدث لشركة غير مخوّل بها المصدر (`UNAUTHORIZED_SOURCE_BINDING`).
  - [x] إنتاج `gateway.EngineCommand` متوازن البنود (`FunctionalDebit == FunctionalCredit`) مع تثبيت نسخة الخريطة المستخدمة.
- **ملاحظة التوازي:** تشترك مع `P2-01` في `internal/persistence/postgres/`؛ تُنفذ ملفاتها في `mapping_store.go` مستقلة عن `inbox_store.go` بعد إضافة `pgx/v5` في `P2-01`.

---

### `P2-04` — منسق دورة الحياة وعامل التشغيل (`orchestration` + `postgres` + `cmd/worker`)

- **المشكلة التي تحلها:** `cmd/worker/main.go` حالياً حلقة فارغة (`no-op`) ولا يسحب الأحداث من `inbox_events` ولا ينسق خطوات المعالجة نحو `SDKGateway`.
- **الهدف الذي تحققه:** تشغيل `ProcessOne` في `internal/orchestration` بسحب غير حاجز (`SKIP LOCKED`) مع `Lease + FencingToken + CAS` و`Sequential Convoy`، وتسليم الأمر إلى `SDKGateway.Submit` وتحديث الحالة بالنتيجة المؤكدة فقط.
- **نطاق المهمة:**
  - *داخل النطاق:*
    - `internal/orchestration`: منافذ `LifecycleStore` و`Processor` (استدعاء `Normalizer -> Validator -> Mapper -> EngineGateway`).
    - `internal/persistence/postgres/ingestion/lifecycle_store.go`: تنفيذ `ClaimNext` (`FOR UPDATE SKIP LOCKED` + قيد `Sequential Convoy` على `ordering_key` + منح `fencing_token` و`lease_until`) و`Transition` (`WHERE event_id = $1 AND status = $2 AND version = $3 AND fencing_token = $4`).
    - `cmd/worker/main.go`: تهيئة قاعدتي التكامل والمحرك، وبناء `sdk.Engine` و`SDKGateway` وتشغيل عامل التنسيق.
  - *خارج النطاق:* جدولة `Full Jitter Retry` و`DLQ` و`Outbox` (تُؤجّل إلى `P4`).
- **خطوات التنفيذ:**
  1. تعريف منافذ `orchestration` وتنفيذ `Processor.ProcessOne` باستخدام `contracts.ValidateTransition`.
  2. تنفيذ `lifecycle_store.go` مع `SKIP LOCKED` و`FencingToken` و`CAS`.
  3. كتابة اختبارات وحدة لـ `Processor` تغطي: نجاح الترحيل (`POSTED`)، فشل التحقق (`TERMINAL_FAILED`)، وغموض الرد (`RECONCILIATION_REQUIRED`).
  4. ربط `cmd/worker/main.go` والتحقق من `go build ./...`.
- **الاعتماديات:** `P2-01`، `P2-02`، `P2-03`.
- **معايير القبول:**
  - [x] نجاح `go build ./...` لجميع الثنائيات (`cmd/api`, `cmd/worker`, `cmd/admin`).
  - [x] إثبات رفض أي تحديث حالة يحمل `fencing_token` أو `version` قديماً.
  - [x] عدم انتقال أي حدث إلى `POSTED` دون رد مؤكد من `SDKGateway`.

---

## سجل الإكمال

اكتملت المهام `P2-01` إلى `P2-04`، وتوجد أدلة التنفيذ والاختبار لكل مهمة في تقارير [ARD-P2-01.md](../../ard/ARD-P2-01.md)، [ARD-P2-02.md](../../ard/ARD-P2-02.md)، [ARD-P2-03.md](../../ard/ARD-P2-03.md)، و[ARD-P2-04.md](../../ard/ARD-P2-04.md). اجتاز المسار الطرفي اختباراً ينشئ طلب webhook موقّعاً عبر معالج API، ويحفظه في PostgreSQL، ثم يعالجه `Processor` ويثبته عبر SDK الحقيقي في محرك PostgreSQL. لم تُنفذ عناصر `P3` أو `P4` ضمن هذه المرحلة.

### التوازي المنفذ والآمن

يمكن بدء `P2-01` و`P2-02` و`P2-03` بالتوازي بعد اعتماد `P1` إذا فُصلت ملكية الملفات. `P2-02` مستقلة كلياً. تملك `P2-01` تعديل `go.mod` و`inbox_store.go`، بينما يمكن تطوير منطق `P2-03` في حزم الهوية والتوجيه والربط بالتوازي، ويُنسق ملف `mapping_store.go` منفصلاً بعد توفر `pgx/v5`. تبدأ `P2-04` بعد إغلاق المهام الثلاث؛ فلا يوجد توازٍ آمن بينها وبين مكونات المعالجة التي تعتمد عليها.
