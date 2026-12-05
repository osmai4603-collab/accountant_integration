# تفاصيل المرحلة `P10` — فتح بوابة الدخول للأحداث المتعددة والقطاعات (`Normalization`, `Validation`, `Routing`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الحالة:** مكتملة ومتحقق منها بتاريخ 2026-12-04.
- **المرجع البحثي:** [P2_MULTI_SECTOR_NORMALIZATION_VALIDATION_ROUTING_OFFICIAL_RESEARCH_AR.md](../../analysis/P2_MULTI_SECTOR_NORMALIZATION_VALIDATION_ROUTING_OFFICIAL_RESEARCH_AR.md)
- **هدف المرحلة:** إزالة القيد الصلب على حدث `commerce.sale.completed` في بوابة الدخول (`Normalization -> Validation -> Routing`) لتفعيل محرك `UFIS (0/1/N)` عبر قطاعات المبيعات والمرتجعات والمشتريات والمخزون والتصنيع والخدمات.
- **الاعتماد على المرحلة السابقة:** `P8` (معتمدة)؛ يُنصح بتنفيذها بعد `P9` أو بالتوازي معها في حزم مستقلة.

---

## `P10-01` — تفكيك `EconomicValidator` إلى قواعد أساسية مشتركة ومدققات مسجلة حسب نوع الحدث

- **حالة المهمة:** منفذة ومتحقق منها.

1. **المشكلة التي تحلها:** يرفض `EconomicValidator.Validate` في [internal/validation/validator.go](../../../internal/validation/validator.go) أي حدث لا يطابق `commerce.sale.completed`، مما يمنع مرور أي حدث قطاعي آخر إلى `UFISProcessor`.
2. **الهدف الذي تحققه:** بناء سجل مدققات (`Validator Registry`) يفصل الثوابت العامة للنموذج الاقتصادي (`EventID`, `Currency`, `Money Precision`, `Timestamps`) عن القواعد البنيوية الخاصة بكل نوع حدث، مع الحفاظ على مخرجات `RFC 9457 Problem Details`.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/validation/*` واختباراتها.
   - *خارج النطاق:* قواعد الاعتراف المحاسبي (`internal/rules`) أو تغيير `contracts.EconomicEvent` بما يكسر التوافق للخلف.
4. **خطوات التنفيذ:**
   1. استخراج التحقق الأساسي المشترك (`validateEnvelopeAndMoneyInvariants`) ليشمل `EventID`, `Currency` (`ISO 4217`), دقة `Money`, و`EffectiveAt`/`OccurredAt`.
   2. إنشاء سجل مدققات حسب `EventType` (مثل `commerce.sale.completed`, `commerce.return.completed`, `commerce.proforma.issued`, `procurement.invoice.posted`, `inventory.movement.posted`, `manufacturing.order.completed`) بحيث يرفض `Fail-Closed` فقط الأنواع غير المسجلة.
   3. كتابة اختبارات وحدة لكل فئة أحداث تثبت إرجاع `ValidationReport` متوافق مع `RFC 9457` ومؤشرات `JSON Pointer` دقيقة.
5. **الاعتماديات:** `P8` (معتمدة).
6. **معايير القبول:**
   - [x] بقاء جميع اختبارات `commerce.sale.completed` الحالية ناجحة دون انحدار.
   - [x] دعم التحقق البنيوي للفواتير الأولية، والمرتجعات، والمشتريات، والمخزون، والتصنيع عبر سجل قابل للتوسيع.
   - [x] نجاح `go test -race ./internal/validation/...`.

---

## `P10-02` — توسيع `normalization.Registry` بمحولات قطاعية قياسية

- **حالة المهمة:** منفذة ومتحقق منها.

1. **المشكلة التي تحلها:** لا تسجل `NewDefaultRegistry()` في [internal/normalization/normalizer.go](../../../internal/normalization/normalizer.go) إلا محولاً واحداً (`pos / commerce.sale.completed / 1.0`).
2. **الهدف الذي تحققه:** توفير محولات قياسية تترجم حمولات القطاعات والعمليات الجديدة إلى `contracts.EconomicEvent` الموحد دون تسريب منطق المصدر إلى الطبقات الداخلية.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/normalization/*` وتحديث `NewDefaultRegistry()` واختباراتها.
   - *خارج النطاق:* كود الموصلات (`internal/connectors`) أو التوجيه المحاسبي.
4. **خطوات التنفيذ:**
   1. تقسيم [normalizer.go](../../../internal/normalization/normalizer.go) إلى ملفات منظمة حسب المجال (`sale.go`, `return.go`, `procurement.go`, `inventory.go`, `manufacturing.go`) مع دوال مساعدة مشتركة لبناء `EconomicEvent` و`Money` ومنع التكرار.
   2. تسجيل المحولات الجديدة في `NewDefaultRegistry()` بمفاتيح `(SourceSystem, EventType, SchemaVersion)` واضحة (مع دعم مصادر مثل `pos` و`erp` و`wms` / `mes` أو نموذج حمولة موحد لكل نوع).
   3. كتابة اختبارات وحدة تغطي الحالات الصحيحة، والحقول المفقودة، وإصدارات العقود غير المدعومة (`ErrUnsupportedContractVersion`).
5. **الاعتماديات:** `P10-01` (توافق أسماء أنواع الأحداث).
6. **معايير القبول:**
   - [x] تسجيل محولات المبيعات، المرتجعات، الفواتير الأولية، المشتريات، المخزون، والتصنيع في `NewDefaultRegistry()`.
   - [x] عدم وجود تكرار لمنطق تحويل المبالغ والغلاف بين المحولات.
   - [x] نجاح `go test -race ./internal/normalization/...`.

---

## `P10-03` — توسيع `routing.Selector` لدعم التوجيه متعدد المسارات والأنواع

- **حالة المهمة:** منفذة ومتحقق منها.

1. **المشكلة التي تحلها:** يرفض [internal/routing/selector.go](../../../internal/routing/selector.go) أي حدث غير `commerce.sale.completed` ويرجع مساراً وحيداً (`RouteJournalDraft`).
2. **الهدف الذي تحققه:** تحويل `routing.Selector` إلى موجه قائم على جدول مسارات (`Route Table`) يدعم جميع أنواع الأحداث المعتمدة ويوجهها لمسار `UFIS` أو `JOURNAL_DRAFT` دون شروط قطاعية صلبة في `Orchestration`.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/routing/*`، والتحقق من التوافق مع `internal/orchestration/ufis_processor.go`، واختبارات الوحدة.
   - *خارج النطاق:* تعديل `accountant_engine` أو `internal/rules`.
4. **خطوات التنفيذ:**
   1. تعريف جدول توجيه قابل للتكوين (`map[string]ProcessingRoute`) مع الحفاظ على `NewSelector()` متوافقاً للخلف.
   2. ربط الأنواع الجديدة المعتمدة بمسارها المناسب (`RouteJournalDraft` أو `RouteUFISDerivation` عند الحاجة) مع رفض أي نوع غير مسجل (`ErrUnsupportedRoute`).
   3. كتابة اختبارات تكاملية خفيفة في `internal/orchestration/ufis_processor_test.go` تثبت مرور حدث غير `sale.completed` (مثل `commerce.return.completed` أو `commerce.proforma.issued`) عبر `Normalization -> Validation -> Routing -> Derivation -> Rules -> Mapping`.
5. **الاعتماديات:** `P10-01`, `P10-02`.
6. **معايير القبول:**
   - [x] مرور حدث غير `commerce.sale.completed` من `Normalization` حتى `UFISProcessor` في الاختبارات.
   - [x] عدم وجود `if/else` قطاعية داخل `internal/orchestration/`.
   - [x] نجاح `go test -race ./internal/routing/... ./internal/orchestration/...`.

## الاعتماديات والتوازي

| المسار | المهام | الاعتمادية |
| --- | --- | --- |
| التحقق | `P10-01` | تأسيس أسماء أنواع الأحداث وسياسات التحقق أولاً. |
| التطبيع | `P10-02` | يعتمد على أسماء الأنواع المتفق عليها في `P10-01`؛ تحويلات كل مجال مستقلة داخلياً. |
| التوجيه | `P10-03` | يمكن تطوير جدول الموجه بالتوازي مع محولات `P10-02` بعد تثبيت أسماء الأنواع؛ اختبار UFIS التكاملي يتطلب اكتمال الاثنين. |
| التحقق النهائي | اختبارات `-race` والبناء الكامل وتوثيق الإغلاق | بعد اكتمال المهام الثلاث. |

تنفيذ هذه المرحلة لم يتضمن أعمالاً خارج نطاق P10؛ لا توجد تعديلات على `internal/rules` أو `accountant_engine`.
