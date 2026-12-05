# تفاصيل المرحلة `P5` — التأسيس المرجعي وحسم القرارات والمستودعات المعرفية

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **المرجع الرئيسي:** [ufis_impl_plan.md](./ufis_impl_plan.md)
- **هدف المرحلة:** حسم الأسئلة المعمارية (`ADQ-01`..`ADQ-07`)، وسد فجوة المراجع المالية القياسية (`ISO 20022`, `IFRS`, `XBRL`, `SBVR`)، وتصميم المستودعات المعرفية الأربعة وحدودها ونموذج إصداراتها، وتوسيع العقود ومخطط قاعدة البيانات لدعم `0 / 1 / N` والترحيل الجزئي.
- **الاعتماد على المرحلة السابقة:** **لا تبدأ أي مهمة في `P5` قبل اكتمال جميع مهام المرحلة `P4` واعتمادها رسمياً في [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md).**
- **حالة المرحلة:** معتمدة بتاريخ 2026-12-03؛ اكتملت المهام `P5-01` إلى `P5-04`.
- **تقارير التنفيذ:** [تقرير إتمام P5](../../ard/P5-completion-report.md)، وتقارير [P5-01](../../ard/ARD-P5-01.md)، [P5-02](../../ard/ARD-P5-02.md)، [P5-03](../../ard/ARD-P5-03.md)، [P5-04](../../ard/ARD-P5-04.md).

---

## `P5-01` — الأبحاث المرجعية التكميلية وحسم القرارات المعمارية (`ADQ-01`..`ADQ-07`)

1. **المشكلة التي تحلها:** تفتقر أبحاث `docs/analysis/` الحالية إلى تأصيل المراجع المالية المتخصصة (`ISO 20022`, `IFRS Conceptual Framework`, `XBRL Glossary`, `OMG SBVR`)، كما توجد 7 قرارات معمارية مفتوحة (`ADQ-01`..`ADQ-07`) تمنع البدء الآمن للتصميم والتنفيذ، وأخطرها سياسة الترحيل الجزئي عند تعدد الأحداث المالية المشتقة.
2. **الهدف الذي تحققه:** إنتاج بحث مرجعي تكميلي يربط تلك المراجع الأربعة ببيئة `accountant_integration`، وتثبيت قرارات `ADQ-01`..`ADQ-07` بموافقة المستخدم الصريحة قبل أي تعديل برمجي.
3. **نطاق المهمة:**
   - *داخل النطاق:* إعداد وثيقة بحث مرجعي في `docs/analysis/` للمعايير الأربعة، وتحديث جدول `ADQ-01`..`ADQ-07` في [ufis_impl_plan.md](./ufis_impl_plan.md) بالقرارات المعتمدة، وتوثيق مبررات `ADQ-07` وسياسة التعويض/العكس المرتبطة به.
   - *خارج النطاق:* كتابة أي كود Go أو إنشاء هجرات SQL.
4. **خطوات التنفيذ:**
   1. توثيق إسقاط `ISO 20022` (تعريف الأحداث والبيانات)، و`IFRS Conceptual Framework` (شروط الاعتراف والقياس)، و`XBRL Glossary` (دلالات العناصر المالية)، و`OMG SBVR` (صياغة قواعد العمل) في ملف `docs/analysis/UFIS_STANDARDS_COMPLEMENT_AR.md`.
   2. عرض خيارات `ADQ-01`..`ADQ-07` على المستخدم وتثبيت الاختيارات المعتمدة ومبرراتها في سجل تغييرات الخطة.
   3. توثيق أثر `ADQ-07` على دورة حياة الحدث الأب، ومجموعة الترحيل، وسياسة `Compensation / Reversal`، وحدود المطابقة، قبل اعتماد أي عقد.
5. **الاعتماديات:** اعتماد المرحلة `P4` رسمياً في [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md).
6. **معايير القبول:**
   - [x] وجود وثيقة `docs/analysis/UFIS_STANDARDS_COMPLEMENT_AR.md` تغطي المراجع الأربعة ومواءمتها مع `accountant_integration`.
   - [x] حسم جميع البنود `ADQ-01`..`ADQ-07` وتوثيق موافقة المستخدم عليها.
   - [x] توثيق سياسة `ADQ-07` كقرار ملزم يحدد حالات `FSM` وقيود المخطط المطلوبة في `P5-03/P5-04`.

---

## `P5-02` — مواصفة المستودعات المعرفية الأربعة، حدودها، ونموذج الإصدارات والهوية

1. **المشكلة التي تحلها:** لا توجد مواصفة تقنية توحد بنية المستودعات الأربعة (`Events`, `Data`, `Rules`, `Mapping`) وتمنع تداخلها أو نسخ تعريفات بعضها داخل بعض، ولا تحدد أين يعيش `Data Dictionary`، ولا كيف تُثبَّت إصدارات المستودعات وتُربط بالأحداث التاريخية.
2. **الهدف الذي تحققه:** إصدار مواصفة معمارية وتعاقدية **ملزمة** تحدد مخطط كل مستودع، وحدوده، ومعرفاته الثابتة، وآلية الإصدارات المؤرخة (`Effective-Dated`)، وحزمة `KnowledgeRelease`، وقواعد الهوية الدلالية، وعلاقتها بمسارات المعالجة.
3. **نطاق المهمة:**
   - *داخل النطاق:* إنشاء `docs/architecture/UFIS_DICTIONARIES_SPEC_AR.md` كمصدر معياري وحيد للمستودعات الأربعة، ومثال فاتورة البيع (`0 / 1 / N`)، وربطها بـ `JournalDraft` ودورة الترحيل.
   - *خارج النطاق:* تعديل كود `internal/contracts` أو كتابة SQL.
4. **خطوات التنفيذ:**
   1. تعريف `Unified Financial Events Dictionary`: معرّف الحدث المالي، `FinancialEventCode` الدلالي، التصنيف، المعنى، الأشكال المسموحة (`0/1/N`)، ومرجع `ISO 20022 / XBRL`، وحدود ما يجوز أن يعرّفه هذا المستودع (لا حسابات، لا شروط أهلية).
   2. تعريف `Unified Financial Data Dictionary`: عناصر البيانات القياسية، الدقة المالية وفق `Money` و`ISO 4217`، ومكان العيش الرسمي (عقود `Go` و/أو `JSON Schema` مؤرخة داخل المستودع، لا جدول DB مستقل عند اعتماد `ADQ-03 (أ)`)، وآلية التحقق والإصدار والربط بسجلات `Rules/Mapping`.
   3. تعريف `Financial Rules Dictionary`: شروط الأهلية والاعتراف والقياس والتأجيل وعدم الأثر (`NO_FINANCIAL_IMPACT`)، ورموز أسباب القرار (`ReasonCode`)، وقواعد العكس/التعويض، بصيغة حتمية قابلة للاختبار، مع منع أي معرف حساب محاسبي داخلها.
   4. تعريف `Accounting Mapping Dictionary`: المعالجة المحاسبية، الحسابات، الأبعاد، العملة وسعر الصرف، منفصلاً تماماً عن شروط الاعتراف، مع تحديد العلاقة المسموحة بين الحدث المالي و`JournalDraft` (`1-to-0`، `1-to-1`، `1-to-N`) وعدم افتراض قيد واحد دائماً.
   5. إعداد **مصفوفة حدود المستودعات**: ما يجوز وما لا يجوز أن يعرّفه كل مستودع، ومصدر الحقيقة لكل حقل، ومنع التكرار الدلالي بينها.
   6. تعريف نموذج `KnowledgeRelease`: حزمة تثبّت `EventDictionaryVersion` + `DataDictionaryVersion` + `FinancialRulesVersion` + `AccountingMappingVersion` + `ContractSchemaVersion`، مع نطاق التطبيق (عام / مستأجر / شركة) وقواعد الأسبقية، وسياسة إعادة التفسير التاريخي.
   7. تعريف الهوية الدلالية: `SubIdempotencyKey = f(FinancialEventCode, SourceLineKey, SemanticTargetKey, BusinessDiscriminator)`، مع قواعد منع التصادم والفشل المغلق، وتوضيح أن `DerivedSeq` ترتيب عرض فقط وليس هوية.
   8. توثيق تمثيل قرار عدم الأثر المالي: `DerivationDecision` يربط `NO_FINANCIAL_IMPACT` بـ `RuleID/RuleVersion` و`ReasonCode` و`KnowledgeReleaseID`، ويمنع اعتباره حالة صحيحة بلا دليل.
   9. توثيق أثر `ADQ-07` على المواصفة: مجموعة الترحيل، حالات الأب/المشتقات، وسياسة الاستكمال أو العكس عند الفشل الجزئي.
5. **الاعتماديات:** `P5-01`.
6. **معايير القبول:**
   - [x] اعتماد مواصفة `docs/architecture/UFIS_DICTIONARIES_SPEC_AR.md` متضمنةً المستودعات الأربعة ومصفوفة حدود صريحة تمنع الخلط بين `Rules` و`Mapping`.
   - [x] توثيق مسار التحول من `OperationalEvent` إلى `0` أو `1` أو `N` `DerivedFinancialEvent` مع مفاتيح `Idempotency` الفرعية الدلالية.
   - [x] تحديد مكان `Data Dictionary` وآلية إصداره وربطه بـ PostgreSQL بوضوح.
   - [x] تعريف حزمة `KnowledgeRelease` خماسية الإصدارات وسياسة تثبيتها وإعادة التفسير التاريخي.
   - [x] توثيق العلاقة المسموحة بين `DerivedFinancialEvent` و`JournalDraft` وعدم افتراض `1-to-1`.
   - [x] توثيق تمثيل `NO_FINANCIAL_IMPACT` المثبت بقرار قاعدة (`RuleID`, `RuleVersion`, `ReasonCode`, `KnowledgeReleaseID`).
   - [x] توثيق سياسة `ADQ-07` للترحيل الجزئي/الذرية وأثرها على العقود والمخطط.

---

## `P5-03` — توسيع `internal/contracts` بعقود `OperationalEvent` و`DerivedFinancialEvent` وحالات `FSM`

1. **المشكلة التي تحلها:** العقود الحالية في `internal/contracts` تفترض مساراً خطياً `1-to-1` ولا تمثّل الأحداث المالية المشتقة أو حالة «لا أثر مالي (`NO_FINANCIAL_IMPACT`)»، ولا تملك نموذج هوية وإصدارات يمنع إعادة التفسير الخاطئ أو التصادم عند تعدد المشتقات.
2. **الهدف الذي تحققه:** توسيع `internal/contracts` بعقود الأحداث التشغيلية والمشتقة، وقرارات الاشتقاق، وحالات الأب/المشتق، مع الحفاظ التام على `Zero-Dependency` والتوافق للخلف (`BACKWARD_TRANSITIVE`).
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/contracts/*` (أنواع `DerivedFinancialEvent`، `DerivationDecision`، `DerivedEventStatus`، حالات `EventStatus` مثل `NO_FINANCIAL_IMPACT` و`PARTIALLY_POSTED` بحسب `ADQ-07`، واختبارات الوحدة).
   - *خارج النطاق:* أي اعتماد على `pgx` أو `sdk.Engine` أو تعديل `migrations/*`.
4. **خطوات التنفيذ:**
   1. إضافة تعريف `DerivedFinancialEvent` بحقول الأنساب والهوية والإصدارات: `ParentEventID`, `ParentIdempotencyKey`, `SubIdempotencyKey` (دلالي), `FinancialEventCode`, `SourceLineKey`, `SemanticTargetKey`, `DerivedSeq` (ترتيب عرض فقط), `RuleID`, `RuleVersion`, `MappingID`, `MappingVersion`, `KnowledgeReleaseID`, `EventDictionaryVersion`, `DataDictionaryVersion`, `ContractSchemaVersion`, `DerivationDecisionID`, `ReversalOfEventID` (اختياري).
   2. إضافة عقد `DerivationDecision` يمثّل نتيجة `0/1/N` مع `ReasonCode` و`RuleID/RuleVersion` و`KnowledgeReleaseID`، ويُستخدم لتثبيت `NO_FINANCIAL_IMPACT` بدليل而非 حالة مجردة.
   3. إضافة `DerivedEventStatus` منفصل عن حالة الحدث الأب (`inbox_events`) لتمثيل `PENDING / SUBMITTED / POSTED / DEFERRED / FAILED / REVERSED` دون تحميل حالة واحدة معانٍ متعددة.
   4. تحديث `EventStatus` والانتقالات المسموحة في `FSM` لدعم `0` أثر مالي (`NO_FINANCIAL_IMPACT` كحالة طرفية صحيحة) وتفرّع `N` أحداث، وإضافة حالة الأب `PARTIALLY_POSTED` وسياسة التعويض/العكس وفق القرار المعتمد في `ADQ-07`.
   5. ضمان أن `SubIdempotencyKey` لا يعتمد على `DerivedSeq`، وأن تصادم المفتاح الدلالي بين مشتقين يُرجع خطأ صريحاً (`ErrDerivationIdentityCollision`) لا يُعالج بإضافة رقم.
   6. كتابة اختبارات وحدة تثبت انتقالات `FSM`، وثبات الهوية عند تغيّر ترتيب الاشتقاق، والحفاظ على توافق العقود السابقة (`P1/P2`).
5. **الاعتماديات:** `P5-01`، `P5-02`.
6. **معايير القبول:**
   - [x] اجتياز `go test ./internal/contracts/...` بنجاح كامل.
   - [x] إثبات خلو `internal/contracts` من أي اعتماد خارجي (`Zero-Dependency`) وبقاء اختبارات `P1/P2` الحالية ناجحة.
   - [x] إثبات أن تغيير ترتيب الاشتقاق لا يغيّر `SubIdempotencyKey`، وأن `DerivedSeq` غير مستخدم كهوية.
   - [x] وجود عقد `DerivationDecision` يمنع `NO_FINANCIAL_IMPACT` بلا مرجع قاعدة وإصدار.
   - [x] تطابق حالات `FSM` الجديدة مع تحديث `CHECK` وحارس الانتقالات في `P5-04`.

---

## `P5-04` — هجرات قاعدة البيانات لمستودعات UFIS وجدول `derived_financial_events`

1. **المشكلة التي تحلها:** لا توجد جداول في PostgreSQL لتخزين المستودعات المؤرخة (`Rules` / `Mapping`) أو حزم الإصدارات أو قرارات الاشتقاق أو تتبع الأحداث المالية المشتقة (`0 / 1 / N`) المرتبطة بـ `inbox_events`، كما أن `CHECK` وtrigger الحاليين في `000002/000003` يرفضان أي حالة جديدة مثل `NO_FINANCIAL_IMPACT`.
2. **الهدف الذي تحققه:** إنشاء هجرات SQL آمنة ذهاباً وإياباً تضيف جداول حزم الإصدارات والمستودعات المؤرخة وقرارات الاشتقاق وجدول `derived_financial_events`، وتحدّث حارس حالات `inbox_events`، بقيود فرادة دلالية تمنع التكرار.
3. **نطاق المهمة:**
   - *داخل النطاق:* `migrations/*` واختبارات مخطط `internal/persistence/postgres/ufis_schema_test.go`.
   - *خارج النطاق:* تعديل بيانات أحداث `P1`–`P4` القائمة أو كود `internal/contracts`.
4. **خطوات التنفيذ:**
   1. إنشاء جدول `ufis_knowledge_releases` لتثبيت الحزمة خماسية الإصدارات (`event_dictionary_version`, `data_dictionary_version`, `financial_rules_version`, `accounting_mapping_version`, `contract_schema_version`) مع نطاق التطبيق (`scope_type`, `tenant_id`, `company_id`)، ونافذة سريان، ومُنشئ/معتمد، ومنع التداخل الزمني.
   2. إنشاء جداول `ufis_financial_events_catalog`، `ufis_financial_rules`، `ufis_accounting_mappings` (بحقول `version`, `effective_from`, `effective_to`, `is_active`، ونطاق المستأجر/الشركة، ومنع التداخل الزمني، وربط اختياري بـ `knowledge_release_id`).
   3. إنشاء جدول `derivation_decisions` لتسجيل قرارات `0/1/N` لكل حدث أب/مشتق: `parent_event_id`, `sub_idempotency_key` (فارغ لحالة `0`), `outcome`, `rule_id`, `rule_version`, `reason_code`, `knowledge_release_id`, `decided_at`، مع قيد يمنع تكرار القرار لنفس `(parent_event_id, sub_idempotency_key)` وإلزام قرار لكل حالة `NO_FINANCIAL_IMPACT`.
   4. إنشاء جدول `derived_financial_events` مرتبطاً بـ `inbox_events(event_id)` وبـ `derivation_decisions(id)`، مع قيد فرادة على `(tenant_id, company_id, parent_event_id, sub_idempotency_key)`، وأعمدة الإصدارات (`knowledge_release_id`, `rule_id`, `rule_version`, `mapping_id`, `mapping_version`)، وحالة المشتق (`derived_status`)، وربط العكس (`reversal_of_event_id`).
   5. تحديث `inbox_events_status_check` ودالة `guard_inbox_event_status_transition()` لإضافة `NO_FINANCIAL_IMPACT` و`PARTIALLY_POSTED` (بحسب `ADQ-07`) والانتقالات المسموحة إليها، مع إبقاء التطابق التام مع `FSM` في Go.
   6. إضافة الفهارس اللازمة للمطابقة (`parent_event_id`, `sub_idempotency_key`, `derived_status`, `knowledge_release_id`) وقيود تمنع حذف قرار اشتقاق أو حزمة إصدار مرتبطة بأحداث قائمة.
   7. كتابة اختبار يتحقق من تطبيق الهجرات صعوداً وهبوطاً على PostgreSQL، ومن رفض الحالات غير المطابقة، ومن منع إدراج مشتقين بنفس المفتاح الدلالي.
5. **الاعتماديات:** `P5-02`، `P5-03`.
6. **معايير القبول:**
   - [x] تطبيق هجرات `up` ثم `down` ثم `up` بنجاح دون أخطاء.
   - [x] تطابق قيود `CHECK` وحارس الانتقالات في SQL مع حالات `FSM` المعرفة في `P5-03`، بما فيها الحالات الجديدة.
   - [x] إثبات أن كل `NO_FINANCIAL_IMPACT` مرتبط إلزامياً بسجل `derivation_decisions` يحمل قاعدة وإصداراً وسبباً.
   - [x] إثبات فرادة المفتاح الدلالي `(tenant_id, company_id, parent_event_id, sub_idempotency_key)` ومنع التكرار عند إعادة التشغيل.
   - [x] تثبيت `knowledge_release_id` على الحدث المشتق وربطه بالإصدارات الخمسة.
