# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون التطبيع (`Normalization`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.4` والقسم `3`)
- **المكون المستهدف:** مكون التطبيع (`Normalization`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الأربع لمكون التطبيع بالاعتماد على المواصفات القياسية والمصادر الهندسية الرسمية الموثوقة (EIP، DDD / Anti-Corruption Layer، Microsoft Azure Architecture Center، Martin Fowler's Money Pattern، ISO 4217، UN/CEFACT Recommendation No. 20، UCUM، Apache Kafka Connect SMT، Confluent Schema Registry، CNCF CloudEvents، W3C PROV-DM، OpenLineage).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون التطبيع (`Normalization`) في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L70-L81) ومصفوفة الحدود (§3) وبين المعايير والمصادر الهندسية الرسمية أن **المواصفة المحلية متسقة تماماً مع الأنماط المعمارية القياسية** في هندسة التكامل وإدارة البيانات المالية، وذلك في المحاور الآتية:

1. **الترجمة الدلالية نحو نموذج موحد مع عزل السياق:** قصر دور التطبيع على ترجمة تمثيل كل نظام قطاعي إلى النموذج الاقتصادي الموحد، مع حظر الاتصال الخارجي أو فحص صلاحيات الشركة/الدفتر أو تطبيق السياسات المحاسبية، يطابق تماماً نمطي **مترجم الرسائل (`Message Translator`)** و**النموذج القياسي الموحد (`Canonical Data Model`)** في *Enterprise Integration Patterns*، ونمط **طبقة مكافحة الفساد (`Anti-Corruption Layer`)** في *Domain-Driven Design* و*Azure Architecture Center*.
2. **عدم المساس بالحمولة الأصلية وحفظ الأنساب (`Lineage`):** اشتراط الحفاظ على المرجع الأصلي دون تشويه والارتباط المرجعي لأغراض التدقيق يتوافق مع مبادئ **عدم قابلية التغيير (`Immutability`)** ومعيار **W3C PROV-DM (`wasDerivedFrom`)** ومواصفة **OpenLineage**.
3. **الدقة المالية وتوحيد العملات والوحدات:** معالجة العملات والكميات ووحدات القياس داخل التطبيع تستند مباشرة إلى **نمط المال (`Money Pattern`)** لمارتن فاولر، ومعيار **ISO 4217** للعملات والوحدات الصغرى، ومعياري **UN/CEFACT Recommendation No. 20** و**UCUM** لوحدات القياس.
4. **حتمية اختيار المحوّل والفشل الصريح عند غيابه:** ربط اختيار المحوّل بثلاثية (النظام المصدر، نوع الحدث، إصدار العقد) وإبلاغ مكون التنسيق عند غياب المحوّل أو عدم دعم الإصدار يتطابق مع مبادئ **Confluent Schema Registry** وسمات **CloudEvents** ونمط **قناة الرسائل غير الصالحة (`Invalid Message Channel`)** في EIP.

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.4 و §3) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| ترجمة تمثيل النظام القطاعي للنموذج الاقتصادي الموحد | Message Translator + Canonical Data Model / Anti-Corruption Layer | Enterprise Integration Patterns (EIP) / Azure Architecture Center |
| اختيار المحوّل بناءً على المصدر ونوع الحدث وإصدار العقد | Versioned Transformer Dispatch (`source`, `type`, `dataschema`) | CNCF CloudEvents v1.0 / Confluent Schema Registry |
| تحويل هياكل المصدر وتوحيد تسميات الحقول | Single Message Transforms (`ExtractField`, `Flatten`, `ReplaceField`, `Cast`) | Apache Kafka Connect SMT / EIP Message Translator |
| معالجة العملات والكميات ووحدات القياس بدقة مالية | Money Pattern (Value Object, Fixed Decimal) + Currency Minor Units + UoM Codes | Martin Fowler (PoEAA) / ISO 4217 / UN/CEFACT Rec. 20 / UCUM |
| الحفاظ على الارتباط المرجعي ومنع تعديل الحمولة الأصلية | Immutable Source + Derivation Provenance (`wasDerivedFrom`) + Data Lineage | W3C PROV-DM (PROV-O) / OpenLineage Specification |
| رصد غياب المحوّل أو عدم دعم الإصدار وإبلاغ مكون التنسيق | Fail-Fast Schema Compatibility Check & Invalid Message Channel | Confluent Schema Registry / EIP |
| حظر الاتصال الخارجي وفحص الصلاحيات والسياسات المحاسبية والوصول للمحرك | Stateless Filter Isolation in Pipes and Filters / Bounded Context | Microsoft Azure Architecture Center / DDD |

---

## 2. التأصيل المعماري والحدود السياقية (`Architectural Boundaries`)

### 2.1 نمط مترجم الرسائل (`Message Translator`) والنموذج القياسي الموحد (`Canonical Data Model`) — EIP

في مرجع *Enterprise Integration Patterns (EIP)* لغريغور هوبه وبوبي وولف:

- **مشكلة التكامل الثنائي ($N \times (N-1)$):** إذا ترجمت كل قناة مصدرية بياناتها مباشرة إلى تنسيق كل مستهلك داخلي أو محرك لاحق، ينمو عدد المحوّلات تربيعياً ويصبح التغيير مكلفاً وهشاً.
- **الحل القياسي (`Canonical Data Model` + `Message Translator`):** يُعرَّف نموذج قياسي مستقل عن الأنظمة الخارجية (وهو ما يمثله مكون **العقود الموحدة §2.3**)، ويقوم مكون **التطبيع (§2.4)** بدور **مترجم الرسائل (`Message Translator`)** لتحويل كل حمولة قطاعية واردة إلى هذا النموذج الموحد.
- **الضبط السياقي لنقد مارتن فاولر للـ CDM:** يشير مارتن فاولر إلى خطورة تحويل النموذج القياسي إلى «نموذج مؤسسي شامل واحد» يتضخم بالحقول الاختيارية عبر كل الأقسام. وتتفادى المواصفة المحلية هذا الخطر صراحةً بحصر النموذج الموحد في **الحدث الاقتصادي الموحد داخل سياق التكامل فقط**، وفصل تمثيل المحرك المحاسبي عنه عبر **بوابة المحرك (`Engine Gateway — §2.8`)**.

### 2.2 طبقة مكافحة الفساد (`Anti-Corruption Layer — ACL`) — DDD & Azure Architecture Center

يوضح *Azure Architecture Center* (استناداً إلى *Domain-Driven Design* لإريك إيفانز) أن وضع طبقة عازلة للترجمة الدلالية يمنع تسرّب قيود ومسميات الأنظمة الخارجية أو القديمة إلى النموذج الداخلي:

- يعمل مكون التطبيع كمرشح ترجمة دلالية على الحافة الداخلية: يترجم مصطلحات الأنظمة القطاعية (مثل `pos_receipt` أو `shopify_order` أو `erp_debit_note`) إلى مفاهيم **اللغة المشتركة (`Ubiquitous Language`)** لطبقة التكامل.
- **الحدود الصارمة مع المكونات المجاورة:**
  - **عن الموصلات (`Source Connectors — §2.1`):** لا يجري التطبيع أي اتصال شبكي بالأنظمة الخارجية لجلب بيانات ناقصة؛ فالمعالجة تتم على الحمولة المستلمة في سجل الاستيعاب.
  - **عن الهوية والتوجيه والربط (`Identity, Routing & Mapping — §2.6`):** لا يفحص التطبيع صلاحية الشركة أو الدفتر ولا يترجم معرفات الأصناف أو الحسابات المعتمدة؛ لأن ذلك ربط مؤسسي مؤرخ ومصرح به يلي التطبيع الدلالي.
  - **عن التحقق (`Validation — §2.5`) وبوابة المحرك (`§2.8`):** لا يطبق التطبيع سياسات محاسبية ولا ينشئ قيوداً ولا يتصل بالمحرك المحاسبي.

### 2.3 مرشح تحويلي مجرد في نمط الأنابيب والمرشحات (`Pipes and Filters`)

وفق *Azure Architecture Center*، يجب أن يكون كل مرشح في سلسلة المعالجة **مستقلاً وأحادي المسؤولية وعديم الحالة (`Stateless`)** قدر الإمكان:

- يتلقى مرشح التطبيع غلاف الحدث الخام المثبّت في سجل الاستيعاب، ويُخرج حدثاً اقتصادياً موحداً موجهاً لمرشح التحقق (`Validation`)، تحت إشراف مكون تنسيق دورة الحياة (`Lifecycle Orchestration — §2.7`).
- تجعل هذه الطبيعة المجردة عملية التطبيع **حتمية (`Deterministic`) وقابلة لإعادة التشغيل (`Reproducible`)** عند التدقيق أو إعادة المعالجة (`Replay`).

---

## 3. اختيار المحوّل المناسب وتعدد الإصدارات (`Transformer Selection & Contract Versioning`)

تغطي المواصفة المحلية هذا المحور في الوظيفتين الأولى والرابعة:

- *«1. اختيار المحوّل المناسب بناءً على النظام المصدر ونوع الحدث وإصدار عقده.»*
- *«4. رصد غياب المحوّل أو عدم دعم إصدار العقد وإبلاغ مكون التنسيق.»*

### 3.1 التوجيه الحتمي بناءً على ثلاثية التعريف (`Source`, `Type`, `Contract Version`)

استناداً إلى بنية بيانات السياق في **CNCF CloudEvents v1.0** (`source`, `type`, `dataschema`) وآليات تسجيل المخططات في **Confluent Schema Registry**:

1. **مفتاح الاختيار الثلاثي:** يعتمد اختيار المحوّل على ثلاثي حتمي:
   $$\text{TransformerKey} = (\text{source\_system},\; \text{external\_event\_type},\; \text{source\_contract\_version})$$
2. **الفصل بين إصدار عقد المصدر وإصدار العقد الموحد:** يقرأ التطبيع الحمولة وفق إصدار عقد النظام المصدر (`source_contract_version`) وينتج الحدث وفق إصدار العقد الاقتصادي الموحد المعتمد (`canonical_contract_version`)، مما يسمح بتطور عقود المصادر دون كسر بقية خط المعالجة.

### 3.2 تطور المخططات وقواعد التوافق (`Schema Evolution & Compatibility`)

في توثيق **Confluent Schema Registry**، تُدار تغييرات العقود وفق أوضاع توافق صريحة (`BACKWARD`، `FORWARD`، `FULL`، ومتغيراتها المتعدية `*_TRANSITIVE`):

- **التغييرات المتوافقة:** مثل إضافة حقل اختياري بقيمة افتراضية، قد يعالجها نفس المحوّل ضمن السياسة المعتمدة.
- **التغييرات الكاسرة (`Breaking Changes`):** مثل تغيير نوع حقل مالي أو دلالة إشارة المبلغ أو إعادة هيكلة البنود، تستوجب إصدار عقد جديد ومحوّلاً مخصصاً لهذا الإصدار بدلاً من تعديل المحوّل القائم بأثر رجعي، حفاظاً على إمكانية إعادة معالجة الأحداث التاريخية.

### 3.3 الفشل الصريح وإبلاغ مكون التنسيق (`Fail-Fast & Invalid Message Channel`)

تتفق مواصفة **Confluent Schema Registry** ونمط **`Invalid Message Channel`** في EIP على حظر التخمين أو تجاهل الحقول المجهولة بصمت عند غياب التوافق:

- إذا لم يوجد محوّل مطابق للثلاثي `(source_system, external_event_type, source_contract_version)`، أو كان إصدار العقد غير مدعوم، يجب على مكون التطبيع **التوقف فوراً (`Fail-Fast`)**.
- يُرجع المكون حالة فشل تشخيصية مصنفة لمكون **تنسيق دورة الحياة (`Lifecycle Orchestration`)** (مثل: `MISSING_TRANSFORMER` أو `UNSUPPORTED_CONTRACT_VERSION`) مع الاحتفاظ بمعرف الحدث الخام دون أي تعديل، ليتولى مكون التنسيق والاعتمادية نقله إلى حالة التعليق أو العزل (`DLQ`) حتى توفير المحوّل أو تحديث الخريطة.

---

## 4. تحويل الهياكل وتوحيد الحقول والعملات والوحدات (`Structural & Semantic Normalization`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الثانية: *«2. تحويل الحمولة الخام إلى حدث اقتصادي موحد»* وفي النطاق: *«تحويل هياكل المصدر، توحيد تسميات الحقول، معالجة وحدات القياس والعملات والكميات»*.

### 4.1 التحويلات البنيوية وتوحيد التسميات (`Structural Mapping`)

في **Apache Kafka Connect Single Message Transforms (SMTs)** و**EIP Message Translator**، تتضمن العمليات القياسية للتحويل البنيوي دون منطق مجال معقد:

- **تفكيك وتسطيح الهياكل المتداخلة (`ExtractField` / `Flatten`):** استخلاص الرأس والبنود والضرائب والخصومات من هياكل JSON/XML المتباينة للأنظمة القطاعية.
- **توحيد تسميات الحقول (`ReplaceField` / Canonical Naming):** إسقاط أسماء الحقول الخاصة بالمصدر (مثل `inv_amt` أو `totalPrice`) إلى تسميات اللغة المشتركة في العقد الموحد.
- **توحيد الأنواع والطوابع الزمنية (`Cast` / `TimestampConverter`):** تحويل التواريخ والأوقات إلى صيغة قياسية موحدة (RFC 3339 / UTC مع المنطقة الزمنية الأصلية إن لزم) وفصل وقت الوقوع عن وقت السريان الاقتصادي ووقت الاستلام كما يفرضه مكون العقود الموحدة (§2.3).

### 4.2 توحيد العملات والدقة المالية (`Monetary Precision & ISO 4217`)

يمثّل فقدان الدقة العشرية أخطر عيوب التطبيع في الأنظمة المالية. وتضع المعايير الرسمية ضوابط صارمة لمنعه:

1. **نمط المال (`Money Pattern` — Martin Fowler, *PoEAA*):**
   - يُحظر تمثيل المبالغ المالية بأنواع الفاصلة العائمة الثنائية (`float` / `double` وفق IEEE 754) لأنها تُدخل أخطاء تقريب غير حتمية (مثل `0.1 + 0.2 != 0.3`).
   - يُمثَّل كل مبلغ مالي ككائن قيمة (`Value Object`) يجمع **القيمة الدقيقة** (عشري ثابت الدقة `Fixed-Point Decimal` أو عدد صحيح بالوحدة الصغرى) مقترنةً بـ **رمز العملة**، مع الحفاظ على التمييز الصريح بين العملات ومنع دمجها دون تحويل معتمد.
2. **معيار `ISO 4217` للعملات والوحدات الصغرى (`Minor Units`):**
   - توحيد رمز العملة إلى الرمز الألفبائي القياسي المكون من 3 أحرف في **الجدول A.1 من ISO 4217** (الذي تصونه وكالة **SIX Group** نيابةً عن ISO)، مثل `SAR`، `USD`، `EUR`، `GBP`.
   - مراعاة **الأس العشري للوحدة الصغرى (`Minor Unit Exponent`)** الخاص بكل عملة عند التحويل من تمثيل المصدر:
     - **`0` (بدون كسور عشرية):** مثل الين الياباني (`JPY`) والكرونة الآيسلندية (`ISK`).
     - **`2` (منزلتان عشريتان):** مثل الدولار (`USD`) والريال السعودي (`SAR`) واليورو (`EUR`)، حيث `1` وحدة كبرى = `100` وحدة صغرى.
     - **`3` (ثلاث منازل عشرية):** مثل الدينار البحريني (`BHD`) والكويتي (`KWD`) والأردني (`JOD`)، حيث `1` وحدة كبرى = `1,000` وحدة صغرى.
   - يجب أن يقرأ المحوّل تمثيل المصدر بدقة (سواء ورد كنص عشري `"12.500"` أو كوحدة صغرى صحيحة `12500` لعملة `BHD`) ويحوّله إلى التمثيل الموحد المحدد في العقد القياسي **دون تقريب تعسفي أو فقدان أي منزلة**.

### 4.3 توحيد وحدات القياس والكميات (`UN/CEFACT Rec. 20` & `UCUM`)

تتباين الأنظمة القطاعية في تسمية وحدات القياس (مثل `kg`, `KG`, `كجم`, `kilogram`, `pcs`, `قطعة`, `box`):

- **معيار `UN/CEFACT Recommendation No. 20` (الأمم المتحدة — UNECE):**
  - يوفر قائمة قياسية موحدة من رموز ثلاثية الأحرف الأبجدية والرقمية لوحدات القياس المستخدمة في التجارة الدولية والفوترة الإلكترونية وسلاسل الإمداد (مثل `KGM` للكيلوغرام، `LTR` للتر، `MTR` للمتر، `C62` للوحدة غير المميزة).
  - يرتبط معه **UN/CEFACT Recommendation No. 21** لوحدات التعبئة والتغليف (حيث تُسبق رموز التغليف بحرف `X` لتكوين رمز من 3 خانات عند استخدامها كوحدة قياس، مثل `XBX` للصندوق).
- **معيار `UCUM` (Unified Code for Units of Measure):**
  - قواعد نحوية رسمية خالية من الغموض لتمثيل وحدات القياس العلمية والتجارية تمكّن من التحويل الحسابي الدقيق بين الوحدات المتوافقة.
- **الضبط المعماري في التطبيع:** توحيد اسم/رمز الوحدة من قاموس المصدر إلى الرمز القياسي المعتمد في العقد الموحد، وتمثيل الكميات بنوع عشري ثابت الدقة، مع قصر أي تحويل كمي حسابي على معاملات التحويل الصريحة الموثقة في الحمولة أو في مواصفة الوحدة القياسية (دون تطبيق قواعد تسعير أو تقييم مخزون محاسبية).

---

## 5. الحفاظ على المرجع الأصلي وقابلية التدقيق وسلاسل الأنساب (`Immutability & Provenance`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الثالثة: *«3. الحفاظ على الارتباط المرجعي مع الحمولة الأصلية لأغراض التدقيق»* وفي مصفوفة الحدود (§3): *«محظور عليه: تعديل الحمولة الأصلية»*.

### 5.1 مبدأ عدم قابلية تعديل الحمولة الأصلية (`Immutable Source Payload`)

- تُحفظ الحمولة الخام في مكون الاستيعاب (`Inbox`) بوصفها **الدليل المرجعي الأصلي (`System of Record for Inbound Payload`)**.
- لا يجوز لمكون التطبيع تعديل أو حذف أو إعادة تنسيق الحمولة الأصلية؛ بل ينشئ كياناً جديداً مشتقاً يمثل **الحدث الاقتصادي الموحد**.

### 5.2 نموذج الأنساب القياسي (`W3C PROV-DM` — `wasDerivedFrom`)

في معيار **W3C PROV-DM** (وأنطولوجيا **PROV-O**)، تُنمذج العلاقة بين البيانات المشتقة ومصدرها عبر علاقة الاشتقاق الأساسية:

$$\text{wasDerivedFrom}(\text{id};\; \text{generatedEntity},\; \text{usedEntity},\; \text{activity},\; \text{generation},\; \text{usage})$$

بإسقاط هذا المعيار على مكون التطبيع:

- **`generatedEntity`:** الحدث الاقتصادي الموحد الناتج.
- **`usedEntity`:** سجل الاستيعاب الخام الأصلي (`raw_event_id` / `inbox_id`).
- **`activity`:** عملية التطبيع المنفذة محكومةً بمعرف المحوّل وإصداره (`transformer_id`, `transformer_version`) وإصدار العقد الموحد (`canonical_contract_version`).

### 5.3 تتبع نسب التحويلات (`OpenLineage Specification`)

تُرسّخ مواصفة **OpenLineage** مبدأ توثيق كل تحويل كحدث تشغيل (`Run Event`) يربط صراحةً بين **المدخلات (`Input Datasets`)** و**المخرجات (`Output Datasets`)** مع إرفاق بيانات التعريف (`Facets`) مثل المخطط (`Schema Facet`) وحالة التشغيل (`START`, `COMPLETE`, `FAIL`) ومعرف التشغيل الفريد (`runId`). يضمن ذلك للمدققين الماليين والتقنيين إمكانية تتبع كل بند ومبلغ في الحدث الموحد رجوعاً إلى الحمولة الخام التي استُلمت من النظام القطاعي.

---

## 6. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) والمراجع الرسمية، يُحظر على مكون التطبيع الوقوع في الأخطاء المعمارية الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | المكون الصحيح للمسؤولية |
| --- | --- | --- |
| **تعديل الحمولة الأصلية أو الكتابة فوقها** | يدمر الدليل المرجعي للتدقيق ويكسر سلسلة الأنساب (`W3C PROV-DM`) وإمكانية إعادة المعالجة (`Replay`) | تظل الحمولة للقراءة فقط في مكون الاستيعاب (`Ingestion`) |
| **استخدام `float`/`double` للمبالغ أو الكميات** | يُدخل أخطاء تقريب ثنائية (IEEE 754) ويهدم الدقة المالية (مخالفة صريحة لنمط `Money`) | داخل التطبيع (استخدام أنواع عشرية ثابتة أو وحدات صغرى + `ISO 4217`) |
| **الاتصال بالنظام القطاعي لجلب بيانات ناقصة** | يخرق عزل المرشح عديم الحالة (`Pipes & Filters`) ويعيد اختراع الموصل داخل قلب الطبقة | مكون الموصلات (`Source Connectors`) |
| **فحص صلاحيات الشركة/الدفتر أو ترجمة معرفات الحسابات** | يخلط الترجمة الدلالية بالربط المؤسسي المؤرخ وقد يقبل معرفات غير مصرح بها من المصدر | مكون الهوية والتوجيه والربط (`Identity, Routing & Mapping`) |
| **تطبيق سياسات محاسبية أو استدعاء المحرك المحاسبي** | يكسر السياق المحدود وطبقة مكافحة الفساد (`ACL`) ويسرب منطق المحاسبة داخل طبقة التكامل | المحرك المحاسبي عبر بوابة المحرك (`Engine Gateway`) |
| **التخمين أو إسقاط الحقول بصمت عند غياب المحوّل/الإصدار** | يؤدي إلى تشويه البيانات المالية بصمت؛ يجب الفشل الصريح وإبلاغ المنسّق | التطبيع يكتشف ويُبلغ، ومكون التنسيق والاعتمادية يديران العزل |

---

## 7. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **تجريد واجهة المحوّل (`Transformer Contract`):** تعريف واجهة نقية عديمة الحالة (`Stateless`) تستقبل الحمولة الخام مع بيانات السياق (`source`, `event_type`, `contract_version`) وتُخرج إما `CanonicalEconomicEvent` مرفقاً بمرجع الأصل (`source_ref`, `transformer_version`) أو خطأً مصنفاً (`MissingTransformer`, `UnsupportedContractVersion`, `MalformedSourcePayload`).
2. **فرض جدول سجل للمحوّلات مفهرس بالإصدار (`Versioned Transformer Registry`):** منع التعديل غير المؤرخ على منطق التحويل؛ عند تغير عقد نظام مصدر بشكل كاسر، يُنشأ إصدار محوّل جديد لضمان قابلية إعادة تشغيل الأحداث التاريخية.
3. **إلزامية التمثيل المالي والكمي القياسي عند مخرج التطبيع:** توحيد العملات وفق `ISO 4217` (مع احترام `Minor Unit Exponent`)، والوحدات وفق `UN/CEFACT Rec. 20` (أو قاموس قياسي مربوط بها)، ومنع أي تمرير لقيم `float` في المبالغ أو الكميات.
4. **تثبيت سلسلة الأنساب (`Provenance Metadata`) في كل حدث موحد:** تضمين `raw_event_id` و`correlation_id` و`transformer_id` و`transformer_version` و`source_contract_version` في بيانات تعريف الحدث الموحد الناتج، دون المساس بسجل الاستيعاب الأصلي.

---

## 8. المصادر الرسمية والموثوقة

1. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Message Translator: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/MessageTranslator.html>
   - Canonical Data Model: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/CanonicalDataModel.html>
   - Invalid Message Channel: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/InvalidMessageChannel.html>
2. **Microsoft Learn — Azure Architecture Center:**
   - Anti-Corruption Layer Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/anti-corruption-layer>
   - Pipes and Filters Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/pipes-and-filters>
3. **Martin Fowler — Architecture & Enterprise Patterns:**
   - Money Pattern (*Patterns of Enterprise Application Architecture*): <https://martinfowler.com/eaaCatalog/money.html>
   - Bounded Context: <https://martinfowler.com/bliki/BoundedContext.html>
4. **International Organization for Standardization (ISO) — ISO 4217:**
   - ISO 4217 Currency Codes (Official Standard Overview): <https://www.iso.org/iso-4217-currency-codes.html>
   - SIX Group — ISO 4217 Maintenance Agency (Official Lists & Minor Units): <https://www.six-group.com/en/products-services/financial-information/data-standards.html>
5. **United Nations Economic Commission for Europe (UNECE) & UCUM:**
   - UN/CEFACT Recommendation No. 20 (Codes for Units of Measure Used in International Trade): <https://unece.org/trade/uncefact/cl-recommendations>
   - Unified Code for Units of Measure (UCUM) Specification: <https://ucum.org/ucum>
6. **Apache Kafka & Confluent Official Documentation:**
   - Apache Kafka Connect Transformations (SMT): <https://kafka.apache.org/documentation/#connect_transforms>
   - Confluent Schema Evolution and Compatibility: <https://docs.confluent.io/platform/current/schema-registry/fundamentals/schema-evolution.html>
7. **Cloud Native Computing Foundation (CNCF) — CloudEvents:**
   - CloudEvents v1.0 Specification (`source`, `type`, `dataschema`): <https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/spec.md>
8. **W3C & OpenLineage (Provenance & Lineage Standards):**
   - W3C PROV-DM (The PROV Data Model — `wasDerivedFrom`): <https://www.w3.org/TR/prov-dm/>
   - OpenLineage Official Specification: <https://openlineage.io/docs/spec/object-model>
