# بحث مرجعي ومقارن: تأصيل مفاهيم UFIS في المصادر الرسمية الموثقة بمشروع `accountant_integration`

- **تاريخ الإعداد:** 2026-12-02
- **نطاق البحث:** مطابقة مفاهيم معمارية **UFIS (Unified Financial Integration System)** — المستودعات المعرفية الأربعة، علاقة `0 / 1 / N` بين الحدث التشغيلي والحدث المالي، الفصل الحاسم بين `Financial Rules` و`Accounting Mapping`، والتكامل مع طبقة المعالجة — مع الوثائق المعمارية والأبحاث الرسمية الموثقة داخل المشروع (`docs/architecture/`، `docs/analysis/`، `docs/references/`) والواقع الكودي الحالي.

---

## 1. الخلاصة التنفيذية

تُظهر مراجعة الوثائق والأبحاث الرسمية الموثقة في مشروع `accountant_integration` أن **المبادئ الجوهرية التي يقوم عليها تصور UFIS مؤصّلة وموثقة بالفعل في البنية المرجعية للمشروع** عبر معايير عالمية معتمدة (مثل `DDD`، `EIP`، `CloudEvents`، `OASIS UBL 2.3`، `EN 16931`، `ISO 4217`، `ISO 8000`، `DAMA-DMBOK`، `W3C PROV-DM`، وأنماط مارتن فاولر الزمنية والمالية).

في المقابل، تكشف المقارنة عن **فجوتين رئيسيتين** بين مستوى التأصيل النظري في الوثائق وبين الوضع التنفيذي والمراجع المذكورة في مقترح UFIS:

1. **فجوة مصادر معيارية مالية متخصصة:** الوثائق الحالية لم تدرج بعد المراجع الخمسة الخاصة بهندسة المعرفة المالية القياسية (`ISO 20022 Financial Repository & Data Dictionary`، `IFRS Conceptual Framework`، `XBRL Glossary`، `OMG SBVR`) ضمن أبحاث `docs/analysis/`.
2. **فجوة تنفيذية مؤجلة لما بعد `P4`:** التنفيذ الحالي في `accountant_integration` (المراحل `P1`–`P4`) يركّز على طبقة المعالجة التنفيذية والاعتمادية، ويفترض في [mapper.go](../../internal/mapping/mapper.go#L43-L78) علاقة `1-to-1` بين الحدث الاقتصادي وأمر القيد (`EngineCommand`) دون فصل مستقل لطبقة اشتقاق الأحداث (`0 / 1 / N`) وقواعد الاعتراف (`Financial Rules`).

---

## 2. مصفوفة المطابقة بين مفاهيم UFIS والمصادر الموثقة في المشروع

| مفهوم UFIS | ما يقابله في وثائق المشروع الموثقة | المعايير والمصادر الرسمية المعتمدة في الوثيقة |
| :--- | :--- | :--- |
| **فصل الحدث التشغيلي عن الحدث المالي (`0 / 1 / N`)** | تمثيل العملية كما حدثت في النظام القطاعي *قبل تفسيرها محاسبياً*، ومنع مساواة الفوترة أو حركة المخزون تلقائياً بالبيع أو الاعتراف بالإيراد؛ مع فصل الأوقات الثلاثة (`occurred_at` ≠ `effective_at` ≠ `received_at`). | [accountant-integration-architecture-spec-ar.md (§6.3–§6.4)](../architecture/accountant-integration-architecture-spec-ar.md#L261-L298)<br>[CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md (§3.2)](./CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md#L75-L85) (`CNCF CloudEvents`، `Martin Fowler Bitemporal History`) |
| **استقلال المستودعات المعرفية ومنع القاموس المسطح المتضخم** | التحذير من نموذج المؤسسة المتضخم (`Monolithic Canonical Model`)، وحصر العقود الموحدة كلغة منشورة نقية (`Zero-Dependency`) مع ربطها عبر معرفات وإصدارات ثابتة. | [CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md (§2.1–§2.3)](./CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md#L35-L55) (`EIP Canonical Data Model`، `DDD Published Language`، `Confluent Schema Registry`) |
| **قاموس البيانات المالية الموحدة (`Data Dictionary`)** | توصيف العناصر الاقتصادية القياسية (الأطراف، المستندات، البنود، الكميات، الوحدات، الأسعار، الضرائب، الخصومات، العملات، الأبعاد) بدقة تمنع فقدان الدقة المالية. | [CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md (§4)](./CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md#L89-L129)<br>[NORMALIZATION_OFFICIAL_RESEARCH_AR.md (§4)](./NORMALIZATION_OFFICIAL_RESEARCH_AR.md#L93-L128) (`OASIS UBL 2.3`، `ISO 4217`، `UN/CEFACT Rec. 20`، `UCUM`، `Fowler Money Pattern`، `google.type.Money`) |
| **الربط عبر معرفات ثابتة وإصدارات مؤرخة (`Mapping Dictionary`)** | جداول العبور المرجعية (`Crosswalk / XREF`) المؤرخة بنطاق سريان (`Effectivity`) وتثبيت نسخة الخريطة المستخدمة مع كل معالجة (`Mapping Pinning`) لضمان التدقيق وإعادة التشغيل. | [IDENTITY_ROUTING_AND_MAPPING_OFFICIAL_RESEARCH_AR.md (§5–§6)](./IDENTITY_ROUTING_AND_MAPPING_OFFICIAL_RESEARCH_AR.md#L90-L140) (`DAMA-DMBOK`، `ISO 8000`، `Fowler Effectivity & Bitemporal`، `W3C PROV-DM`) |
| **الفصل بين القواعد (`Rules`) والتوجيه (`Mapping`) والنواة (`Engine`)** | فصل «صحة المجال الاقتصادي» (الشكلية والحسابية والقطاعية) عن «التوجيه والربط المؤسسي» وعن «السياسات المحاسبية وحالة الدفاتر» المحصورة داخل `accountant_engine` خلف `ACL`. | [VALIDATION_OFFICIAL_RESEARCH_AR.md (§2.2)](./VALIDATION_OFFICIAL_RESEARCH_AR.md#L42-L53)<br>[ENGINE_GATEWAY_OFFICIAL_RESEARCH_AR.md (§2.1–§2.3)](./ENGINE_GATEWAY_OFFICIAL_RESEARCH_AR.md#L35-L56)<br>[03-DOMAIN-RULES-PROCESSING-CORE.md (§1–§3)](./ddd-components/03-DOMAIN-RULES-PROCESSING-CORE.md#L12-L85) |
| **تكامل معمارية المعرفة مع طبقة المعالجة التنفيذية** | تقسيم طبقة التكامل إلى مكونات تنفيذية متتابعة القيادة عبر `Lifecycle Orchestration` (`Contracts` ← `Normalization` ← `Validation` ← `Identity & Mapping` ← `Engine Gateway`) دون خلط مسؤولياتها. | [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§2.3–§2.8)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L56-L137) |

---

## 3. تفصيل الشواهد الموثقة في مصادر المشروع

### 3.1 الفصل بين الحدث التشغيلي والأثر المحاسبي (`0 / 1 / N`)

تؤكد وثائق المشروع المعمارية والمرجعية أن وقوع الحدث التشغيلي لا يساوي بالضرورة تحقق الأثر المحاسبي أو الاعتراف الفوري:

- **في توصيف النموذج الاقتصادي:** ينص القسم `6.3` من [accountant-integration-architecture-spec-ar.md](../architecture/accountant-integration-architecture-spec-ar.md#L261) على أن النموذج الاقتصادي يجب أن يمثل العملية *«كما حدثت في النظام القطاعي، قبل تفسيرها محاسبياً»*.
- **في أحداث القطاعات (§6.4):** يحذر الجدول القطاعي في [accountant-integration-architecture-spec-ar.md](../architecture/accountant-integration-architecture-spec-ar.md#L292-L297) صراحةً:
  - في قطاع **التجارة**: *«لا تفترض أن كل حركة مخزون تساوي بيعاً»*.
  - في قطاع **الخدمات والمشاريع**: *«يجب التمييز بين الفوترة والتحصيل والاعتراف بالإيراد، وعدم مساواتها تلقائياً»*.
  - في قطاع **الزراعة**: *«المعالجة المحاسبية وفق السياسات والمعايير المعتمدة»*.
- **في البعد الزمني (`Tri-Temporal Separation`):** يوثّق [CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md (§3.2)](./CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md#L75-L85) استناداً إلى *Martin Fowler (Bitemporal History)* و*CNCF CloudEvents* ضرورة فصل **`occurred_at`** (لحظة الحدث التشغيلي في النظام القطاعي) عن **`effective_at`** (التاريخ الذي يُعترف فيه بالأثر الاقتصادي والمحاسبي) وعن **`received_at`** (وقت الاستلام التقني)، لأن الخلط بينها يفسد القوائم المالية عند تأخر الشبكة أو وجود تسويات مؤجلة.

### 3.2 الفصل بين «صحة المجال الاقتصادي» و«التوجيه» و«السياسات المحاسبية»

تضع أبحاث المشروع المرجعية حدوداً صارمة تمنع تداخل `Validation` و`Mapping` و`Accounting Engine`:

- **حدود التحقق (`Validation`):** يقرر [VALIDATION_OFFICIAL_RESEARCH_AR.md (§2.2)](./VALIDATION_OFFICIAL_RESEARCH_AR.md#L42-L53) وقاعدة العمل `BR-VAL-02` في [03-DOMAIN-RULES-PROCESSING-CORE.md](./ddd-components/03-DOMAIN-RULES-PROCESSING-CORE.md#L49) مبدأ `Event-Self-Contained Validation`؛ أي التحقق من الاتساق الشكلي والحسابي (`EN 16931 BR-CO-10/13/14/15` و`OASIS UBL 2.3` و`ISO/IEC 19757-3 Schematron`) مع حظر فحص أرصدة الحسابات أو الفترات المحاسبية أو قواعد الترحيل.
- **حدود الهوية والتوجيه والربط (`Identity, Routing & Mapping`):** يقرر [IDENTITY_ROUTING_AND_MAPPING_OFFICIAL_RESEARCH_AR.md (§2, §4, §7)](./IDENTITY_ROUTING_AND_MAPPING_OFFICIAL_RESEARCH_AR.md#L38-L152) أن هذا المكون يختار المسار التشغيلي (`Content-Based Router / Routing Slip`) ويربط المعرفات والأبعاد عبر جداول عبور مؤرخة (`DAMA-DMBOK Crosswalk`, `ISO 8000`, `Fowler Effectivity`) مع تثبيت النسخة (`W3C PROV-DM`)، **ويُحظر عليه إنشاء سياسات محاسبية أو قيود بديلة عن المحرك**.
- **حدود بوابة المحرك (`Engine Gateway — ACL`):** يؤكد [ENGINE_GATEWAY_OFFICIAL_RESEARCH_AR.md (§2.1–§2.3)](./ENGINE_GATEWAY_OFFICIAL_RESEARCH_AR.md#L35-L56) أن البوابة تعمل كـ `Anti-Corruption Layer` تعزل طبقة التكامل، وتبقي سلطة تطبيق السياسات المحاسبية وإنشاء القيود حكراً على `accountant_engine`.

### 3.3 واقع التكامل مع `accountant_engine` والحدود الحالية

توثّق دراسة التكامل في [INTEGRATION_AND_ENGINE_ANALYSIS_AR.md (§3.2, §4.1)](../archive/analysis/INTEGRATION_AND_ENGINE_ANALYSIS_AR.md#L97-L115) حقائق كودية مهمة عند ربط UFIS بالمحرك الحالي:

- مسار `ProcessEvent` القائم على القواعد/الخرائط داخل `accountant_engine` يرفض حالياً `Dimensions` والعملات غير الوظيفية (`ErrEventDimensionsUnsupported`)، ولذلك اعتمدت `accountant_integration` مسار **`JournalDraft`** لإرسال القيود مكتملة الأبعاد والعملات.
- وحدات المعايير المتقدمة داخل `accountant_engine` (`IFRS 9/15/16` و`IAS 12`) مصنّفة حالياً كـ **`Limited`**، مما يعني أن منطق الاعتراف المعقد (`Financial Rules`) غير مفعل بالكامل في المحرك بعد.
- في التنفيذ الحالي لـ `accountant_integration` ([mapper.go](../../internal/mapping/mapper.go#L43-L78))، ينتج عن كل `EconomicEvent` أمر واحد (`MappingResult.Command`) عبر قواعد ثابتة (`saleMappingRules`) تحدد الحسابات (`CashAccountID`, `RevenueAccountID`, `TaxAccountIDs`) مباشرة دون طبقة قواعد اعتراف منفصلة أو اشتقاق `0 / 1 / N`.

---

## 4. الفجوات المرصودة مقارنة بمقترح UFIS والمراجع الجديدة

| المحور | الوضع في الوثائق والكود الحالي | الفجوة المطلوب سدها مستقبلاً (بعد `P4`) |
| :--- | :--- | :--- |
| **1. اشتقاق الأحداث (`0 / 1 / N`)** | موصى به نظرياً في `§6.4` (التمييز بين الفوترة والاعتراف)، لكن التنفيذ الفعلي في `mapper.go` هو `1-to-1`. | إضافة مرحلة/مكوّن اشتقاق (`Financial Event Derivation`) يحول الحدث التشغيلي إلى `0` أو `1` أو `N` أحداث مالية مستقلة. |
| **2. مستودع القواعد المالية (`Financial Rules Dictionary`)** | التحقق الحالي مقتصر على الاتساق الحسابي والشكلي (`BR-VAL-*`)، بينما قواعد الاعتراف (`IFRS 15` وغيرها) غير مفصولة عن `Mapping`. | فصل `Recognition & Measurement Rules` (متى وهل يجوز الاعتراف؟) عن `Accounting Mapping` (على أي حسابات وأبعاد؟) قبل بناء `JournalDraft`. |
| **3. المراجع المالية القياسية (`ISO 20022`, `IFRS`, `XBRL`, `SBVR`)** | الأبحاث الحالية تغطي `UBL 2.3`, `EN 16931`, `CloudEvents`, `ISO 4217`, `ISO 8000`, `DAMA-DMBOK`, `W3C PROV-DM`. | إعداد أبحاث مرجعية تكميلية لتأصيل:<br>- **`ISO 20022` (Financial Repository & Data Dictionary)** لتعريف الأحداث والبيانات المالية.<br>- **`IFRS Conceptual Framework`** لضبط شروط الاعتراف والقياس.<br>- **`XBRL Glossary`** لتوحيد الدلالات والتقارير المالية.<br>- **`OMG SBVR`** لصياغة قواعد العمل المالية بصورة مهيكلة قابلة للحوكمة. |

---

## 5. التوصية التنفيذية لمسار المشروع

1. **عدم تعديل مسار `P4` الحالي:** المراحل `P1`–`P4` تبني العمود الفقري للتكامل الموثوق (`Inbox`, `Idempotency`, `DLQ`, `Outbox`, `Replay`, `3-Way Reconciliation`, `RBAC/Audit`)، وهو صالح ومطلوب سواء نتج عن الحدث التشغيلي `0` أو `1` أو `N` أحداث مالية.
2. **اعتماد مفاهيم UFIS كخارطة تطوير للإصدار التالي (`v2` / ما بعد `P4`):** بحيث تُفصل المستودعات المعرفية الأربعة (`Events`, `Data`, `Mapping`, `Rules`) وتُضاف المراجع الأربعة الجديدة (`ISO 20022`, `IFRS`, `XBRL`, `OMG SBVR`) لتطوير `internal/contracts` و`internal/mapping` دون المساس باستقرار بنية الاعتمادية والحوكمة المنجزة.
