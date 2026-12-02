# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون التحقق (`Validation`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.5` والقسم `3`)
- **المكون المستهدف:** مكون التحقق (`Validation`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الثلاث لمكون التحقق بالاعتماد على المواصفات القياسية والمصادر الهندسية الرسمية الموثوقة (EIP Invalid Message Channel & Pipes and Filters، Domain-Driven Design، OWASP Input Validation Cheat Sheet، JSON Schema Draft 2020-12، CNCF CloudEvents، Confluent Schema Registry، OASIS UBL 2.3، EN 16931 / Peppol BIS Billing 3.0، ISO/IEC 19757-3 Schematron، ISO 4217، Martin Fowler's Notification Pattern، IETF RFC 9457 Problem Details، IETF RFC 6901 JSON Pointer).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون التحقق (`Validation`) في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L84-L94) ومصفوفة الحدود (§3) وبين المعايير والمصادر الهندسية الرسمية أن **المواصفة المحلية متوافقة بدرجة عالية مع الأنماط والمواصفات القياسية العالمية** في هندسة التكامل والتحقق من المستندات المالية، وذلك في المحاور الآتية:

1. **التحقق ثنائي المستوى (الشكلي ثم الدلالي/الحسابي):** تفريق المواصفة بين *مطابقة المخطط المعتمد* و*الاتساق الحسابي والمنطقي وقواعد الاتساق القطاعية* يطابق تماماً منهجية **OWASP Input Validation Cheat Sheet** (التحقق التركيبي `Syntactic` يليه التحقق الدلالي `Semantic`) ومعايير الفوترة الإلكترونية الأوروبية **EN 16931 / Peppol BIS Billing 3.0** (طبقة المخطط `Schema` تليها طبقة قواعد العمل `Schematron / Business Rules`).
2. **عزل السياق المحدود عن المحرك المحاسبي (`Bounded Context`):** حظر فحص أرصدة الحسابات أو حالة الفترات المحاسبية أو قواعد الترحيل داخل مكون التحقق يرسّخ مبدأ **فصل المسؤوليات** في *DDD*؛ إذ يتحقق التكامل من **صحة الحدث الاقتصادي واكتماله الذاتي (`Self-Contained Economic Validity`)**، بينما يحتفظ المحرك المحاسبي وحده بالتحقق المعتمد على **حالة الدفاتر والحسابات (`Ledger-State Validation`)**.
3. **تشخيص الأخطاء المتجمعة دون تعديل الحمولة (`Notification Pattern` & `Immutability`):** اشتراط تصنيف أخطاء التحقق وإرجاع وصف قابل للتشخيص دون تعديل الحمولة الأصلية يتوافق مع **نمط الإشعار (`Notification Pattern`)** لمارتن فاولر (جمع كل الأخطاء في تمريرة واحدة بدلاً من الفشل عند أول خطأ)، ومع معيار **IETF RFC 9457 (`Problem Details`)** و**RFC 6901 (`JSON Pointer`)** لتحديد مواضع الخلل بدقة مع صيانة سجل التدقيق.
4. **منع الرسائل السامة (`Poison Messages`) وعزلها الفوري:** ربط فشل التحقق بتصنيف صريح وإبلاغ مكون التنسيق يمنع إعادة المحاولة العبثية على أخطاء عقدية حتمية، وهو ما يؤصله نمط **قناة الرسائل غير الصالحة (`Invalid Message Channel`)** في *Enterprise Integration Patterns (EIP)*.

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.5 و §3) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| ضمان صحة واكتمال الحدث الموحد شكلياً ودلالياً | Two-Layer Validation (Syntactic Schema + Semantic Business Rules) | OWASP Input Validation Cheat Sheet / EN 16931 & Peppol |
| التحقق من مطابقة الحدث لإصدار المخطط المعتمد | Versioned Schema Validation (`$schema`, `dataschema`) | JSON Schema Draft 2020-12 / CNCF CloudEvents / Schema Registry |
| التحقق من اتساق الإجماليات والبنود والضرائب والخصومات | Arithmetic & Cross-Field Invariants (`BR-CO-10`, `BR-CO-13`, `BR-CO-15`) | EN 16931 / OASIS UBL 2.3 / ISO/IEC 19757-3 (Schematron) |
| منطقية الكميات والأسعار والعملات وقواعد الاتساق القطاعية | Domain Value & Currency Precision Rules + Sectoral CIUS Rules | ISO 4217 / Peppol BIS Billing 3.0 / OWASP |
| حظر التحقق من أرصدة الحسابات أو الفترات المحاسبية أو الترحيل | Bounded Context Separation (Stateless Event vs. Stateful Ledger) | Domain-Driven Design (Eric Evans) / Clean Architecture |
| تصنيف أخطاء التحقق وإرجاع وصف قابل للتشخيص | Notification Pattern + Structured Problem Details + JSON Pointer | Martin Fowler / IETF RFC 9457 / IETF RFC 6901 |
| حظر تعديل الحمولة الأصلية أو الوصول للمحرك | Immutable Source & Stateless Filter + Invalid Message Channel | Enterprise Integration Patterns (EIP) / Azure Architecture Center |

---

## 2. التأصيل المعماري والحدود السياقية (`Architectural Boundaries`)

### 2.1 مرشح تحقق عديم الحالة وقناة الرسائل غير الصالحة (`Pipes and Filters` & `Invalid Message Channel`)

في مرجع *Enterprise Integration Patterns (EIP)* لغريغور هوبه وبوبي وولف، و*Azure Architecture Center*:

- **مرشح مستقل في أنبوب المعالجة (`Stateless Validation Filter`):** يقع مكون التحقق مباشرة بعد مكون التطبيع (`Normalization — §2.4`) وقبل مكون الهوية والتوجيه والربط (`Identity, Routing & Mapping — §2.6`). يستقبل حدثاً اقتصادياً موحداً، ويفحصه بصورة **حتمية وعديمة الحالة (`Deterministic & Stateless`)** استناداً إلى العقد المعتمد وبيانات الحدث نفسه، ثم يمرره إلى المرحلة التالية أو يُصدر نتيجة رفض مصنفة لمكون تنسيق دورة الحياة (`Lifecycle Orchestration — §2.7`).
- **التمييز عن قناة الرسائل الميتة (`Invalid Message Channel` vs. `Dead Letter Channel`):** يؤكد *EIP* أن الرسالة التي تفشل في التحقق الشكلي أو الدلالي ليست فشلاً تشغيلياً مؤقتاً؛ لأن إعادة محاولة معالجة رسالة ناقصة أو غير متزنة حسابياً لن تُصلحها تلقائياً، بل تحوّلها إلى **رسالة سامة (`Poison Message`)** تعطل تدفق الطابور. لذا تُوجَّه فوراً عبر مكون التنسيق إلى مسار العزل والتشخيص (`QUARANTINED_DLQ` / `Invalid Message Channel`) مع وسمها كخطأ عقدي/دلالي نهائي لا يُعاد إرساله آلياً.

### 2.2 الحد الفاصل بين «صحة المجال الاقتصادي» و«صحة الحالة المحاسبية» (`Bounded Context`)

تضع المواصفة المحلية (§2.5 و§3) حداً صارماً:

- **داخل النطاق:** الحقول الإلزامية، اتساق الإجماليات والبنود والضرائب والخصومات، منطقية الكميات والأسعار والعملات، وقواعد الاتساق القطاعية.
- **خارج النطاق:** التحقق من أرصدة الحسابات، حالة الفترات المحاسبية، أو قواعد الترحيل داخل المحرك، والوصول للمحرك مطلقاً.

يستند هذا الفصل إلى مبدأ **السياق المحدود (`Bounded Context`)** في *Domain-Driven Design*:

1. **تحقق قائم على الحدث (`Event-Self-Contained Validation`):** كل قاعدة داخل مكون التحقق يجب أن تكون قابلة للتقييم اعتماداً على **الحدث الموحد وإصدار عقده وقواعد المجال الاقتصادي الثابتة** فقط، دون استعلام عن أرصدة دفتر الأستاذ أو شجرة الحسابات أو حالة إغلاق الفترة المالية.
2. **منع الازدواجية وتضارب الحقيقة:** لو حاول مكون التحقق فحص حالة الفترة المحاسبية أو رصيد حساب العميل، لاضطر إلى الاتصال بالمحرك أو الاحتفاظ بنسخة متأخرة (`Stale Cache`) من حالة الدفتر، مما يكسر عزلة السياق ويولّد حالات رفض زائفة أو متناقضة. يترك هذا النوع من التحقق حصراً للمحرك المحاسبي عند استلام الأمر عبر **بوابة المحرك (`Engine Gateway — §2.8`)**.

### 2.3 عدم جواز تعديل الحمولة الأصلية ومنع التصحيح الصامت (`Immutability & No Silent Coercion`)

تنص مصفوفة الحدود (§3) على حظر **تعديل الحمولة الأصلية** على مكون التحقق. وتجمع المعايير المالية والأمنية (*OWASP* و*EN 16931*) على القاعدة الآتية:

- **لا يجوز للتحقق «إصلاح» البيانات المالية تلقائياً:** إذا كان مجموع البنود لا يساوي الإجمالي المصرّح به، أو كانت العملة غير مطابقة، أو الضريبة ناقصة، يجب **رفض الحدث وتشخيص الفجوة** لا إعادة احتساب الإجمالي وتعديله صمتاً؛ لأن التعديل الصامت يزوّر الإقرار الاقتصادي الصادر من النظام القطاعي ويُفسد المطابقة (`Reconciliation — §2.10`) ومسار التدقيق.

---

## 3. التحقق الشكلي ومطابقة إصدار المخطط (`Structural & Schema Validation` — الوظيفة 1)

تنص الوظيفة الأولى في المواصفة على: *«التحقق من مطابقة الحدث لإصدار المخطط المعتمد»*.

### 3.1 الترتيب الإلزامي: التحقق التركيبي قبل الدلالي (`Syntactic First, Semantic Second`)

وفق **OWASP Input Validation Cheat Sheet**، يجب تنفيذ التحقق في مرحلتين متتاليتين بصرامة:

1. **التحقق التركيبي/الشكلي (`Syntactic Validation`):** التأكد من مطابقة البنية، أنواع البيانات، الحقول الإلزامية، القيود النصية والتنسيقات القياسية (مثل تواريخ `RFC 3339` ورموز العملات `ISO 4217` ورموز وحدات القياس `UN/ECE Rec. 20`)، وإحكام الكائنات ضد الحقول غير المعرفة (`unevaluatedProperties: false`).
2. **التحقق الدلالي (`Semantic Validation`):** لا يبدأ إلا بعد نجاح الطبقة الشكلية، لتفادي أخطاء التشغيل (مثل محاولة إجراء عمليات حسابية على قيمة نصية أو حقل مفقود).

### 3.2 مواصفات المخطط المعتمد وإدارة الإصدارات (`JSON Schema 2020-12` & `Schema Registry`)

1. **معيار `JSON Schema Draft 2020-12`:** يوفّر المعيار الحالي المفردات القياسية لتوصيف العقود الموحدة عبر:
   - معرف المخطط وإصداره (`$schema` و`$id`) المرتبط بسمة `dataschema` في غلاف `CloudEvents` و`contract_version`.
   - فرض الحقول الإلزامية (`required`)، والقيود الشرطية البنيوية (`if` / `then` / `else` و`dependentRequired`) — مثل اشتراط بيانات المرجع الأصلي عند كون نوع المستند إشعاراً دائناً (`Credit Note`).
   - استخدام `unevaluatedProperties` و`prefixItems` لضمان عدم تسرب حقول قطاعية غير مطبّعة عبر حدود المكون.
2. **الربط الصارم بإصدار العقد (`Version-Pinned Validation`):** يتحقق المكون من الحدث مقابل **المخطط المطابق لإصدار العقد المعلن في الغلاف** (كما في `Confluent Schema Registry`)، لا مقابل أحدث إصدار فقط، لضمان عمل إعادة التشغيل (`Replay`) للأحداث التاريخية ذات الإصدارات المتوافقة.

---

## 4. التحقق الحسابي والدلالي وقواعد الاتساق القطاعية (`Arithmetic, Semantic & Sectoral Validation` — الوظيفة 2)

تنص الوظيفة الثانية في المواصفة على: *«التحقق من الاتساق الحسابي والمنطقي لبيانات الحدث الاقتصادي (مثل تساوي مجموع البنود مع الإجمالي)»*، وتضيف الحدود السياقية: *«اتساق الإجماليات والبنود والضرائب والخصومات، منطقية الكميات والأسعار والعملات، وقواعد الاتساق القطاعية»*.

### 4.1 نموذج التحقق متعدد الطبقات في الفوترة القياسية (`OASIS UBL 2.3`, `EN 16931`, `Peppol BIS 3.0`)

تعتمد المواصفة الأوروبية **EN 16931** وتطبيقها الشبكي **Peppol BIS Billing 3.0** (المستندة إلى **OASIS UBL** وقواعد **ISO/IEC 19757-3 Schematron**) على فصل واضح لقواعد التحقق عن المخطط البنيوي، وتضع قواعد حسابية ومنطقية صارمة (`BR-CO-*`) تمثل المرجع المباشر للتحقق الاقتصادي:

| المعادلة / القاعدة القياسية | المرجع في `EN 16931` | الدلالة التطبيقية في مكون التحقق |
| --- | --- | --- |
| **مجموع صافي البنود:** `LineExtensionTotalAmount = Σ LineNetAmount` | `BR-CO-10` | التأكد من أن إجمالي البنود المصرّح به يساوي مجموع صافي كل بند في المستند. |
| **الإجمالي قبل الضريبة:** `TaxExclusiveAmount = Σ LineNetAmount - DocumentAllowances + DocumentCharges` | `BR-CO-13` | التحقق من أن الوعاء الإجمالي قبل الضريبة يعكس خصومات ورسوم مستوى المستند بدقة. |
| **الإجمالي شامل الضريبة:** `TaxInclusiveAmount = TaxExclusiveAmount + TaxTotalAmount` | `BR-CO-15` | التحقق من اتزان الإجمالي النهائي مع الوعاء الخاضع ومجموع الضرائب. |
| **تفصيل الضرائب (`TaxBreakdown`):** `TaxTotal = Σ TaxSubtotal.TaxAmount` | `BR-CO-14` / قواعد الضرائب | التأكد من تطابق مجموع مبالغ الفئات الضريبية الفرعية مع إجمالي الضريبة، واتساق نسبة الضريبة مع وعائها. |
| **المبلغ المستحق (`PayableAmount`):** `TaxInclusiveAmount - PrepaidAmount + PayableRoundingAmount` | قواعد `LegalMonetaryTotal` | التحقق من اتزان صافي المبلغ المستحق للدفع أو التسوية بعد المدفوعات المقدمة والتقريب المصرّح به. |

### 4.2 منطقية الكميات والأسعار والعملات وحدود التقريب (`ISO 4217` & `Rounding Rules`)

1. **دقة العملة والوحدات الصغرى (`ISO 4217`):**
   - التحقق من أن رمز العملة صالح ومعتمد وفق `ISO 4217`، وأن عدد المنازل العشرية في المبالغ النهائية لا يخالف الدقة الصغرى للعملة (مثل `0` لـ `JPY`، و`2` لـ `SAR`/`USD`، و`3` لـ `KWD`/`BHD`) إلا في أسعار الوحدات الوسيطة إذا سمح العقد بدقة أعلى.
   - منع خلط العملات داخل المستند الواحد أو بين البنود والإجماليات ما لم ينص العقد على بنية متعددة العملات صريحة.
2. **منطقية الكميات والأسعار والضرائب:**
   - التحقق من عدم وجود أسعار سالبة غير مبررة أو نسب خصم/ضريبة خارج النطاق المنطقي (مثل نسبة ضريبة سالبة أو خصم يتجاوز $100\%$ في السياقات غير الاستثنائية).
   - التحقق من **اتساق الإشارات (`Sign Consistency`)** بين نوع المستند وقيمه (مثلاً: الفاتورة القياسية مقابل الإشعار الدائن `Credit Note`، حيث يُحظر الخلط العشوائي للإشارات).
3. **إدارة فروق التقريب المحكومة (`Controlled Rounding Tolerance`):**
   - تشير وثائق **EN 16931 / Peppol** إلى أن حساب الضرائب أو صافي البنود قد ينتج عنه فرق بمقدار وحدة صغرى واحدة (مثل $0.01$) نتيجة التقريب على مستوى البند مقابل مستوى الفئة الضريبية. لذلك يُعرَّف في قواعد التحقق حد تسامح صريح وموثق (أو حقل `rounding_amount` صريح) بدلاً من ترك المقارنة عشوائية أو إخفاء فروق حقيقية كبيرة.

### 4.3 قواعد الاتساق القطاعية (`Sectoral Consistency Rules`)

على غرار **CIUS (Core Invoice Usage Specification)** في *EN 16931* ومجموعات قواعد **Peppol** المضافة فوق النواة المشتركة:

- تُطبّق قواعد إضافية خاصة بكل قطاع أو نوع حدث اقتصادي (مثل: اشتراط مرجع فاتورة أصلية في الإشعار الدائن والمرتجع، أو اشتراط وسيلة الدفع وتطابق مجموع المدفوعات مع إجمالي الفاتورة في إغلاق نقاط البيع `POS Settlement`، أو اتساق فترة الاشتراك `period_start <= period_end` في فوترة الاشتراكات).
- تبقى هذه القواعد **قواعد اتساق اقتصادي للحدث**، ولا تتجاوز حدودها لتحديد الحسابات المحاسبية أو مراكز التكلفة المعتمدة (مسؤولية مكون الهوية والربط §2.6 أو المحرك).

---

## 5. تصنيف أخطاء التحقق والتشخيص المهيكل (`Error Classification & Notification Pattern` — الوظيفة 3)

تنص الوظيفة الثالثة في المواصفة على: *«تصنيف أخطاء التحقق وإرجاع وصف قابل للتشخيص دون تعديل الحمولة الأصلية»*.

```mermaid
flowchart LR
    N["حدث اقتصادي موحد<br/>(من مكون التطبيع)"] --> S["1. التحقق الشكلي<br/>(JSON Schema 2020-12)"]
    S -->|نجاح| B["2. التحقق الدلالي والحسابي والقطاعي<br/>(Invariants & Business Rules)"]
    S -->|فشل| C["مجمّع الإشعارات<br/>(Notification Pattern)"]
    B -->|فشل| C
    B -->|نجاح| PASS["مقبول (VALIDATED)<br/>توجيه للهوية والربط"]
    C --> R["تقرير تشخيصي مصنف<br/>(RFC 9457 + JSON Pointer)<br/>توجيه للعزل (Invalid Message Channel)"]
```

### 5.1 نمط الإشعار (`Notification Pattern`) — مارتن فاولر

في مقالته المرجعية *Replacing Throwing Exceptions with Notification in Validations*، يوضح مارتن فاولر أن استخدام الاستثناءات (`Exceptions`) عند أول خطأ تحقق يُنتج تجربة تشخيصية رديئة ومكلفة؛ لأن النظام المصادر سيضطر لإصلاح خطأ واحد وإعادة الإرسال ليكتشف الخطأ الثاني.

- **التطبيق القياسي:** يستخدم مكون التحقق **كائن إشعار جامع (`Validation Notification`)** يمر على جميع قواعد المخطط والقواعد الحسابية والمنطقية الممكن تقييمها في **تمريرة واحدة**، ويُرجع قائمة كاملة ومصنفة بكل الأخطاء المكتشفة مع إبقاء الحمولة الأصلية والحدث الموحد دون أي تعديل.

### 5.2 البنية التشخيصية القياسية للأخطاء (`RFC 9457` + `RFC 6901`)

يوفّر معيار **IETF RFC 9457 (`Problem Details`)** (الذي حلّ محل RFC 7807) ومعيار **IETF RFC 6901 (`JSON Pointer`)** نموذجاً قياسياً لإرجاع وصف قابل للتشخيص آلياً وبشرياً:

1. **هوية الخطأ وملخصه (`type`, `title`, `detail`):** رمز تشخيصي ثابت لنوع المخالفة (مثل `validation/arithmetic-mismatch`)، وعنوان موجز، وشرح دقيق للحالة الحالية (مثل الفارق الرقمي بين مجموع البنود والإجمالي المصرّح به).
2. **الموضع الدقيق للخلل (`pointer` وفق `RFC 6901`):** مسار محدد داخل الحدث الموحد يشير إلى الحقل أو البند المعيب (مثل `/lines/2/net_amount` أو `/totals/tax_inclusive_amount`) دون تعديل الوثيقة.
3. **تصنيف الخطأ ومستوى خطورته (`category`, `severity`, `retryable`):**

| فئة خطأ التحقق | الدلالة | القابلية لإعادة المحاولة التلقائية | الإجراء القياسي في مكون التنسيق |
| --- | --- | --- | --- |
| **`SCHEMA_VIOLATION`** | نقص حقل إلزامي، نوع بيانات خاطئ، تنسيق غير صالح، أو إصدار مخطط غير مطابق | غير قابل (`Non-Retryable`) | عزل فوري (`Invalid Message Channel` / `DLQ`) وإشعار المصدر |
| **`ARITHMETIC_INCONSISTENCY`** | عدم توازن البنود مع الإجمالي أو الضريبة أو الخصومات أو صافي المستحق | غير قابل (`Non-Retryable`) | عزل فوري مع تفاصيل الفارق الحسابي للمراجعة والتصحيح |
| **`SEMANTIC_OR_CURRENCY_ERROR`** | كمية/سعر غير منطقي، دقة عملة مخالفة لـ `ISO 4217`، أو تضارب تواريخ | غير قابل (`Non-Retryable`) | عزل فوري مع الإشارة للموضع الدقيق (`JSON Pointer`) |
| **`SECTORAL_RULE_VIOLATION`** | إخلال بقاعدة اتساق قطاعية (مثل غياب مرجع الفاتورة الأصلية في إشعار دائن) | غير قابل (`Non-Retryable`) | عزل فوري وتصنيف كرفض قطاعي قابل للتشخيص |

> **ملاحظة أمنية وتشغيلية (OWASP):** يجب أن تكون رسائل التشخيص غنية بالمعلومات الفنية والموضعية (`code`, `pointer`, `rule_id`) لتسهيل الإصلاح، مع حجب أي بيانات شخصية حساسة (`PII`) أو أسرار عند كتابة السجلات، والاعتماد على معرف التتبع (`correlation_id`) لربط الخطأ بسجل الاستقبال.

---

## 6. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) والمراجع الرسمية، يُحظر على مكون التحقق الوقوع في الأخطاء المعمارية الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | المكون الصحيح للمسؤولية |
| --- | --- | --- |
| **التحقق من أرصدة الحسابات أو حالة الفترات المحاسبية أو قواعد الترحيل** | يكسر عزلة السياق المحدود (`Bounded Context`) ويحوّل التحقق إلى مكون معتمد على حالة الدفتر (`Stateful`) | المحرك المحاسبي (عبر `Engine Gateway — §2.8`) |
| **تعديل الحمولة الأصلية أو «إصلاح» الإجماليات والضرائب صمتاً** | يزوّر الحدث الاقتصادي الأصلي ويُفسد المطابقة (`Reconciliation`) وأثر التدقيق (`Audit Trail`) | رفض الحدث وإعادته للمصدر أو عزله دون تعديل |
| **إعادة محاولة الحدث المرفوض شكلياً أو حسابياً (`Retry Loop`)** | يحوّل الحدث المعيب إلى رسالة سامة (`Poison Message`) تستنزف الموارد دون فائدة | العزل الفوري عبر `Lifecycle Orchestration` و`Reliability` |
| **التوقف عند أول خطأ تحقق (`Fail-Fast Exception`)** | يحرم المشغّل والنظام المصدر من رؤية بقية أخطاء المستند في تمريرة واحدة (`Notification Pattern`) | مجمّع أخطاء التحقق داخل مكون `Validation` |
| **الاتصال بالأنظمة الخارجية أو بالمحرك لجلب بيانات ناقصة** | ينتهك حدود المرشح عديم الحالة ومصفوفة الحدود (§3) | مكون `Source Connectors` (قبل الاستيعاب) أو `Engine Gateway` |
| **ترجمة معرفات الأصناف أو الفروع أو فحص صلاحية الشركة/الدفتر** | يخلط بين صحة الحدث الاقتصادية الذاتية وبين الربط المؤسسي المصرح به | مكون الهوية والتوجيه والربط (`Identity, Routing & Mapping — §2.6`) |

---

## 7. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **فرض أنبوب تحقق ثنائي المراحل ومقيد بالإصدار:** تنفيذ التحقق التركيبي (`JSON Schema 2020-12` وفق إصدار العقد في الغلاف) أولاً، يليه التحقق الحسابي والدلالي والقطاعي، دون أي اعتماد على حالة المحرك أو قواعد بيانات الدفاتر.
2. **اعتماد ثوابت الاتزان الاقتصادي القياسية:** تضمين قواعد الاتزان المرجعية المستلهمة من `EN 16931` (`BR-CO-10/13/14/15`)، والالتزام بدقة العملات (`ISO 4217`) وحدود تسامح التقريب الصريحة والموثقة.
3. **تطبيق نمط الإشعار (`Notification Pattern`) وبنية `RFC 9457` + `JSON Pointer`:** جمع كل أخطاء التحقق في تمريرة واحدة وإرجاع تقرير تشخيصي مصنف يحدد `rule_id` و`category` و`pointer` و`detail` دون تعديل الحمولة الأصلية.
4. **حظر التصحيح الصامت وإعادة المحاولة التلقائية:** تصنيف جميع أخطاء التحقق كأخطاء نهائية غير قابلة لإعادة المحاولة التلقائية (`Non-Retryable`)، وتوجيهها عبر مكون التنسيق إلى مسار العزل (`QUARANTINED_DLQ` / `Invalid Message Channel`).
5. **فصل قواعد النواة الاقتصادية عن القواعد القطاعية:** تنظيم قواعد التحقق في نواة مشتركة لكل الأحداث الاقتصادية، مع طبقات قواعد قطاعية معزولة لكل نوع حدث أو قطاع، بحيث تبقى كل قاعدة قابلة للاختبار الأحادي الحتمي (`Deterministic Unit Testing`).

---

## 8. المصادر الرسمية والموثوقة

1. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Invalid Message Channel: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/InvalidMessageChannel.html>
   - Pipes and Filters: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/PipesAndFilters.html>
2. **Martin Fowler & Domain-Driven Design:**
   - Replacing Throwing Exceptions with Notification in Validations: <https://martinfowler.com/articles/replaceThrowWithNotification.html>
   - Bounded Context: <https://martinfowler.com/bliki/BoundedContext.html>
3. **Security & Input Validation Standards (OWASP):**
   - OWASP Input Validation Cheat Sheet: <https://cheatsheetseries.owasp.org/cheatsheets/Input_Validation_Cheat_Sheet.html>
4. **Schema & Structural Validation Standards:**
   - JSON Schema Specification (Draft 2020-12): <https://json-schema.org/specification>
   - CNCF CloudEvents v1.0.2 Specification (`dataschema`): <https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/spec.md>
   - Confluent Schema Registry — Schema Validation & Evolution: <https://docs.confluent.io/platform/current/schema-registry/fundamentals/schema-evolution.html>
5. **E-Invoicing, Business Rules & Monetary Standards:**
   - OASIS Universal Business Language (UBL) v2.3: <https://docs.oasis-open.org/ubl/UBL-2.3.html>
   - OpenPeppol — Peppol BIS Billing 3.0 & EN 16931 Business Rules: <https://docs.peppol.eu/poacc/billing/3.0/>
   - OpenPeppol GitHub Repository (`peppol-bis-invoice-3`): <https://github.com/OpenPeppol/peppol-bis-invoice-3>
   - ISO/IEC 19757-3 (Schematron) & EN 16931 Reference: <https://www.iso.org/standard/55982.html>
   - SIX Group — ISO 4217 Currency & Funds Code List: <https://www.six-group.com/en/products-services/financial-information/data-standards.html>
6. **Structured Error Diagnostics (IETF):**
   - IETF RFC 9457 — Problem Details for HTTP APIs (Obsoletes RFC 7807): <https://datatracker.ietf.org/doc/html/rfc9457>
   - IETF RFC 6901 — JavaScript Object Notation (JSON) Pointer: <https://datatracker.ietf.org/doc/html/rfc6901>
