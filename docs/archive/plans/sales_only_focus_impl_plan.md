# الخطة التنفيذية: حصر المنظومة في قطاع المبيعات وإتقانه بالكامل (`Sales-Only Focus & Completion`)

> [!NOTE]
> **وثيقة مؤرشفة:** الخطة منفذة ومتحققة. لا تُستخدم كمصدر للحالة الحالية؛ راجع [حالة المشروع المعتمدة](../../../CURRENT_PROJECT_STATUS.md).

- **الحالة:** منفذة ومتحققة
- **التاريخ:** 2026-12-08
- **النطاق:** المستودع الكامل `accountant_integration` (إزالة قطاعات `erp` / `wms` / `mes` + إتقان وإكمال قطاع `sales` ودورة `Order-to-Cash`)
- **المراجع الحاكمة:**
  - [كتالوج أحداث قطاع المبيعات](../../specifications/SALES_SECTOR_EVENT_CATALOG_AR.md)
  - [البحث التأصيلي لتوسعة قطاع المبيعات](../../analysis/SALES_SECTOR_EXPANSION_OFFICIAL_RESEARCH_AR.md)
  - [معايير الجاهزية الإنتاجية للتكاملات](../../operations/INTEGRATION_PLATFORM_PRODUCTION_READINESS.md)
  - [سجل تأهيل قطاع المبيعات](../../operations/integrations/sales-omnichannel-v1.yaml)

---

## 1. الملخص التنفيذي وقرار النطاق (`Scope Lock`)

تهدف هذه الخطة إلى تحويل طبقة التكامل `accountant_integration` من منظومة متعددة القطاعات غير مكتملة التفصيل إلى منظومة **متخصصة ومتقنة بالكامل لقطاع المبيعات فقط**، مع تأسيس **مصدر حقيقة واحد لتعريف القطاع** بحيث تُضاف أو تُعدّل جميع تفاصيل أي قطاع مستقبلي في مكان واحد فقط، وذلك عبر مسارين متلازمين:

1. **التقليص والتنظيف (Decommissioning):** إزالة قطاعات المشتريات (`erp`)، والمستودعات (`wms`)، والتصنيع (`mes`) من الكود والاختبارات والتوثيق التشغيلي النشط.
2. **التوحيد والإتقان (Single-Source Sector Definition & Completion):** تجميع تعريف القطاع الواحد (التطبيع، نوع المستند، قواعد التحقق، ومسار المعالجة) في مكان واحد، وسد الفجوات الحالية في أحداث المبيعات، وإكمال قواعد `UFIS` وربط الحسابات لدورة `Order-to-Cash`، وتأهيل الموصل إنتاجياً.

### نقطة حسم مطلوبة قبل التنفيذ على `pos` (`commerce.*`)

توجد حالياً 3 أحداث تحت المصدر `pos` (`commerce.sale.completed`, `commerce.return.completed`, `commerce.proforma.issued`) وتعتمد عليها اختبارات E2E الحالية ([sale_completed_e2e_test.go](../../../tests/e2e/sale_completed_e2e_test.go)) واختبارات `P2`. يجب اعتماد أحد الخيارين عند بدء التنفيذ:

- **الخيار (أ) — الموصى به مبدئياً:** إبقاء `pos` باعتباره قناة **مبيعات التجزئة (نقاط البيع)** ضمن مظلة المبيعات (`POS + Omnichannel/B2B Sales`) دون كسر اختبارات E2E القائمة.
- **الخيار (ب):** حذف `pos` (`commerce.*`) أيضاً وحصر المنظومة في أحداث `sales.*` الستة فقط بعد ترحيل اختبارات `P2`/E2E إلى `sales.invoice.posted` و`sales.credit_note.issued`.

---

## 2. مصفوفة المهام التنفيذية

| المعرّف | المرحلة | المهمة | المخاطرة | الاعتمادية | الملفات الرئيسية المستهدفة |
| --- | --- | --- | --- | --- | --- |
| `S1-01` | `S1` | حذف محولات `erp`/`wms`/`mes` وتنظيف سجل التطبيع | منخفضة | — | `internal/normalization/` |
| `S1-02` | `S1` | إزالة أحداث `erp`/`wms`/`mes` من المدقق ومُختار المسار | منخفضة | `S1-01` | `internal/validation/validator.go`, `internal/routing/selector.go` |
| `S1-03` | `S1` | تحديث الاختبارات وإضافة اختبارات رفض صريحة لغير المبيعات | منخفضة | `S1-02` | `normalizer_test.go`, `validator_test.go`, `selector_test.go`, `tests/contract/event_contract_test.go` |
| `S1-04` | `S1` | تحديث التوثيق التشغيلي والمرجعي النشط ليعكس المبيعات فقط | منخفضة | `S1-03` | `README.md`, `docs/operations/integrations/_template.yaml`, `docs/specifications/FUNCTIONAL_SPECIFICATIONS_AR.md` |
| `S2-01` | `S2` | تأسيس السجل القطاعي الموحد (`Single-Source Sector Registry`) | متوسطة | `S1-03` | `internal/sectors/` (جديد)، `normalizer.go`, `financial.go`, `validator.go`, `selector.go` |
| `S2-02` | `S2` | تعريف قطاع المبيعات بالكامل في مكان واحد وإصلاح فجوة `sales.advance.received` | متوسطة | `S2-01` | `internal/sectors/sales.go`, `internal/normalization/sales_sector.go`, `internal/normalization/financial.go` |
| `S2-03` | `S2` | تشديد الحقول الإلزامية والهوية وربط المستندات السببية في المبيعات | متوسطة | `S2-02` | `internal/sectors/sales.go`, `internal/normalization/sales_sector.go` |
| `S2-04` | `S2` | إحكام قواعد التحقق الحسابي والضريبي والكميات في `EconomicValidator` | متوسطة | `S2-03` | `internal/validation/validator.go`, `internal/validation/validator_test.go` |
| `S3-01` | `S3` | إكمال مصفوفة قواعد `UFIS` (`0/1/N`) وسياسات الترحيل والعكس للمبيعات | عالية | `S2-04` | `internal/rules/`, `internal/derivation/`, `internal/orchestration/` |
| `S3-02` | `S3` | إكمال قوالب ربط الحسابات والضرائب والخصومات والعملات (`Mapping & FX`) | عالية | `S3-01` | `internal/mapping/`, `migrations/` (إن لزم بيانات مرجعية) |
| `S4-01` | `S4` | اختبارات E2E وتكامل شاملة لدورة `Order-to-Cash` كاملة | متوسطة | `S3-02` | `tests/e2e/`, `tests/integration/`, `tests/contract/` |
| `S4-02` | `S4` | استكمال سجل التأهيل الإنتاجي لقطاع المبيعات واعتماد المالكين | منخفضة | `S4-01` | `docs/operations/integrations/sales-omnichannel-v1.yaml` |
| `S4-03` | `S4` | التحقق النهائي الشامل وتحديث حالة المشروع | منخفضة | `S4-02` | `CURRENT_PROJECT_STATUS.md`, `Makefile` (`vet`, `test`, `test-race`) |

---

## 3. التفاصيل التنفيذية لكل مرحلة

### المرحلة 1 (`S1`): إزالة القطاعات غير المستهدفة وتنظيف السجلات

#### `S1-01` — حذف محولات القطاعات غير المستهدفة

- **الإجراءات:**
  1. حذف الملفات التالية من `internal/normalization/`:
     - `internal/normalization/procurement.go`
     - `internal/normalization/inventory.go`
     - `internal/normalization/manufacturing.go`
  2. تعديل `NewDefaultRegistry()` في [normalizer.go](../../../internal/normalization/normalizer.go#L36-L51) لإزالة المفاتيح:
     - `{"erp", "procurement.invoice.posted", "1.0"}`
     - `{"wms", "inventory.movement.posted", "1.0"}`
     - `{"mes", "manufacturing.order.completed", "1.0"}`
  3. تعديل `documentType(eventType)` في [financial.go](../../../internal/normalization/financial.go#L133-L162) لإزالة الحالات الخاصة بـ `procurement.invoice.posted` و`inventory.movement.posted` و`manufacturing.order.completed`.

#### `S1-02` — تنظيف المدقق ومُختار المسار

- **الإجراءات:**
  1. إزالة `"procurement.invoice.posted"`, `"inventory.movement.posted"`, `"manufacturing.order.completed"` من قائمة التهيئة في `NewValidator()` داخل [validator.go](../../../internal/validation/validator.go#L49-L68).
  2. إزالة الأحداث الثلاثة نفسها من قائمة التهيئة في `NewSelector()` داخل [selector.go](../../../internal/routing/selector.go#L26-L45).

#### `S1-03` — تحديث الاختبارات وإضافة اختبارات الرفض الصريحة

- **الإجراءات:**
  1. إزالة حالات الاختبار المعتمدة على `erp`/`wms`/`mes` من:
     - [normalizer_test.go](../../../internal/normalization/normalizer_test.go#L55-L80)
     - [validator_test.go](../../../internal/validation/validator_test.go#L93-L95)
     - [selector_test.go](../../../internal/routing/selector_test.go#L33-L35)
     - [event_contract_test.go](../../../tests/contract/event_contract_test.go#L144-L146)
  2. إضافة اختبارات رفض صريحة في الحزم الثلاث تؤكد أن إرسال أي حدث من `erp` أو `wms` أو `mes` يعيد:
     - `ErrMissingTransformer` في `normalization`
     - خطأ تحقق `422` في `validation`
     - `ErrUnsupportedRoute` في `routing`

#### `S1-04` — تنظيف التوثيق النشط

- **الإجراءات:**
  1. تحديث [README.md](../../../README.md) لتوضيح أن الطبقة مخصصة لقطاع المبيعات فقط (وذكر مصير `pos` وفق قرار النطاق).
  2. تحديث [\_template.yaml](../../operations/integrations/_template.yaml) ليعكس القيم القطاعية المعتمدة بعد الحذف.
  3. تحديث النطاق في [FUNCTIONAL_SPECIFICATIONS_AR.md](../../specifications/FUNCTIONAL_SPECIFICATIONS_AR.md) مع الإبقاء على `docs/archive/` دون تعديل كسجل تاريخي.

---

### المرحلة 2 (`S2`): السجل القطاعي الموحد وإتقان قطاع المبيعات (`sales.*`)

#### `S2-01` — تأسيس السجل القطاعي الموحد (`Single-Source Sector Registry`)

- **المشكلة الحالية:** تفاصيل كل قطاع مبعثرة حالياً في 4 مواضع منفصلة (`NewDefaultRegistry()` في `normalizer.go`، و`documentType()` في `financial.go`، و`NewValidator()` في `validator.go`، و`NewSelector()` في `selector.go`)، مما يجعل إضافة أي قطاع جديد عرضة للنسيان والانجراف بين الطبقات.
- **الإجراءات:**
  1. إنشاء حزمة موحدة (مثل `internal/sectors`) تعرف عقد القطاع `SectorDefinition` بحيث يضم في مكان واحد كل تفاصيل القطاع وأحداثه:
     - `SectorID` و`SourceSystem` و`SchemaVersion`
     - قائمة الأحداث `[]EventDefinition`، ولكل حدث: `EventType`, `DocumentType`, `Normalizer` (`Transformer`), `ValidationPolicy` (`RequireLines`, الحقول/الأطراف الإلزامية والمحظورة، قواعد الإشارات)، و`ProcessingRoute` (`RouteJournalDraft`).
  2. ربط `NewDefaultRegistry()` و`documentType()` و`NewValidator()` و`NewSelector()` بهذا السجل الموحد تلقائياً، بحيث **تتم إضافة أي قطاع جديد مستقبلاً بإنشاء ملف تعريف القطاع وتسجيله في السجل الموحد فقط** دون أي تعديل يدوي في `normalizer.go` أو `financial.go` أو `validator.go` أو `selector.go`.
  3. إضافة اختبار اتساق (`Contract/Parity Test`) يضمن أن كل حدث مسجل في `internal/sectors` يملك تلقائياً: محول تطبيع، ونوع مستند، وسياسة تحقق، ومسار توجيه.

#### `S2-02` — تعريف قطاع المبيعات في مكان واحد ومعالجة فجوة `sales.advance.received`

- **المشكلة المرصودة:** يضبط [validator.go](../../../internal/validation/validator.go#L66) سياسة `sales.advance.received` على `RequireLines: false`، بينما يشترط [financial.go](../../../internal/normalization/financial.go#L60) وجود `source.Lines != nil`، مما يؤدي لرفض الدفعة المقدمة إذا أُرسلت بدون مصفوفة `lines`.
- **الإجراءات:**
  1. تجميع تعريف أحداث المبيعات الستة كاملةً داخل ملف قطاعي واحد (مثل `internal/sectors/sales.go`).
  2. تعديل منطق التطبيع في [sales_sector.go](../../../internal/normalization/sales_sector.go) و[financial.go](../../../internal/normalization/financial.go) بحيث يقرأ سياسة الحدث (`RequireLines`)، ويسمح بغياب `lines` (أو كونها فارغة `[]`) لحدث `sales.advance.received` فقط، مع اشتراط وجود `totals` صالحة ومبلغ إجمالي موجب.
  3. إضافة اختبار وحدة يغطي إرسال `sales.advance.received` بدون حقل `lines` وبحقل `"lines": []`.

#### `S2-03` — تشديد الهوية وربط المستندات السببية في أحداث المبيعات

- **الإجراءات:**
  1. تطبيق تحقق إلزامي على أحداث `sales.*` الستة انطلاقاً من تعريف القطاع في `internal/sectors/sales.go`:
     - اشتراط وجود `document_id` (أو `sale_id`) وعدم قبوله فارغاً.
     - اشتراط وجود `customer_ref` وتوليد `PartyRef{Role: "customer", ...}`.
     - رفض الحمولة إذا احتوت على `supplier_ref` في حدث مبيعات (لمنع خلط المورد بالعميل).
  2. دعم ربط المستندات المرجعية المرتبطة سببياً في `EconomicEvent.Documents` (مثل `original_invoice_id` أو `reference_document_id` في `sales.credit_note.issued` و`sales.debit_note.issued`، و`order_id` في `sales.delivery.completed` و`sales.invoice.posted`) لضمان تتبع سلسلة `Order-to-Cash`.

#### `S2-04` — إحكام التحقق الحسابي والمالي

- **الإجراءات:**
  1. التحقق في [validator.go](../../../internal/validation/validator.go) من أن الكميات (`quantity > 0`) وأسعار الوحدة (`unit_price >= 0`) وصافي السطر (`net_amount >= 0`) في سطور المبيعات لا تحمل قيماً سالبة مخفية (على أن يُعبَّر عن المرتجع عبر نوع الحدث `sales.credit_note.issued` وليس بأرقام سالبة عشوائية).
  2. التحقق من اتساق مجموع الضرائب (`sum(taxes.amount) == totals.tax`) ومجموع الخصومات (`sum(discounts.amount) == totals.discount`) ودقة العملة الصغرى عبر `contracts.NewMoney`.

---

### المرحلة 3 (`S3`): إكمال قواعد `UFIS` وربط الحسابات لدورة المبيعات (`Order-to-Cash`)

#### `S3-01` — مصفوفة قواعد `UFIS` للأحداث الستة

اعتماد وتوثيق قواعد الاشتقاق المحاسبي لكل حدث في قطاع `sales` وفق [SALES_SECTOR_EVENT_CATALOG_AR.md](../../specifications/SALES_SECTOR_EVENT_CATALOG_AR.md):

| الحدث | الأثر المحاسبي (`0/1/N`) | القيد المحاسبي المستهدف | سياسة الترحيل / العكس |
| --- | --- | --- | --- |
| `sales.order.confirmed` | `0` (`NO_IMPACT`) | لا قيد مالي (يُوثَّق بـ `DerivationDecision`) | — |
| `sales.delivery.completed` | `1` أو `N` | من حـ/ تكلفة البضاعة المباعة (`COGS`) إلى حـ/ المخزون (أو إثبات إيراد عند التسليم حسب السياسة) | `ATOMIC` |
| `sales.invoice.posted` | `N` | من حـ/ الذمم المدينة (أو النقدية) إلى مذكورين: حـ/ إيرادات المبيعات + حـ/ ضريبة القيمة المضافة المستحقة (+ قيد `COGS` اختيارياً) | `ATOMIC` |
| `sales.credit_note.issued` | `N` | عكس الإيراد/مرتجع مبيعات + عكس الضريبة + تخفيض الذمم المدينة | `REVERSE` / `COMPENSATE` |
| `sales.debit_note.issued` | `N` | زيادة الذمم المدينة + إيراد إضافي + ضريبة إضافية | `ATOMIC` |
| `sales.advance.received` | `1` أو `N` | من حـ/ النقدية أو البنك إلى حـ/ التزام عقد / إيراد مؤجل (+ ضريبة الدفعة المقدمة إن وُجدت) | `ATOMIC` |

#### `S3-02` — قوالب الربط والضرائب والعملات (`Mapping & FX`)

- **الإجراءات:**
  1. تجهيز والتحقق من قوالب `mapping` لربط بنود المبيعات (صنف، فئة، قناة بيع، مركز تكلفة، فرع) بحسابات الإيرادات والذمم والضرائب.
  2. تغطية حالات ضريبة القيمة المضافة: النسبة القياسية (`VAT15`)، النسبة الصفرية (`ZERO`)، والمعفى (`EXEMPT`).
  3. التحقق من معالجة الخصم التجاري على مستوى السطر والفاتورة، وفروق العملات الأجنبية (`FX`) باستخدام `migrations/000009_p11_fx_rates.up.sql`.

---

### المرحلة 4 (`S4`): الاختبارات الشاملة والتأهيل الإنتاجي

#### `S4-01` — اختبارات E2E وتكامل دورة `Order-to-Cash`

- **الإجراءات:**
  1. إنشاء سيناريو E2E كامل في `tests/e2e/` يغطي تسلسل المبيعات:
     - `sales.advance.received` ← `sales.order.confirmed` ← `sales.delivery.completed` ← `sales.invoice.posted` ← `sales.credit_note.issued` ← `sales.debit_note.issued`.
  2. التحقق من عمل المسارات الثلاثة للاستقبال مع المبيعات: `Webhook` (`HMAC-SHA256`)، `REST Pull`، و`Batch Import` (`CSV`/`JSONL`).
  3. اختبار حالات الاستثناء: تكرار `Idempotency-Key` بنفس الحمولة (`202`) وبحمولة مختلفة (`409 Conflict`)، العزل في `DLQ` عند فشل حتمي، إعادة التشغيل `Replay` من `cmd/admin`، وإغلاق فروق المطابقة (`Reconciliation`).

#### `S4-02` — إكمال سجل التأهيل الإنتاجي

- **الإجراءات:**
  1. تحديث [sales-omnichannel-v1.yaml](../../operations/integrations/sales-omnichannel-v1.yaml):
     - تعبئة المالكين (`platform_owner`, `integration_owner`, `sector_owner`, `accounting_owner`, `security_owner`, `qa_owner`, `operations_owner`).
     - تحويل جميع اختبارات قسم `verification` من `NOT_RUN` إلى `PASS` مع ربط الأدلة.
     - الحصول على اعتماد `accounting_owner_approval: "APPROVED"` ونقل `approval.status` إلى `APPROVED`.

#### `S4-03` — بوابة التحقق النهائية وإغلاق الحالة

- **الأوامر الإلزامية قبل إعلان الإتمام:**

  ```bash
  make vet
  make test
  make test-race
  ```

- **التحقق من الهجرات والتشغيل:** تشغيل اختبارات PostgreSQL عند توفر `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` (`go test ./... -count=1`).
- **تحديث المرجع المعتمد:** تحديث [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) ليعكس حصر المنظومة في قطاع المبيعات واكتمال مراحله.

---

## 4. معايير القبول النهائية (Definition of Done)

1. **صفر آثار للقطاعات المحذوفة:** عدم وجود أي محول أو نوع حدث مسجل لـ `erp`/`procurement`, `wms`/`inventory`, `mes`/`manufacturing` في `internal/normalization`, `internal/validation`, `internal/routing`، ورفضها صراحةً في الاختبارات.
2. **نقطة تعريف واحدة لكل قطاع:** إضافة أي قطاع جديد مستقبلاً تتم عبر تعريف القطاع في مكان واحد فقط (`internal/sectors`) وتغذّي تلقائياً التطبيع ونوع المستند والتحقق والتوجيه دون تكرار قوائم الأحداث في الطبقات الأربع.
3. **اكتمال أحداث المبيعات الستة:** جميع أحداث `sales.*` (بما فيها `sales.advance.received` بدون `lines`) تمر بسلاسة من الاستقبال إلى التطبيع والتحقق والاشتقاق والترحيل.
4. **اجتياز الاختبارات دون استثناء:** نجاح `make vet`, `make test`, `make test-race` بنسبة 100% دون تخطٍ أو إضعاف للتأكيدات.
5. **اعتماد الجاهزية الإنتاجية:** إغلاق [sales-omnichannel-v1.yaml](../../operations/integrations/sales-omnichannel-v1.yaml) بحالة `APPROVED`.
