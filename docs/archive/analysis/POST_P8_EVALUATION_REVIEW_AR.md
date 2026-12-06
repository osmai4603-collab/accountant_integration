# مراجعة وتحديث تقييم مشروع `accountant_integration` بعد تنفيذ المراحل `P5`–`P8`

> [!NOTE] وثيقة تاريخية مؤرشفة
> هذه الوثيقة لقطة تحليلية/تقييمية تاريخية. الحالة التنفيذية المعتمدة الحالية موثقة في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md). للتقييم الأحدث راجع [PROJECT_EVALUATION_P21_AR.md](../../analysis/evaluation/PROJECT_EVALUATION_P21_AR.md) عند الحاجة.

- **تاريخ المراجعة:** 2026-12-03
- **النطاق:** مقارنة نتائج التقييم السابق (الذي أُجري على حالة `P1`–`P4`) بالوضع الفعلي للشيفرة المصدرية والوثائق والاختبارات بعد إتمام واعتماد المراحل `P5` و`P6` و`P7` و`P8` (`UFIS`).
- **المرجعية:** تم التحقق مباشرة من الملفات المصدرية في `internal/` و`cmd/` و`migrations/` و`tests/` و`go.mod`، ومن تقارير الإغلاق في [docs/ard/](../../ard/) وخطط التنفيذ في [docs/plans/](../plans/).

---

## 1. الخلاصة التنفيذية

كان التقييم السابق دقيقاً وموضوعياً بالنسبة لنسخة `P1`–`P4`؛ فقد التقط نقاط القوة المعمارية الحقيقية (فصل `Data Plane / Processing Plane / Control Plane`، وطبقة `SDKGateway`، والنموذج الاقتصادي الموحد، وآليات الاعتمادية) وحدّد الفجوات القائمة آنذاك.

لكن بعد تنفيذ المراحل **`P5`–`P8`**، **تغيّر الوضع الداخلي للمشروع جوهرياً** في طبقة المعالجة المالية والحوكمة والمطابقة، بينما **بقيت فجوات الحدود الخارجية والأمن والتشغيل قائمة** كما هي:

1. **ما أُغلق أو تطوّر جذرياً في `P5`–`P8`:**
   - الانتقال من مسار `1-to-1` الخطي إلى معمارية **UFIS (`0 / 1 / N`)** عبر عقود `DerivedFinancialEvent` و`DerivationDecision`، ومحرك الاشتقاق (`internal/derivation`)، ومحرك القواعد المالية المفصول عن الحسابات (`internal/rules`)، والربط المشتق متعدد القيود (`internal/mapping/derived.go`)، ومنسق المعالجة (`internal/orchestration/ufis_processor.go`).
   - إضافة حوكمة وإدارة إصدارات القواعد وخرائط الربط (`Immutable Versioning` + `SoD` + `Append-Only Audit`) في `cmd/admin` و`internal/admin/ufis_handler.go`.
   - ترقية المطابقة الثلاثية (`3-Way Reconciliation`) في `internal/reconciliation/reconciliation.go` لدعم `1-to-0` و`1-to-N` واكتشاف النقص الجزئي (`PARTIAL_N_EVENT_MISMATCH`) وحالات عدم الأثر غير الموثقة (`UNSUBSTANTIATED_NO_IMPACT`).
   - توسيع الاختبارات من `30` إلى `44` ملف `*_test.go`، وتشغيل حزمة الاختبارات بنجاح على `Go 1.26.3`.

2. **ما بقي قائماً دون تغيير (فجوات مفتوحة بعد `P8`):**
   - **بوابة الدخول للأحداث (`Normalization` / `Validation` / `Routing`)** ما زالت مقيدة بحدث `pos / commerce.sale.completed / 1.0` فقط.
   - **منظومة الموصلات (`Connector Framework`)** ما زالت تقتصر على استقبال Webhook في `internal/connectors/webhook.go` دون Pull أو Batch أو OAuth2 أو مزامنة مجدولة.
   - **قيد العملة الواحدة وسعر الصرف `1:1`** ما زال قائماً حتى في `internal/mapping/derived.go`.
   - **إدارة الأنظمة المتصلة (`connected_systems`)** غير متوفرة في واجهات `cmd/admin`.
   - **الملاحظات الأمنية والتشغيلية:** الثقة بقيمة `LedgerID` القادمة من الحدث في `internal/identity/resolver.go`، وغياب حماية `SSRF` في `SigningPublisher` (`internal/reliability/outbox.go`)، ومحلية عدادات `RetryBudget` و`CircuitBreaker` (`internal/reliability/retry.go`)، والاعتماد المحلي في `go.mod` (`replace ... => ../accountant_engine`).

---

## 2. مصفوفة مقارنة: نتائج التقييم السابق مقابل الواقع بعد `P5`–`P8`

| البند في التقييم السابق | التقييم قبل `P5`–`P8` | الحالة الفعلية بعد `P5`–`P8` | التصنيف |
| :--- | :--- | :--- | :--- |
| **الربط المحاسبي (`1-to-1` ومحدودية القواعد)** | محدود ومسار واحد مباشر | أُنشئت طبقات `Derivation (0/1/N)` و`Rules` و`DerivedMultiMapper (1-to-0/1/N)` مع `UFISProcessor` | **تغيّر جذرياً** (ضمن مسار UFIS) |
| **فصل القواعد عن الحسابات** | غير مفصول في `saleMappingRules` | مفصول بالكامل في `internal/rules` مقابل `internal/mapping/derived.go` | **أُغلق** (مع بقاء مسار `P2` التوافقي) |
| **إدارة `Rules` و`Mapping` في `cmd/admin`** | غير موجودة | أُضيفت نقاط `/admin/v1/ufis/rules` و`/admin/v1/ufis/mappings` وإدارة دورة حياتها مع `Immutable Versioning` و`SoD` | **أُغلق لـ UFIS** |
| **المطابقة الثلاثية (`3-Way Reconciliation`)** | تفترض `1-to-1` | تدعم `1-to-0` و`1-to-N` و`PARTIAL_N_EVENT_MISMATCH` و`UNSUBSTANTIATED_NO_IMPACT` | **أُغلق** |
| **دعم القطاعات المتعددة في التطبيع والتحقق والتوجيه** | محول واحد ومسار واحد (`commerce.sale.completed`) | ما زال `NewDefaultRegistry()` و`EconomicValidator` و`routing.Selector` مقصورين على `commerce.sale.completed` | **لم يتغير** |
| **منظومة الموصلات (`Connector Framework`)** | Webhook فقط دون Pull/Batch/OAuth2 | ما زال `internal/connectors/` يحتوي `webhook.go` فقط | **لم يتغير** |
| **دعم العملات المتعددة وأسعار الصرف** | `functional_currency == event.Currency` وسعر صرف `1` | ما زال `internal/mapping/derived.go` يشترط تطابق العملة ويرفض أي `ExchangeRateSource` غير فارغ | **لم يتغير** |
| **إدارة الأنظمة المتصلة (`connected_systems`)** | غير موجودة في `cmd/admin` | لا توجد واجهات في `cmd/admin` لتسجيل الأنظمة المتصلة أو تدوير مفاتيحها أو ربطها بالدفاتر | **لم يتغير** |
| **أمن تحديد الدفتر (`LedgerID`) في `Identity`** | لا يتحقق `ActiveBinding` من الدفتر المسموح | ما زال `internal/identity/resolver.go` يسند `ledgerID` من الحدث دون تحقق في `mapping_store.go` | **لم يتغير** |
| **خطر `SSRF` في `Outbox SigningPublisher`** | يقبل `http/https` دون حجب العناوين الداخلية | ما زال `internal/reliability/outbox.go` يفتقد حجب IPs الداخلية وفحص DNS والـ Allowlist | **لم يتغير** |
| **عدادات `RetryBudget` و`CircuitBreaker` المحلية** | محلية لكل عملية Worker | ما زالت محلية في الذاكرة داخل `internal/reliability/retry.go` | **لم يتغير** |
| **الاعتماد المحلي للمحرك في `go.mod`** | `replace ... => ../accountant_engine` | ما زال سطر `replace` موجوداً في `go.mod` | **لم يتغير** |
| **الاختبارات والبيئة** | `30` ملف اختبار، تعذر تشغيل `go test ./...` | `44` ملف اختبار، و`go test -count=1 ./...` ينجح على `Go 1.26.3` (مع تخطي اختبارات DB عند غياب DSN) | **تحسن واضح** |

---

## 3. التحليل التفصيلي للتغييرات بعد `P5`–`P8`

### 3.1 ما تغيّر وتجاوز التقييم السابق

#### 1) معمارية `UFIS` والاشتقاق (`0 / 1 / N`) وفصل القواعد (`P5` و`P6`)

التقييم السابق ذكر أن الربط المحاسبي خطي ومحدود في `internal/mapping/mapper.go` (`1-to-1`). هذا لم يعد يصف المسار الرئيسي الحديث في المشروع:

- **العقود (`P5-03`):** أُضيف [internal/contracts/derived_event.go](../../../internal/contracts/derived_event.go) لتعريف `DerivedFinancialEvent` و`DerivationDecision` و`DerivedEventStatus`، وحُدّثت آلة الحالات في [internal/contracts/lifecycle_fsm.go](../../../internal/contracts/lifecycle_fsm.go) لدعم `NO_FINANCIAL_IMPACT` و`PARTIALLY_POSTED`.
- **قاعدة البيانات (`P5-04`, `P6-04`):** أُضيفت هجرات [000004_ufis_foundations_and_dictionaries.up.sql](../../../migrations/000004_ufis_foundations_and_dictionaries.up.sql) و[000005_p6_orchestration.up.sql](../../../migrations/000005_p6_orchestration.up.sql) لحفظ حزم الإصدارات (`KnowledgeRelease`) وقرارات الاشتقاق والأحداث المشتقة ومجموعات الترحيل.
- **الاشتقاق والقواعد والربط (`P6-01`..`P6-03`):**
  - [internal/derivation/derivation.go](../../../internal/derivation/derivation.go) و[internal/derivation/planner.go](../../../internal/derivation/planner.go) يولدان `0..N` أحداث مالية مشتقة بمفاتيح `SubIdempotencyKey` دلالية حتمية لا تعتمد على الترتيب.
  - [internal/rules/rules.go](../../../internal/rules/rules.go) يقيّم الأهلية والاعتراف والقياس (`ELIGIBLE` / `DEFERRED` / `NOT_APPLICABLE`) بمعزل تام عن معرفات الحسابات.
  - [internal/mapping/derived.go](../../../internal/mapping/derived.go) يدعم علاقات `1-to-0` و`1-to-1` و`1-to-N` (تقسيم الحدث المشتق إلى عدة مسودات قيود `journal_drafts` بنسب `AmountRatio` مجموعها `1`).
  - [internal/orchestration/ufis_processor.go](../../../internal/orchestration/ufis_processor.go) يقود دورة المعالجة الكاملة، وهو مربوط في [cmd/worker/main.go](../../../cmd/worker/main.go) عند تفعيل `UFISEventTypes`، مع الإبقاء على [internal/mapping/mapper.go](../../../internal/mapping/mapper.go) كمسار توافقي لـ `P2`.

#### 2) الحوكمة الإدارية وإصدارات المستودعات (`P7-01`)

التقييم السابق أشار إلى غياب واجهات إدارة إعدادات الربط واعتمادها في `cmd/admin`. بعد `P7`:

- أُضيفت واجهات UFIS في [internal/admin/ufis_handler.go](../../../internal/admin/ufis_handler.go) وتشمل:
  - `GET /admin/v1/ufis/rules` و`POST /admin/v1/ufis/rules`
  - `GET /admin/v1/ufis/mappings` و`POST /admin/v1/ufis/mappings`
  - مسارات دورة الحياة: `publish`، `suspend`، `resume`، `retire`، `supersede`، `republish`.
- طُبّق `Immutable Versioning` على مستوى قاعدة البيانات عبر [000006_p7_admin_versioning.up.sql](../../../migrations/000006_p7_admin_versioning.up.sql) لمنع التعديل الموضعي (`UPDATE/DELETE`) على الإصدارات المنشورة، مع فرض فصل الصلاحيات (`SoD`) ومنع الاعتماد الذاتي وتسجيل كل إجراء في سجل التدقيق.

#### 3) المطابقة الثلاثية (`P7-02`)

تطورت [internal/reconciliation/reconciliation.go](../../../internal/reconciliation/reconciliation.go) مع [000007_p7_reconciliation_items.up.sql](../../../migrations/000007_p7_reconciliation_items.up.sql) لتطابق `inbox_events` مع `derived_financial_events` و`engine_submissions`:

- التحقق من وجود `DerivationDecision` موثق لحالات `NO_FINANCIAL_IMPACT` (وإلا تصنيفها كـ `UNSUBSTANTIATED_NO_IMPACT`).
- اكتشاف الفقدان الجزئي في سلاسل `N` أحداث (`PARTIAL_N_EVENT_MISMATCH`).

#### 4) جودة الاختبارات وإمكانية تشغيلها (`P8`)

- ارتفع عدد ملفات الاختبار من `30` (قبل `P5`) إلى **`44`** ملف `*_test.go`، وأُضيفت اختبارات التكامل الخاصة بـ UFIS في [tests/integration/ufis_verification_test.go](../../../tests/integration/ufis_verification_test.go).
- عند الفحص الحالي على البيئة المحلية (`go version go1.26.3 linux/amd64`)، نجح الأمر `go test -count=1 ./...` بالكامل في جميع الحزم دون الحاجة لتنزيل أدوات خارجية.
- **تحفظ مهم للشفافية:** عند غياب متغيرات البيئة `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN`، تتخطى اختبارات PostgreSQL الحية في [tests/integration/](../../../tests/integration/) و[cmd/api/p2_e2e_integration_test.go](../../../cmd/api/p2_e2e_integration_test.go) (`--- SKIP`)؛ أما تشغيلها الفعلي أمام PostgreSQL و`accountant_engine` الحيين فموثق في [P8-completion-report.md](../../ard/P8-completion-report.md).

---

### 3.2 ما بقي صحيحاً وقائماً من ملاحظات التقييم السابق

على الرغم من القفزة الكبيرة في `P5`–`P8`، تظل الملاحظات التالية من التقييم السابق **صحيحة ومؤكدة في الشيفرة الحالية**:

1. **محدودية بوابة الدخول للقطاعات والأحداث (البند 4.1 في التقييم السابق):**
   - في [internal/normalization/normalizer.go](../../../internal/normalization/normalizer.go)، ما زالت `NewDefaultRegistry()` تسجل محولاً واحداً فقط: `SourceSystem: "pos"`, `EventType: "commerce.sale.completed"`, `SchemaVersion: "1.0"`.
   - في [internal/validation/validator.go](../../../internal/validation/validator.go)، يرفض `EconomicValidator.Validate` صراحةً أي حدث لا يساوي `commerce.sale.completed` (`UNSUPPORTED_EVENT_TYPE`).
   - في [internal/routing/selector.go](../../../internal/routing/selector.go)، يرفض `Selector.Select` أي حدث غير `commerce.sale.completed` ويرجع مساراً واحداً فقط (`RouteJournalDraft`).
   - **الأثر:** حتى مع جاهزية محرك الاشتقاق `0/1/N` في `UFIS`، لن تمر أحداث المرتجعات أو المشتريات أو التصنيع أو الزراعة أو الخدمات من بوابة العامل إلا بعد توسيع هذه الطبقات الثلاث.

2. **غياب منظومة الموصلات المتكاملة (البند 4.2):**
   - حزمة [internal/connectors/](../../../internal/connectors/) ما زالت تحتوي على `webhook.go` و`webhook_test.go` فقط (نقطة `POST /v1/inbound/{connector}/events` مع توقيع HMAC-SHA256).
   - لا توجد آليات Pull أو Batch Import أو OAuth2 أو جدولة مزامنة أو مراقبة صحة موصلات خارجية.

3. **قيد العملة الواحدة وسعر الصرف `1:1` (البند 4.3):**
   - في [internal/mapping/derived.go](../../../internal/mapping/derived.go) (الأسطر 178–190)، ما زال المسار المشتق الجديد يشترط تطابق `FunctionalCurrency` مع `event.Currency`، ويثبّت `exchangeRate = 1`، ويرفض أي `ExchangeRateSource` غير فارغ (`Fail-Closed`).

4. **غياب إدارة `connected_systems` من واجهة الإدارة (البند 4.4 جزئياً):**
   - بينما غطّت `P7` إدارة `ufis_financial_rules` و`ufis_accounting_mappings`، لا توجد في [internal/admin/](../../../internal/admin/) أو [cmd/admin/main.go](../../../cmd/admin/main.go) واجهات لتسجيل الأنظمة المتصلة (`connected_systems`) أو تدوير مفاتيحها أو تحديد الدفاتر المسموحة لها.

5. **ثغرة تفويض الدفتر المحاسبي `LedgerID` (البند 4.5):**
   - في [internal/identity/resolver.go](../../../internal/identity/resolver.go)، لا يزال `Resolver.Resolve` يأخذ `ledgerID` من الحدث مباشرة (`resolved.LedgerID = ledgerID`) دون أن يتحقق استعلام `ActiveBinding` في [internal/persistence/postgres/orchestration/mapping_store.go](../../../internal/persistence/postgres/orchestration/mapping_store.go) من أن الدفتر مصرح به لهذا الاتصال في `connected_systems`.

6. **خطر `SSRF` في `SigningPublisher` (البند 4.6):**
   - في [internal/reliability/outbox.go](../../../internal/reliability/outbox.go)، لا يزال `SigningPublisher.Publish` يقبل `http` و`https` دون حظر عناوين IP الخاصة أو المحلية أو Metadata، ودون فحص DNS أو Allowlist للنطاقات المعتمدة.

7. **محلية عدادات الاعتمادية وتبعية `go.mod` المحلية (البندان 4.7 و4.8):**
   - في [internal/reliability/retry.go](../../../internal/reliability/retry.go)، ما زال `RetryBudget` و`CircuitBreaker` محليين لكل عملية Worker.
   - في [go.mod](../../../go.mod)، ما زال التوجيه `replace github.com/osmai4603-collab/accounting_engine => ../accountant_engine` قائماً.

---

## 4. الحكم العام المحدّث وخارطة الأولويات بعد `P8`

### الحكم العام المحدّث

أصبح مشروع `accountant_integration` بعد `P5`–`P8` يمتلك **نواة معالجة مالية وحوكمة متقدمة (`UFIS`)** تتجاوز مرحلة الـ MVP الخطي؛ إذ بات قادراً معمارياً وبرمجياً على اشتقاق `0/1/N` أحداث مالية، وفصل القواعد عن الحسابات، وإدارة إصدارات القواعد وخرائط الربط بشكل غير قابل للتعديل (`Immutable`)، ومطابقة الآثار المتعددة بدقة.

ومع ذلك، يظل حكم التقييم السابق حول **الجاهزية للإنتاج العام وتعدد القطاعات** صحيحاً في جوهره: فالنواة الداخلية نضجت كثيراً، لكن **الحدود الخارجية (الموصلات، التطبيع/التحقق متعدد القطاعات، العملات الأجنبية، وأمن `LedgerID` و`SSRF`)** لم تُستكمل بعد.

### ترتيب الأولويات المحدّث لما بعد `P8`

بدلاً من الخارطة السابقة التي كان بعضها يسبق `P5`–`P8`، تصبح الأولويات الفعلية المتبقية كالتالي:

1. **إغلاق الثغرات الأمنية المباشرة (أولوية قصوى):**
   - ربط الدفتر المسموح بجدول `connected_systems` والتحقق منه في `ActiveBinding` و`identity.Resolver`.
   - تحصين `SigningPublisher.Publish` ضد `SSRF` (إلزام `HTTPS` في الإنتاج، وحجب الشبكات الخاصة/المحلية/Metadata، وفحص DNS/Allowlist).
2. **فتح بوابة الدخول للأحداث المتعددة والقطاعات:**
   - توسيع `normalization.Registry` و`validation.EconomicValidator` و`routing.Selector` لدعم أنواع أحداث إضافية (المرتجعات، المشتريات، المخزون، التصنيع، الخدمات، الفواتير الأولية) بدلاً من قصرها على `commerce.sale.completed`.
3. **دعم العملات المتعددة وأسعار الصرف (`FX`):**
   - تفعيل سياسة `ExchangeRateSource` وتحويل العملات في `internal/mapping/derived.go` مع اختبارات تقريب وفروق عملة.
4. **بناء منظومة الموصلات وإدارتها (`Connector Framework` + `connected_systems`):**
   - إضافة واجهات `cmd/admin` لإدارة `connected_systems` وتدوير الأسرار، ثم بناء موصلات Pull / Scheduled Sync / Batch Import / OAuth2.
5. **تهيئة النشر والتشغيل واسع النطاق:**
   - فك الاعتماد المحلي في `go.mod` عبر إصدارات موثقة أو Go Workspace منظم لبيئات CI/CD.
   - تقييم نقل `RetryBudget` / `CircuitBreaker` إلى حالة مشتركة أو توثيق حدودها التشغيلية، وإجراء اختبارات ضغط طويلة الأمد.
