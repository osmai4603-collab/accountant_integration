# الخطة التنفيذية الشاملة لمعالجة المشكلة المعمارية `ARCH-003`

> [!NOTE]
> **وثيقة مؤرشفة:** خطة تاريخية لمعالجة `ARCH-003`. لا تمثل دليل إغلاق أو حالة تنفيذ قيد التشغيل؛ انظر [سجلات ARD](../../ard/) و[حالة المشروع](../../../CURRENT_PROJECT_STATUS.md).

> **المشكلة المستهدفة:** `ARCH-003` — ازدواجية نماذج وقواعد التحقق لـ `UFIS` بين `internal/admin` و`internal/rules` (و`internal/mapping`) مع تباين قواعد القبول  
> **المرجع:** [ARCHITECTURE_AUDIT_REPORT_AR.md](./ARCHITECTURE_AUDIT_REPORT_AR.md) (القسم 7 — `ARCH-003`، والقسم 8 و16)  
> **الوثيقة المعمارية المرجعية:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)  
> **التنسيق مع الخطط السابقة:** [ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md](./ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md) و[ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md](./ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md)  
> **المراجعة المرجعية للشيفرة:** الالتزام `20d7588` (فرع `main`)  
> **تاريخ الإعداد:** `2026-12-07`  
> **النطاق:** معالجة `ARCH-003` حصراً مع ضمان التوافق التام مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وخطتي `ARCH-001` و`ARCH-002`.

---

## 1. تشخيص المشكلة وحصر مواضع الازدواجية والتباين في الشيفرة

عند مقارنة بوابة الإدخال الإدارية (`internal/admin` و`internal/persistence/postgres/ufis`) بمحرك التقييم والربط الفعلي (`internal/rules` و`internal/mapping`)، تظهر **ثلاث فجوات موثقة**:

1. **ازدواجية نماذج `UFIS` وهياكلها:**
   - تعرّف `internal/admin/ufis.go:26-57` هياكل مستقلة `FinancialRuleDefinition` و`AccountingMappingDefinition` و`UFISScope`، بينما يملك `internal/rules/rule.go:15-44` نموذج `Rule` وتملك `internal/mapping/derived.go:35-46` نموذج `DerivedMapping`.
2. **تباين قواعد القبول (Acceptance Drift) بين `admin` و`rules`:**
   - **أساس القياس (`MeasurementBasis`):** تشترط `internal/rules/rule.go:90` القيمة `"TRANSACTION_AMOUNT"` صراحةً (`ErrUnsupportedMeasurementBasis`)، بينما تكتفي `internal/admin/ufis.go:100` بفحص `!blank(definition.MeasurementBasis)`. النتيجة: يمكن نشر قاعدة في `cmd/admin` ثم تفشل حتمياً في `cmd/worker` (`RULE_EVALUATION_FAILED`).
   - **شرط الأهلية (`EligibilityPredicate`):** تملك `internal/rules/predicate.go:43-50` محللاً صارماً (`parsePredicate` مع `DisallowUnknownFields()` والتحقق من الحقول والمعاملات و`on_match`/`on_miss`)، بينما تكتفي `internal/admin/ufis.go:102-105` بفحص `isJSONType(..., '{')` والبحث النصي عن `"account_id"`, `"gl_account"`, `"ledger_account"`.
   - **قالب القيد (`JournalTemplate`):** تكتفي `internal/admin/ufis.go:115-117` بفحص `isJSONType(..., '{')` ونفي وجود سلاسل نصية معينة، دون استدعاء تحقق البنية الفعلي المستخدم في `internal/mapping/derived.go`.
3. **تكرار استدعاء التحقق في طبقة التخزين:**
   - تستدعي `internal/admin/ufis_validation.go:62` دالة `ValidateUFISDefinition`، وتعود `internal/persistence/postgres/ufis/ufis_admin_store.go:54` لاستدعاء نفس الدالة `admin.ValidateUFISDefinition` مرة أخرى.

---

## 2. التوافق مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وخطتي `ARCH-001` و`ARCH-002`

### 2.1 التوافق الصارم مع المواصفة المعمارية (`INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md`)

تعتمد المواصفة **قاعدة اتجاه الاعتمادية نحو الداخل (Inward Dependency Rule — §5)** وفق المستويات التالية:

- **المستوى 0:** `contracts`, `engine/port`, `identity`, `reconciliation`, `security`, `tracecontext`, `netguard`, `config`
- **المستوى 1:** `rules` (§2.6), `routing`, `connectors`, `ingestion`, `normalization`, `validation`, `derivation`, `observability`, `server`
- **المستوى 2:** `mapping` (§2.8), `reliability`
- **المستوى 3:** `admin` (§2.12), `orchestration`
- **المستوى 4:** `persistence/postgres/*` (§2.13), `cmd/*`, `engine/gateway`

**القرار المعماري المتوافق 100% مع المواصفة:**

- بما أن `internal/admin` يقع في **المستوى 3** و`internal/rules` في **المستوى 1** و`internal/mapping` في **المستوى 2**، فإن اعتماد `internal/admin` على `internal/rules` و`internal/mapping` لاستهلاك دوال التحقق الرسمية يتجه **نحو الداخل (`Level 3 -> Level 2 / Level 1`)**، ولا يُنشئ أي دورة اعتمادية (`0 SCC Cycles`)، ويحفظ ملكية قواعد `UFIS` داخل `rules` (§2.6) وملكية قوالب الربط داخل `mapping` (§2.8).
- في المقابل، **يُحظر تماماً** أن تستورد `rules` أو `mapping` حزمة `admin` (مخالفة اتجاه الاعتمادية).
- يتطلب ذلك تحديثاً متزامناً ومنضبطاً في `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` (§2.6، §2.8، §2.12، والجدول في §5) لتسجيل `rules` و`mapping` ضمن الاعتماديات المباشرة لـ `internal/admin`.

### 2.2 مراجعة مواضع التقاطع مع تعديلات `ARCH-001` و`ARCH-002`

| الملف / الموضع المشترك | تعديل `ARCH-001` | تعديل `ARCH-002` | تعديل `ARCH-003` | حالة التوافق |
| --- | --- | --- | --- | --- |
| `cmd/admin/main.go` | إزالة `engine/gateway` والاتصال المباشر بقاعدة المحرك | نقل `AuditStore` و`ReconciliationStore` من `postgres/orchestration` | لا يتغير توقيع `ufispostgres.NewUFISAdminStore(integrationPool)` (السطر `85`) إذا استمرت الواجهة كما هي | **متوافق تماماً** — لا تعارض في أسطر `main.go` |
| `internal/persistence/postgres/ufis/ufis_admin_store.go` | غير متأثر | غير متأثر (مع الحفاظ على عدم استيراده لحزم `postgres/*` أخرى) | يقرأ/يحفظ التعريفات المعتمدة عبر `rules`/`mapping` أو `admin` بدون تكرار منطق تحقق متباين | **متوافق تماماً** — يتسق مع قاعدة `ARCH-002` لمنع منطق الأعمال في المخازن |
| `tests/contract/architecture_boundaries_test.go` | حظر `accountant_engine/storage/*` و`cmd/admin -> gateway` | حظر `postgres/<A> -> postgres/<B>` و`cmd/api -> postgres/admin` و`cmd/admin -> postgres/orchestration` | إضافة قاعدة تمنع `internal/rules` و`internal/mapping` من استيراد `internal/admin` (تثبيت اتجاه `Level 3 -> Level 1/2`) | **متوافق تماماً** — تتكامل في نفس جدول القواعد |
| `docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` | تحديث §2.12 (سطر `251`) حول قراءة حالة المحرك | تأكيد حدود `§2.13` و`§5` بعد نقل المخازن | تحديث §2.6 (سطر `135`)، §2.8 (سطر `173`)، §2.12 (سطر `256`)، وجدول §5 (سطر `404`) بإضافة `rules` و`mapping` لاعتماديات `admin` | **متوافق تماماً** — وثيقة موحدة بلا تناقض |

---

## 3. خارطة التنفيذ المرحلية (Phased Execution Plan)

---

### المرحلة 1: تصدير دوال التحقق الرسمية من `internal/rules` و`internal/mapping`

- **الجهد التقديري:** `S`
- **المخاطر:** منخفضة (إضافة دوال تحقق عامة دون تغيير سلوك التقييم الفعلي)

#### الخطوات التنفيذية

1. **في `internal/rules`:**
   - تصدير دالة تحقق متكاملة للقاعدة من JSON أو بنية `Rule` (مثلاً `ValidateRuleDefinition(r Rule) error` أو `Rule.Validate()` مع استدعاء `parsePredicate(r.EligibilityPredicate)` بداخلها أو عبر `ValidateEligibilityPredicate(raw json.RawMessage) error`).
   - التأكد من أن `ValidateEligibilityPredicate` يتحقق من:
     - صحة JSON و`DisallowUnknownFields()` عبر `parsePredicate`.
     - عدم احتواء الشروط على معرفات حسابات (`account_id`, `gl_account`, `ledger_account`) حفاظاً على حد الفصل بين القواعد والربط المحاسبي (§2.6).
     - توافق `Outcome` مع `on_match` / `on_miss` والقياسات المدعومة (`MeasurementBasis == "TRANSACTION_AMOUNT"`).
2. **في `internal/mapping`:**
   - تصدير دالة `ValidateJournalTemplate(raw json.RawMessage) error` (في `internal/mapping/derived.go` أو `template_validation.go`) تفحص بنية قالب القيد (`JournalTemplate`) بنفس القواعد المعتمدة وقت تنفيذ `MapDerivedMany`، إضافةً إلى منع تسرّب حقول القواعد (`eligibility_predicate`, `recognition_basis`).

#### معيار التحقق للمرحلة 1

- نجاح اختبارات الوحدة في `internal/rules` و`internal/mapping` لرفض `MeasurementBasis` غير المدعوم ورفض `EligibilityPredicate` أو `JournalTemplate` غير الصالح.

---

### المرحلة 2: توحيد التحقق في `internal/admin` وإزالة التباين

- **الجهد التقديري:** `S`
- **المخاطر:** منخفضة–متوسطة (قد ترفض البوابة الإدارية مدخلات كانت تُقبل سابقاً بالخطأ رغم أنها غير صالحة وقت التشغيل؛ وهو السلوك المطلوب)

#### الخطوات التنفيذية

1. **ربط `internal/admin/ufis.go` و`internal/admin/ufis_validation.go` بـ `internal/rules` و`internal/mapping`:**
   - تحويل `ValidateUFISDefinition(UFISRule, raw)` في `internal/admin/ufis.go:96-110` ليحوّل `FinancialRuleDefinition` إلى `rules.Rule` (باستخدام `uuid.New()` مؤقت للتحقق من `ID` أو فصل `ValidateDefinitionFields()`) ويستدعي `rules.Rule.Validate()` و`rules.ValidateEligibilityPredicate(...)` مباشرةً بدلاً من الفحص النصي اليدوي.
   - تحويل `ValidateUFISDefinition(UFISMapping, raw)` في `internal/admin/ufis.go:111-125` ليستدعي `mapping.ValidateJournalTemplate(definition.JournalTemplate)` بدلاً من الاكتفاء بـ `isJSONType(..., '{')`.
   - الإبقاء على `DisallowUnknownFields()` في `validateDefinitionStrict` (`internal/admin/ufis_validation.go:44-63`) كتحقق صارم على جسم طلب HTTP.
2. **إزالة الازدواجية في `internal/persistence/postgres/ufis/ufis_admin_store.go`:**
   - إبقاء `ufis_admin_store.go` مسؤولاً عن الاستمرارية فقط (إنشاء `DRAFT`، انتقالات الحالة، والتحقق من تداخل النطاقات في DB)، والاعتماد على التحقق الموحّد دون إضافة قواعد تحقق خاصة بـ SQL.
   - تحديث `internal/admin/ufis_test.go` و`internal/persistence/postgres/ufis/ufis_admin_store_integration_test.go` للتأكد من استخدام `MeasurementBasis: "TRANSACTION_AMOUNT"` و`EligibilityPredicate` و`JournalTemplate` الصالحة في اختبارات التجهيز.

#### معيار التحقق للمرحلة 2

- اختبار تطابق صريح (`Contract/Parity Test`) يثبت أن أي `FinancialRuleDefinition` يجتاز `admin.ValidateUFISDefinition` يجتاز `rules.Rule.Validate()` دون خطأ، وأن أي قاعدة ترفضها `rules` ترفضها `admin` عند الإنشاء (`HTTP 400`).

---

### المرحلة 3: تحديث المواصفة المعمارية وتثبيت الحدود في CI

- **الجهد التقديري:** `XS`
- **المخاطر:** منخفضة

#### الخطوات التنفيذية

1. **تحديث `docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md`:**
   - في **§2.6 (`internal/rules`، سطر `135`)**: إضافة `internal/admin` إلى قائمة المكونات المعتمدة عليها.
   - في **§2.8 (`internal/mapping`، سطر `173`)**: إضافة `internal/admin` إلى قائمة المكونات المعتمدة عليها.
   - في **§2.12 (`internal/admin`، سطر `256`)**: تحديث الاعتماديات لتصبح: `internal/connectors`, `internal/netguard`, `internal/reconciliation`, `internal/reliability`, `internal/security`, `internal/rules`, `internal/mapping`.
   - في **§5 (جدول الاعتماديات، سطر `404`)**: عكس نفس الاعتماديات وتحديث درجة الاقتران الصادر لـ `admin` مع تأكيد بقائه في المستوى 3.
2. **تحديث `tests/contract/architecture_boundaries_test.go`:**
   - إضافة قاعدة صريحة تمنع `internal/rules` و`internal/mapping` من استيراد `internal/admin` (ضمان بقاء الاعتمادية باتجاه الداخل `Level 3 -> Level 1/2` فقط، وتكاملها مع قواعد `ARCH-001` و`ARCH-002`).

#### قائمة التحقق النهائية (Verification Checklist)

- [ ] `go vet ./...`
- [ ] `go build ./...`
- [ ] `go test -race -count=1 ./internal/rules ./internal/mapping ./internal/admin ./tests/contract`
- [ ] `go test -race -count=1 ./internal/persistence/postgres/ufis ./tests/integration` (مع PostgreSQL 16)
- [ ] `python3 scripts/check_docs_links.py`
- [ ] التحقق من خلو الرسم البياني (`go list -json ./cmd/... ./internal/...`) من أي دورة (`0 SCC Cycles`).

---

## 4. ملخص المراحل والتبعيات

| المرحلة | النطاق | التوافق مع `ARCH-001` و`ARCH-002` | الأثر على `ARCH-003` |
| --- | --- | --- | --- |
| **المرحلة 1** | تصدير `ValidateEligibilityPredicate` / `ValidateRule` من `rules` و`ValidateJournalTemplate` من `mapping` | لا تداخل في الملفات | إنشاء مصدر حقيقة واحد لقواعد التحقق |
| **المرحلة 2** | ربط `internal/admin` بالتحقق الرسمي في `rules` و`mapping` وتحديث الاختبارات | لا يغيّر `cmd/admin/main.go` ولا يتعارض مع نقل مخازن `ARCH-002` | إنهاء التباين في `MeasurementBasis` و`Predicate` و`Template` |
| **المرحلة 3** | تحديث `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وإضافة قاعدة العزل في `architecture_boundaries_test.go` | تتكامل في نفس الملفات المحدثة في `ARCH-001` و`ARCH-002` | تطابق تام بين الكود والمواصفة ومنع الاعتماد العكسي |
