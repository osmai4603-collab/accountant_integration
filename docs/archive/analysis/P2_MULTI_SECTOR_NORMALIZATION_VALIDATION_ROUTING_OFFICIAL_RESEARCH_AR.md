# بحث مرجعي من المصادر الرسمية الموثوقة — الأولوية (2): فتح بوابة الدخول للأحداث المتعددة والقطاعات (`Normalization`, `Validation`, `Routing`)

> [!NOTE]
> **وثيقة بحث مؤرشفة (منتهية):** هذا البحث التمهيدي أُنجز واستُخدم كمرجع لمرحلة التنفيذ المقابلة. الخطة المنفذة: [../../archive/plans/P10-multi-sector-normalization-validation-routing.md](../../archive/plans/P10-multi-sector-normalization-validation-routing.md)، ودليل الإغلاق: [../../ard/P10-completion-report.md](../../ard/P10-completion-report.md). للحالة الحالية المعتمدة راجع [../../CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md).

- **تاريخ الإعداد:** 2026-12-03
- **الأولوية المستهدفة:** الأولوية رقم (2) في [POST_P8_EVALUATION_REVIEW_AR.md](./POST_P8_EVALUATION_REVIEW_AR.md)
- **الملفات المعنية في المشروع:**
  - [internal/normalization/normalizer.go](../../../internal/normalization/normalizer.go)
  - [internal/validation/validator.go](../../../internal/validation/validator.go)
  - [internal/routing/selector.go](../../../internal/routing/selector.go)
- **امتداد مرجعي في المشروع:** يبني على [NORMALIZATION_OFFICIAL_RESEARCH_AR.md](../../analysis/NORMALIZATION_OFFICIAL_RESEARCH_AR.md) و[VALIDATION_OFFICIAL_RESEARCH_AR.md](../../analysis/VALIDATION_OFFICIAL_RESEARCH_AR.md) و[CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md](../../analysis/CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md) ويوجهها لمرحلة التوسع متعدد القطاعات بعد `P8`.

---

## 1. الخلاصة التنفيذية

رغم نجاح `P5`–`P8` في بناء محرك اشتقاق (`0 / 1 / N`) وقواعد مالية وربط مشتق مرن، لا تزال **بوابة الدخول** في طبقة المعالجة مقيدة بحدث واحد فقط هو `pos / commerce.sale.completed / 1.0`:

- سجل التطبيع `NewDefaultRegistry()` لا يسجل إلا محولاً واحداً.
- المدقق `EconomicValidator.Validate` يرفض أي `EventType` غير `commerce.sale.completed`.
- الموجه `routing.Selector.Select` يرفض أي حدث آخر ويرجع مساراً وحيداً (`RouteJournalDraft`).

لتفعيل قدرات `UFIS` عبر قطاعات `POS` (المرتجعات والمشتريات) و`ERP` والمخزون والتصنيع والخدمات والزراعة دون تلويث قلب النظام بشروط `if/else` قطاعية، يجب اعتماد معايير إدارة العقود والتوافقية والتوجيه المعرفي الموثقة أدناه.

---

## 2. التأصيل من المصادر الرسمية الموثوقة

### 2.1 غلاف الأحداث وتحديد المخطط (`CNCF CloudEvents v1.0`)

- يعرّف معيار **CNCF CloudEvents v1.0** سمات السياق القياسية للحدث (`id`, `source`, `type`, `specversion`, `time`, `dataschema`, `datacontenttype`).
- **الدلالة التطبيقية:** استخدام سمة `type` (مثل `commerce.sale.completed`, `commerce.return.completed`, `procurement.purchase.received`, `inventory.adjustment.posted`, `manufacturing.production.completed`) مقترنة بـ `source` و`dataschema` (أو `SchemaVersion`) يتيح توجيه التطبيع والتحقق عبر **سجل مصنف (`Registry`)** دون تعديل منطق التنسيق (`Orchestration`).

### 2.2 سجل المخططات وسياسات التوافق (`Schema Registry & Versioning`)

- وفق إرشادات **Confluent Schema Registry / AWS Glue Schema Registry**، يجب أن يخضع تطور عقود الأحداث لسياسات توافق صريحة (`BACKWARD`, `FORWARD`, `FULL`, `BACKWARD_TRANSITIVE`).
- أي تغيير غير متوافق في بنية حمولة مصدر قطاعي يتطلب رقم `SchemaVersion` جديداً مسجلاً في `Registry` مع بقاء النسخة السابقة عاملة بالتوازي أثناء فترات الانتقال (`Co-existence`).

### 2.3 تقارير أخطاء التحقق المعيارية (`IETF RFC 9457 — Problem Details for HTTP APIs`)

- يعتمد `internal/validation/validator.go` بالفعل بنية **RFC 9457** (`application/problem+json` بحقول `type`, `title`, `status`, `detail` وامتداد `issues`).
- عند التوسع إلى أنواع أحداث متعددة، يفرض `RFC 9457` الحفاظ على تجميع جميع الأخطاء (`Aggregated Validation Issues`) مع تحديد مؤشر JSON الدقيق (`JSON Pointer` وفق `RFC 6901` مثل `/lines/0/quantity`) وتصنيف الخطأ (`SCHEMA_VIOLATION`, `ARITHMETIC_INVARIANT`, `DOMAIN_POLICY`) دون خلط التحقق البنيوي للحدث القطاعي بقواعد الاعتراف المحاسبي (`internal/rules`).

### 2.4 التطبيع عبر محول الرسائل المعياري (`EIP — Canonical Data Model & Message Translator`)

- في مرجع **Enterprise Integration Patterns (EIP)**، يظل `Message Translator` (المطبّع) مسؤولاً عن ترجمة صيغة المصدر الخاصة إلى `Canonical Data Model` (`EconomicEvent`).
- يوصي النمط بفصل **قواعد التحقق العامة للنموذج الموحد** (التوازن الحسابي، دقة العملة `Money`, وجود `EventID` و`Currency`) عن **قواعد التحقق الخاصة بنوع الحدث الاقتصادي** (مثلاً: في التصنيع قد توجد مدخلات ومخرجات مواد وتكاليف تحويل، بينما في الفاتورة الأولية `Proforma` قد لا يشترط نفس قيود التسوية النقدية).

### 2.5 التوجيه القائم على المحتوى والبيانات (`EIP — Content-Based Router` و`UFIS`)

- بدلاً من حصر `routing.Selector` في `commerce.sale.completed` فقط، يجب أن يحدد الموجه مسار المعالجة (`ProcessingRoute`) استناداً إلى فئة الحدث أو سياسة التهيئة (مثل `UFIS_DERIVATION` أو `JOURNAL_DRAFT` أو مسار `REVERSAL` / `ACCRUAL`) دون تضمين منطق قطاعي صلب داخل `Selector`.

---

## 3. خريطة التنفيذ المعمارية للتوسع متعدد القطاعات

1. **فصل `EconomicValidator` إلى طبقتين:**
   - **طبقة أساسية مشتركة (`Envelope & Money Invariants`):** تتحقق من `EventID`, `Currency` (`ISO 4217`), دقة `Money`, والزمن.
   - **سجل مدققات حسب نوع الحدث (`Validator Registry by EventType`):** يربط كل فئة أحداث (`sale`, `return`, `purchase`, `inventory`, `manufacturing`, `proforma`) بمدققها الدلالي دون رفض الأحداث الجديدة بجملة ثابتة.
2. **توسيع `normalization.Registry`:**
   - تسجيل محولات قياسية للعمليات القطاعية ذات الأولوية (`commerce.return.completed`, `procurement.invoice.posted`, `inventory.movement.posted`, `manufacturing.order.completed`, `commerce.proforma.issued`) بحيث تخرج جميعها إلى `contracts.EconomicEvent` موحد.
3. **توسيع `routing.Selector`:**
   - دعم خريطة مسارات (`Route Table`) أو توجيه قياسي يقبل فئات الأحداث المعتمدة ويوجهها إلى مسار `UFIS` أو `JOURNAL_DRAFT` وفق التهيئة.

---

## 4. المراجع الرسمية المعتمدة

1. **CNCF CloudEvents v1.0 Specification** — *Event Context Attributes & `dataschema` Versioning*.
2. **IETF RFC 9457** — *Problem Details for HTTP APIs* (and **RFC 6901** JSON Pointer).
3. **Confluent / Schema Registry Documentation** — *Schema Evolution and Compatibility (`BACKWARD_TRANSITIVE`)*.
4. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf)** — *Canonical Data Model, Message Translator, Content-Based Router*.
