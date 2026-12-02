# تفاصيل المرحلة `P5` — التأسيس المرجعي وحسم القرارات والمستودعات المعرفية

- **المرجع الرئيسي:** [ufis_impl_plan.md](./ufis_impl_plan.md)
- **هدف المرحلة:** حسم الأسئلة المعمارية (`ADQ-01`..`ADQ-06`)، وسد فجوة المراجع المالية القياسية (`ISO 20022`, `IFRS`, `XBRL`, `SBVR`)، وتصميم المستودعات المعرفية الأربعة، وتوسيع العقود ومخطط قاعدة البيانات لدعم `0 / 1 / N`.
- **الاعتماد على المرحلة السابقة:** **لا تبدأ أي مهمة في `P5` قبل اكتمال جميع مهام المرحلة `P4` واعتمادها رسمياً في [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md).**

---

## `P5-01` — الأبحاث المرجعية التكميلية وحسم القرارات المعمارية (`ADQ-01`..`ADQ-06`)

1. **المشكلة التي تحلها:** تفتقر أبحاث `docs/analysis/` الحالية إلى تأصيل المراجع المالية المتخصصة (`ISO 20022`, `IFRS Conceptual Framework`, `XBRL Glossary`, `OMG SBVR`)، كما توجد 6 قرارات معمارية مفتوحة (`ADQ-01`..`ADQ-06`) تمنع البدء الآمن للتصميم والتنفيذ.
2. **الهدف الذي تحققه:** إنتاج بحث مرجعي تكميلي يربط تلك المراجع الأربعة ببيئة `accountant_integration`، وتثبيت قرارات `ADQ-01`..`ADQ-06` بموافقة المستخدم الصريحة قبل أي تعديل برمجي.
3. **نطاق المهمة:**
   - *داخل النطاق:* إعداد وثيقة بحث مرجعي في `docs/analysis/` للمعايير الأربعة، وتحديث جدول `ADQ-01`..`ADQ-06` في [ufis_impl_plan.md](./ufis_impl_plan.md) بالقرارات المعتمدة.
   - *خارج النطاق:* كتابة أي كود Go أو إنشاء هجرات SQL.
4. **خطوات التنفيذ:**
   1. توثيق إسقاط `ISO 20022` (تعريف الأحداث والبيانات)، و`IFRS Conceptual Framework` (شروط الاعتراف والقياس)، و`XBRL Glossary` (دلالات العناصر المالية)، و`OMG SBVR` (صياغة قواعد العمل) في ملف `docs/analysis/UFIS_STANDARDS_COMPLEMENT_AR.md`.
   2. عرض خيارات `ADQ-01`..`ADQ-06` على المستخدم وتثبيت الاختيارات المعتمدة ومبرراتها في سجل تغييرات الخطة.
5. **الاعتماديات:** اعتماد المرحلة `P4` رسمياً في [vertical_slice_impl_plan.md](./vertical_slice_impl_plan.md).
6. **معايير القبول:**
   - [ ] وجود وثيقة `docs/analysis/UFIS_STANDARDS_COMPLEMENT_AR.md` تغطي المراجع الأربعة ومواءمتها مع `accountant_integration`.
   - [ ] حسم جميع البنود `ADQ-01`..`ADQ-06` وتوثيق موافقة المستخدم عليها.

---

## `P5-02` — مواصفة المستودعات المعرفية الأربعة ونموذج الارتباط المرجعي

1. **المشكلة التي تحلها:** لا توجد مواصفة تقنية توحد بنية المستودعات الأربعة (`Events`, `Data`, `Rules`, `Mapping`) وتمنع تداخلها أو نسخ تعريفات بعضها داخل بعض.
2. **الهدف الذي تحققه:** إصدار مواصفة معمارية وتعاقدية دقيقة تحدد مخطط كل مستودع، ومعرفاته الثابتة، وآلية الإصدارات المؤرخة (`Effective-Dated`)، وعلاقته بمسارات المعالجة.
3. **نطاق المهمة:**
   - *داخل النطاق:* إنشاء `docs/architecture/UFIS_DICTIONARIES_SPEC_AR.md` يغطي المستودعات الأربعة ومثال فاتورة البيع (`0 / 1 / N`) وربطه بـ `JournalDraft`.
   - *خارج النطاق:* تعديل كود `internal/contracts` أو كتابة SQL.
4. **خطوات التنفيذ:**
   1. تعريف هيكل `Unified Financial Events Dictionary` (معرف الحدث المالي، التصنيف، المعنى، مرجع `ISO 20022 / XBRL`).
   2. تعريف هيكل `Unified Financial Data Dictionary` (عناصر البيانات القياسية والدقة المالية وفق `Money` و`ISO 4217`).
   3. تعريف هيكل `Financial Rules Dictionary` (شروط الأهلية والاعتراف والقياس والعكس بصيغة حتمية قابلة للاختبار).
   4. تعريف هيكل `Accounting Mapping Dictionary` (المعالجة المحاسبية، تحديد الحسابات والأبعاد، منفصلاً عن شروط الاعتراف).
   5. توثيق آلية الترابط عبر `IDs` ثابتة و`Version Pinning`.
5. **الاعتماديات:** `P5-01`.
6. **معايير القبول:**
   - [ ] اعتماد مواصفة `docs/architecture/UFIS_DICTIONARIES_SPEC_AR.md` متضمنةً المستودعات الأربعة دون خلط بين `Rules` و`Mapping`.
   - [ ] توثيق مسار التحول من `OperationalEvent` إلى `0` أو `1` أو `N` `DerivedFinancialEvent` مع مفاتيح `Idempotency` الفرعية.

---

## `P5-03` — توسيع `internal/contracts` بعقود `OperationalEvent` و`DerivedFinancialEvent` وحالات `FSM`

1. **المشكلة التي تحلها:** العقود الحالية في `internal/contracts` تفترض مساراً خطياً `1-to-1` ولا تمثّل الأحداث المالية المشتقة أو حالة «لا أثر مالي (`NO_FINANCIAL_IMPACT`)».
2. **الهدف الذي تحققه:** توسيع `internal/contracts` بعقود الأحداث التشغيلية والمشتقة وحالات دورة الحياة الجديدة مع الحفاظ التام على `Zero-Dependency` والتوافق للخلف (`BACKWARD_TRANSITIVE`).
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/contracts/*` (أنواع `DerivedFinancialEvent`، `DerivationOutcome`، حالات `FSM` مثل `NO_FINANCIAL_IMPACT` و`DERIVED_SPLIT`، واختبارات الوحدة).
   - *خارج النطاق:* أي اعتماد على `pgx` أو `sdk.Engine` أو تعديل `migrations/*`.
4. **خطوات التنفيذ:**
   1. إضافة تعريف `DerivedFinancialEvent` وحقول الأنساب (`ParentEventID`, `DerivedSeq`, `SubIdempotencyKey`, `FinancialEventCode`, `RuleVersion`, `DictionaryVersion`).
   2. تحديث `EventStatus` والانتقالات المسموحة في `FSM` لدعم `0` أثر مالي (`NO_FINANCIAL_IMPACT` كحالة طرفية صحيحة) وتفرّع `N` أحداث.
   3. كتابة اختبارات وحدة تثبت انتقالات `FSM` والحفاظ على توافق العقود السابقة (`P1/P2`).
5. **الاعتماديات:** `P5-01`، `P5-02`.
6. **معايير القبول:**
   - [ ] اجتياز `go test ./internal/contracts/...` بنجاح كامل.
   - [ ] إثبات خلو `internal/contracts` من أي اعتماد خارجي (`Zero-Dependency`) وبقاء اختبارات `P1/P2` الحالية ناجحة.

---

## `P5-04` — هجرات قاعدة البيانات لمستودعات UFIS وجدول `derived_financial_events`

1. **المشكلة التي تحلها:** لا توجد جداول في PostgreSQL لتخزين المستودعات المؤرخة (`Rules` / `Mapping`) أو تتبع الأحداث المالية المشتقة (`0 / 1 / N`) المرتبطة بـ `inbox_events`.
2. **الهدف الذي تحققه:** إنشاء هجرات SQL آمنة ذهاباً وإياباً تضيف جداول المستودعات المؤرخة وجدول `derived_financial_events` بقيود فرادة تمنع التكرار.
3. **نطاق المهمة:**
   - *داخل النطاق:* `migrations/*` واختبارات مخطط `internal/persistence/postgres/ufis_schema_test.go`.
   - *خارج النطاق:* تعديل بيانات أحداث `P1`–`P4` القائمة أو كود `internal/contracts`.
4. **خطوات التنفيذ:**
   1. إنشاء هجرة `up` و`down` لجداول `ufis_financial_events_catalog`، `ufis_financial_rules`، `ufis_accounting_mappings` (بحقول `version`, `effective_from`, `effective_to`, `is_active` ومنع التداخل الزمني).
   2. إنشاء جدول `derived_financial_events` مرتبطاً بـ `inbox_events(event_id)` مع قيد فرادة على `(tenant_id, company_id, parent_event_id, sub_idempotency_key)`.
   3. كتابة اختبار يتحقق من تطبيق الهجرات صعوداً وهبوطاً على PostgreSQL.
5. **الاعتماديات:** `P5-02`، `P5-03`.
6. **معايير القبول:**
   - [ ] تطبيق هجرات `up` ثم `down` ثم `up` بنجاح دون أخطاء.
   - [ ] تطابق قيود `CHECK` في SQL مع حالات `FSM` المعرفة في `P5-03`.
