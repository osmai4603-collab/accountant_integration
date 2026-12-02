# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون العقود الموحدة (`Canonical Contracts`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.3` والقسم `3`)
- **المكون المستهدف:** مكون العقود الموحدة (`Canonical Contracts`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الأربع لمكون العقود الموحدة بالاعتماد على المواصفات القياسية والمصادر الهندسية الرسمية الموثوقة (EIP، Domain-Driven Design، CNCF CloudEvents، Martin Fowler PoEAA & Temporal Patterns، OASIS UBL 2.3، UN/ECE Rec. 20، ISO 4217، Google `google.type.Money`، Semantic Versioning 2.0.0، Confluent Schema Registry).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون العقود الموحدة (`Canonical Contracts`) في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L56-L68) وبين المعايير والمصادر الرسمية المعتمدة في هندسة البرمجيات والتكامل المالي أن **المواصفة المحلية متوافقة بدرجة عالية مع الممارسات المعمارية القياسية**، ولا سيما في النقاط الآتية:

1. **تعريف اللغة المشتركة والمنشورة للطبقة:** حصر دور المكون في تعريف غلاف الحدث الموحد والنماذج الاقتصادية وحالات دورة الحياة وإصداراتها — مع حظر اعتماده على أي مكون آخر أو على المحرك المحاسبي (§3) — يطابق تماماً نمط **نموذج البيانات الموحد (`Canonical Data Model`)** في *EIP* ومفهوم **اللغة المنشورة (`Published Language`)** داخل **السياق المحدود (`Bounded Context`)** في *Domain-Driven Design*.
2. **الفصل الزمني الدقيق في الغلاف الموحد:** اشتراط فصل *وقت الوقوع* عن *وقت السريان الاقتصادي* عن *وقت الاستلام* يتوافق مباشرة مع معيار **CloudEvents (CNCF)** ومع أنماط **التاريخ ثنائي الزمن (`Bitemporal History`)** التي يؤصلها مارتن فاولر للأنظمة المالية والتدقيقية.
3. **حماية الدقة المالية وتقييس النموذج الاقتصادي:** توصيف العناصر الاقتصادية القياسية (الأطراف، المستندات، البنود، الكميات، الوحدات، الأسعار، الضرائب، الخصومات، العملات، الأبعاد) بصيغة تمنع فقدان الدقة المالية يتطابق مع **نمط النقود (`Money Pattern`)** ومعايير **ISO 4217** و**OASIS UBL 2.3** و**UN/ECE Recommendation No. 20**.
4. **حوكمة الإصدارات ودورة الحياة كعقد صوري:** فصل تعريف **حالات دورة الحياة والانتقالات المسموح بها** عن منطق التنسيق التنفيذي، وضبط قواعد التوافق والإصدارات، يتسق مع معايير **SemVer 2.0.0** وتطور المخططات (`Schema Evolution`) وآلات الحالة المحدودة (`Finite State Machines`).

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.3 و §3) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| تعريف اللغة المشتركة عبر غلاف ونموذج موحد | Canonical Data Model / Ubiquitous & Published Language | Enterprise Integration Patterns (EIP) / Eric Evans (DDD) |
| منع الاعتماد على أي مكون آخر أو المحرك | Dependency Rule / Shared Contract Kernel | Clean & Hexagonal Architecture / DDD |
| توصيف غلاف الحدث الموحد وفصل أوقاته الثلاثة | Event Envelope (`CloudEvents`) + Bitemporal / Tri-Temporal Model | CNCF CloudEvents v1.0.2 / Martin Fowler (Bitemporal History) |
| توصيف النموذج الاقتصادي الموحد (أطراف، بنود، ضرائب، خصومات...) | Standardized Business Document Model (`Invoice`, `AllowanceCharge`, `TaxTotal`, `LegalMonetaryTotal`) | OASIS UBL 2.3 / UN/ECE Recommendation No. 20 |
| منع فقدان الدقة المالية | `Money` Value Object / Exact Minor Units / Fixed-Point Decimal | Martin Fowler (PoEAA) / ISO 4217 / `google.type.Money` |
| ضبط سياسة إصدارات العقود وقواعد التوافق | Semantic Versioning & Transitive Schema Compatibility | SemVer 2.0.0 / Confluent Schema Registry / Tolerant Reader |
| تعريف حالات دورة حياة الحدث والانتقالات المسموح بها | Declarative Finite State Machine (FSM) Specification | State Pattern / Distributed Workflow Lifecycle Modeling |

---

## 2. التأصيل المعماري والحدود السياقية (`Architectural Boundaries`)

### 2.1 نمط نموذج البيانات الموحد (`Canonical Data Model`) — Enterprise Integration Patterns

في مرجع *Enterprise Integration Patterns (EIP)* لغريغور هوبه وبوبي وولف، يعالج **نموذج البيانات الموحد (`Canonical Data Model`)** معضلة التكامل المباشر من نقطة إلى نقطة (`Point-to-Point`) بين $N$ من الأنظمة القطاعية المصدرية و$M$ من المستهلكين:

- **خفض التعقيد من $N \times M$ إلى $N + M$:** بدلاً من كتابة مترجم خاص بين كل نظام قطاعي وكل صيغة داخلية، يترجم مكون التطبيع (`Normalization`) كل نظام مصدر **مرة واحدة** إلى العقد الموحد، بينما تترجم بوابة المحرك (`Engine Gateway`) من العقد الموحد إلى عقد المحرك المحاسبي **مرة واحدة**.
- **تجنب نموذج المؤسسة المتضخم (`Monolithic Canonical Model`):** تحذر أدبيات *EIP* و*DDD* من محاولة بناء نموذج موحد ضخم يضم كل مفاهيم المؤسسة دفعة واحدة. وتلتزم المواصفة المحلية بهذا التحذير عبر حصر النموذج الموحد في **اللغة المشتركة لطبقة التكامل فقط**، مع استبعاد قواعد التشغيل الخاصة بمصدر معين واستبعاد عقود المحرك المحاسبي.

### 2.2 اللغة المشتركة واللغة المنشورة (`Ubiquitous Language` & `Published Language`) — DDD

في *التصميم الموجه بالمجال (Domain-Driven Design)* لإريك إيفانز ومارتن فاولر:

- **السياق المحدود (`Bounded Context`):** تمثل طبقة `accountant_integration` سياقاً محدوداً مستقلاً، ويمثل مكون العقود الموحدة **اللغة المشتركة (`Ubiquitous Language`)** التي يتحدثها التطبيع والتحقق والربط وتنسيق دورة الحياة وبوابة المحرك.
- **اللغة المنشورة (`Published Language`):** تعمل العقود الموحدة بوصفها وثيقة التخاطب القياسية المعلنة بين حدود المكونات؛ فلا يتسرب نموذج أي نظام قطاعات خارجي إلى داخل الطبقة، ولا يتسرب نموذج المحرك المحاسبي الداخلي إلى مكونات التطبيع والتحقق.

### 2.3 قاعدة الاعتماد الصفرية (`Zero-Dependency Boundary`)

تفرض مصفوفة الحدود في المواصفة (§3) قاعدة صارمة: **يُحظر على مكون العقود الموحدة الاعتماد على أي مكون آخر أو على المحرك**.

- يجب أن يكون هذا المكون **نواة تعريفات نقية (`Pure Declarative Contract Core`)**؛ لا يستورد موصلات، ولا قواعد بيانات، ولا مخازن حالات، ولا عملاء شبكة، ولا عملاء للمحرك المحاسبي.
- جميع المكونات الأخرى (`Normalization`، `Validation`، `Identity & Mapping`، `Lifecycle Orchestration`، `Engine Gateway`) هي التي تعتمد على `Canonical Contracts` في اتجاه واحد إلى الداخل (`Inward Dependency`).

---

## 3. غلاف الحدث الموحد وفصل الأزمنة (`Event Envelope & Temporal Semantics`)

تنص الوظيفة الأولى في المواصفة على: *«توصيف غلاف الحدث الموحد وفصل أوقاته (وقت الوقوع، وقت السريان الاقتصادي، وقت الاستلام)»*.

### 3.1 بنية الغلاف الموحد بالاستناد إلى `CloudEvents v1.0.2` (CNCF)

يفرق تصميم الطبقة بين **غلاف الاستقبال الأولي الخام** الذي ينتجه مكون الموصلات (§2.1) وبين **غلاف الحدث الموحد (`Canonical Event Envelope`)** الذي يصفه مكون العقود الموحدة. وفق مواصفة **CloudEvents v1.0.2**:

- **سمات الهوية والسياق الأساسية:**
  - `id`: المعرف الفريد للحدث الموحد (مع الحفاظ على مرجع المعرف الخارجي للمصدر ومعرف التتبع/الارتباط `correlation_id`).
  - `source`: معرف النظام القطاعي أو القناة المصدرية بصيغة `URI-reference`.
  - `type`: نوع الحدث الاقتصادي الموحد (مثل `commerce.invoice.issued` أو `pos.settlement.closed`).
  - `specversion`: إصدار بنية الغلاف.
  - `dataschema`: معرف `URI` يحدد المخطط الدقيق وإصدار العقد الذي تخضع له الحمولة الاقتصادية (`data`).
  - `datacontenttype`: صيغة التمثيل (مثل `application/json` أو صيغة ثنائية معتمدة).
- **سمات الامتداد السياقية (`Extension Attributes`):** تسمح مواصفة `CloudEvents` بإضافة سمات امتداد موثقة مثل: إصدار العقد (`contract_version`)، ومعرف المستأجر/الكيان بعد الحل أو مرجع سياق الاستقبال، وحالة دورة الحياة.

### 3.2 فصل الأزمنة الثلاثة (`Tri-Temporal Separation`) — مارتن فاولر

تؤصل مقالة مارتن فاولر حول **التاريخ ثنائي الزمن (`Bitemporal History`)** وأنماطه الزمنية أن الأنظمة المالية والتدقيقية تفشل إذا اكتفت بطابع زمني واحد؛ لأن الأحداث المالية تخضع لفترات محاسبية مغلقة ولتصحيحات بأثر رجعي (`Retroactive Corrections`). وبناءً عليه، يفرض العقد الموحد ثلاثة حقول زمنية مستقلة بصيغة قياسية موحدة (**RFC 3339** مع المنطقة الزمنية أو `UTC`):

| البعد الزمني في المواصفة | التسمية المرجعية (Fowler / Accounting) | الدلالة والغرض المعماري |
| --- | --- | --- |
| **وقت الوقوع (`occurred_at`)** | Event / Occurrence Time (`CloudEvents time`) | اللحظة الفعلية التي وقع فيها النشاط التشغيلي في النظام القطاعي (مثل لحظة إصدار الفاتورة في نقطة البيع). |
| **وقت السريان الاقتصادي (`effective_at`)** | Actual / Valid / Accounting Effective Time | التاريخ الذي يُعترف فيه بالأثر الاقتصادي والمحاسبي (مثل تاريخ استحقاق الإيراد أو المصروف أو تاريخ الفترة المحاسبية المستهدفة). قد يختلف عن وقت الوقوع في التسويات والقيود الراجعة. |
| **وقت الاستلام (`received_at`)** | Record / Ingestion Time | اللحظة التي استقبلت فيها طبقة التكامل الرسالة وثبّتتها في سجل الاستيعاب الدائم (`Inbox`). يُستخدم للتدقيق والمطابقة وحساب زمن التأخير (`Latency`) دون التأثير على التاريخ المحاسبي. |

> **أهمية الفصل:** لو طُبّق الترحيل المحاسبي بناءً على `received_at`، فإن تأخر شبكة لساعة واحدة منتصف ليل نهاية الشهر سينقل إيراداً من شهر إلى الشهر التالي ويفسد القوائم المالية. ولو استُخدم `occurred_at` وحده، لعجز النظام عن معالجة التسويات المؤرخة مسبقاً أو لاحقاً (`effective_at`).

---

## 4. النموذج الاقتصادي الموحد والدقة المالية (`Canonical Economic Model & Financial Precision`)

تنص الوظيفة الثانية في المواصفة على: *«توصيف الحدث الاقتصادي الموحد بصيغة دقيقة تمنع فقدان الدقة المالية»*، وتحدد الحدود السياقية عناصره: *«الأطراف، المستندات، البنود، الكميات، الوحدات، الأسعار، الضرائب، الخصومات، العملات، الأبعاد»*.

### 4.1 البنية القياسية للنموذج الاقتصادي — `OASIS UBL 2.3` و`UN/ECE Rec. 20`

يُعد معيار **OASIS Universal Business Language (UBL 2.3)** (المعتمد دولياً في الفوترة الإلكترونية مثل *Peppol BIS 3.0* و*EN 16931*) المرجع الأشمل لتوحيد المستندات التجارية والاقتصادية دون ربطها بنظام قطاعي بعينه:

1. **المستند (`Document`):** يضم نوع المستند الاقتصادي (فاتورة، إشعار دائن، إشعار مدين، سند قبض/صرف، تسوية)، ورقم المستند المرجعي لدى المصدر، وتواريخ الإصدار والاستحقاق.
2. **الأطراف (`Parties`):** تعريف قياسي للطرف البائع/المورد، والمشتري/العميل، أو المستفيد، عبر معرفات المصدر والنوع القانوني دون افتراض معرفات المحرك الداخلية.
3. **البنود والكميات والوحدات (`Lines, Quantities & Units`):**
   - كل بند يحمل وصفاً، ومرجع الصنف/الخدمة، والكمية (`Quantity`)، ورمز وحدة القياس (`unitCode`).
   - يوصي معيار UBL وPeppol باعتماد **UN/ECE Recommendation No. 20** لترميز وحدات القياس بأكواد قياسية من 3 خانات (مثل `C62` للقطعة/الوحدة، `KGM` للكيلوغرام، `MTR` للمتر، `HUR` للساعة)، مع استخدام **Rec. 21** عند الحاجة لوحدات التعبئة.
4. **الأسعار والخصومات والرسوم (`Prices, Allowances & Charges`):**
   - اتباع نموذج `cac:AllowanceCharge` في UBL للتمييز الصريح بين الخصم (`ChargeIndicator = false`) والرسم الإضافي (`ChargeIndicator = true`) مع توثيق السبب والمبلغ الأساسي (`BaseAmount`) والنسبة سواء على مستوى البند أو مستوى المستند.
5. **الضرائب (`Taxes`):** اتباع بنية `cac:TaxTotal` و`cac:TaxSubtotal` لتوثيق المبلغ الخاضع للضريبة، وفئة الضريبة، ونسبتها، ومبلغ الضريبة الصافي لكل فئة ضريبية.
6. **الإجماليات القياسية (`Monetary Totals`):** فصل إجماليات المستند بوضوح على غرار `cac:LegalMonetaryTotal`:
   - مجموع صافي البنود (`LineExtensionTotalAmount`)
   - الإجمالي قبل الضريبة (`TaxExclusiveAmount`)
   - الإجمالي شامل الضريبة (`TaxInclusiveAmount`)
   - إجمالي الخصومات والرسوم على مستوى المستند (`AllowanceTotalAmount`, `ChargeTotalAmount`)
   - المبالغ المدفوعة مسبقاً (`PrepaidAmount`) والمبلغ النهائي المستحق (`PayableAmount`).
7. **الأبعاد التحليلية (`Analytical Dimensions`):** حقول منظمة (مفاتيح/قيم معيارية) للفرع، ومركز التكلفة، والمشروع، وقناة البيع، لتمريرها لاحقاً عبر مكون الهوية والربط.

### 4.2 منع فقدان الدقة المالية (`Money Pattern`, `ISO 4217`, `google.type.Money`)

تُجمع المراجع المالية والهندسية الرسمية على القواعد الآتية لمنع أخطاء التقريب وفقدان السنتات/الهللات:

1. **الحظر المطلق للأرقام العائمة الثنائية (`IEEE 754 float / double`):**
   - يوضح مارتن فاولر في نمط **Money (PoEAA)** أن التمثيل الثنائي العائم لا يستطيع تمثيل الكسور العشرية بدقة (مثال: $0.1 + 0.2 \neq 0.3$)، مما ينتج عنه فقدان متراكم للقيم المالية عبر آلاف المعاملات.
2. **نمط كائن القيمة النقدية (`Money Value Object`):**
   - يُمثَّل كل مبلغ مالي كزوج غير قابل للتعديل (`Immutable Value Object`) يجمع **القيمة الدقيقة** مع **رمز العملة**، لمنع جمع عملتين مختلفتين عن طريق الخطأ (مثل جمع `SAR` مع `USD` أو `KWD`).
   - يشمل النمط آلية التوزيع النسبي (`allocate`) عند تقسيم مبلغ على بنود أو أطراف بحيث لا تضيع بقايا التقريب.
3. **الالتزام بمعيار `ISO 4217` والوحدات الصغرى (`Minor Units`):**
   - يُلزم المعيار باستخدام رمز العملة ثلاثي الأحرف (`currency_code` مثل `SAR`, `USD`, `EUR`, `KWD`, `JPY`).
   - **تنبيه حرج لعملات المنطقة:** تختلف العملات في عدد منازلها العشرية (`Minor Unit`) وفق جدول **ISO 4217** (الذي تديره *SIX Group*):
     - **0 منازل عشرية:** مثل `JPY`, `KRW`, `XOF` (الوحدة الصغرى تساوي الوحدة الأساسية).
     - **منزلتان عشريتان:** مثل `SAR`, `AED`, `USD`, `EUR`, `GBP` ($1/100$).
     - **3 منازل عشرية:** مثل `KWD`, `BHD`, `OMR`, `JOD`, `IQD`, `TND`, `LYD` ($1/1000$).
   - لذلك، إذا استُخدم تمثيل الأعداد الصحيحة للوحدات الصغرى (`minor_units`)، فيجب ربطه دائماً بمقياس العملة الرسمي في `ISO 4217`، أو استخدام تمثيل عشري ثابت الدقة (`Fixed-Point Decimal`) أو نموذج **`google.type.Money`** (`currency_code: string` + `units: int64` + `nanos: int32` بدقة $10^{-9}$) الذي يسمح أيضاً بتمثيل أسعار الوحدات وأسعار الصرف ذات الكسور الدقيقة قبل التقريب المحاسبي النهائي.

---

## 5. سياسة إصدارات العقود وقواعد التوافق (`Versioning & Schema Compatibility`)

تنص الوظيفة الثالثة في المواصفة على: *«ضبط سياسة إصدارات العقود (Versioning) وقواعد التوافق»*.

### 5.1 الترقيم الدلالي (`Semantic Versioning 2.0.0`)

تحدد مواصفة **SemVer 2.0.0** ثلاث مستويات للتغيير في العقد العام:

- **`MAJOR` (كسر التوافق):** حذف حقل إلزامي، تغيير نوع بيانات حقل، تغيير الدلالة الاقتصادية لحقل، أو حذف حالة من آلة الحالات. يتطلب رفع رقم الإصدار الرئيسي وإتاحة مسار تعايش أو ترحيل واضح.
- **`MINOR` (إضافة متوافقة للخلف):** إضافة حقل اختياري جديد أو نوع حدث جديد أو سمة امتداد اختيارية دون كسر المستهلكين الحاليين.
- **`PATCH` (تعديل غير هيكلي):** تصحيح وصف توثيقي أو أمثلة دون تغيير بنية المخطط أو قواعد التحقق.

### 5.2 أوضاع توافق المخططات (`Confluent Schema Registry Compatibility Modes`)

تعرّف وثائق **Confluent Schema Registry** سبعة أوضاع لتطور المخططات؛ أبرزها في طبقة تكامل محاسبية تحفظ الأحداث وتعيد تشغيلها (`Replay / DLQ`):

- **`BACKWARD` / `BACKWARD_TRANSITIVE`:** يستطيع العقد/المستهلك الجديد قراءة البيانات المكتوبة بإصدار سابق (أو **كل** الإصدارات السابقة في الوضع العابر `TRANSITIVE`).
- **`FORWARD` / `FORWARD_TRANSITIVE`:** يستطيع المستهلك القديم قراءة البيانات المكتوبة بالإصدار الجديد.
- **`FULL` / `FULL_TRANSITIVE`:** تحقق التوافق بالاتجاهين معاً عبر كل الإصدارات التاريخية.

> **الاختيار المرجعي لطبقة التكامل:** نظراً لأن طبقة التكامل تحتفظ بسجل استقبال دائم (`Inbox`) وبأحداث معزولة (`DLQ`) قد يُعاد تشغيلها بعد أشهر، فإن الوضع **العابر (`BACKWARD_TRANSITIVE` أو `FULL_TRANSITIVE`)** ضروري لمنع فشل معالجة الأحداث التاريخية عند ترقية العقود.

### 5.3 نمط القارئ المتسامح (`Tolerant Reader`) — مارتن فاولر

يوصي مارتن فاولر في نمط **Tolerant Reader** (المستمد من مبدأ بوستل) بأن يقرأ المستهلك الحقول التي يحتاجها فقط ويتجاهل الحقول الإضافية غير المعروفة عند استهلاك رسائل أحدث في الإصدارات الثانوية (`MINOR`)، مع ربط كل حدث بمعرف مخططه (`dataschema` في `CloudEvents` أو `contract_version`) لضمان تطبيق قواعد التحقق المطابقة لإصداره تحديداً.

---

## 6. حالات دورة حياة الحدث والانتقالات المسموح بها (`Event Lifecycle State Machine`)

تنص الوظيفة الرابعة في المواصفة على: *«تعريف حالات دورة حياة الحدث والانتقالات المسموح بها بينها»*.

### 6.1 الفصل بين «تعريف آلة الحالة» و«تنفيذ تنسيق الدورة»

وفق مبادئ **آلات الحالة المحدودة (`Finite State Machines — FSM`)** ونمط **State Pattern**:

- يملك مكون **العقود الموحدة (`Canonical Contracts`)** التعريف الصوري الثابت لقائمة الحالات المسموح بها (`States`) وجدول الانتقالات القانونية (`Allowed Transitions`) وشروط الحراسة الدلالية (`Guard Semantics`) والحالات الطرفية (`Terminal States`).
- يملك مكون **تنسيق دورة الحياة (`Lifecycle Orchestration`, §2.7)** تنفيذ هذه الانتقالات فعلياً، وإدارة أقفال التزامن، وحفظ الحالة المؤكدة في التخزين.

### 6.2 نموذج الحالات والانتقالات المرجعي لطبقة `accountant_integration`

استناداً إلى تدفق المكونات في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)، تغطي دورة الحياة الموحدة الحالات الآتية:

```mermaid
stateDiagram-v2
    [*] --> RECEIVED : "استيعاب وحفظ دائم (Inbox)"
    RECEIVED --> NORMALIZED : "تطبيع ناجح للنموذج الموحد"
    RECEIVED --> QUARANTINED_DLQ : "غياب المحول أو تلف قاتل"
    NORMALIZED --> VALIDATED : "نجاح التحقق الشكلي والدلالي"
    NORMALIZED --> QUARANTINED_DLQ : "فشل تحقق دلالي نهائي"
    VALIDATED --> ROUTED_MAPPED : "حل الهوية وتطبيق الخرائط"
    VALIDATED --> QUARANTINED_DLQ : "سياق غير مصرح أو خريطة مفقودة"
    ROUTED_MAPPED --> DISPATCHED : "تسليم لبوابة المحرك"
    DISPATCHED --> POSTED_SUCCEEDED : "تأكيد الترحيل من المحرك"
    DISPATCHED --> FAILED_RETRYABLE : "خطأ مؤقت أو نتيجة مجهولة"
    DISPATCHED --> REJECTED_ACCOUNTING : "رفض محاسبي نهائي من المحرك"
    FAILED_RETRYABLE --> DISPATCHED : "إعادة محاولة مجدولة"
    FAILED_RETRYABLE --> QUARANTINED_DLQ : "استنفاد المحاولات"
    QUARANTINED_DLQ --> RECEIVED : "إعادة تشغيل مصرح بها (Replay)"
    REJECTED_ACCOUNTING --> RECEIVED : "إعادة تشغيل بعد المعالجة"
    POSTED_SUCCEEDED --> [*]
```

**قواعد حوكمة الانتقالات في العقد:**

1. **عدم القفز على المراحل:** يُحظر الانتقال مباشرة من `RECEIVED` إلى `DISPATCHED` دون المرور بـ `NORMALIZED` و`VALIDATED` و`ROUTED_MAPPED`.
2. **التكرار الآمن (`Idempotent Transitions`):** إعادة تطبيق نفس حدث الانتقال على حالة منتهية أو متطابقة لا يُحدث انتقالاً غير قانوني ولا يولد أثراً مكرراً.
3. **تأكيد الحالة الطرفية:** لا يُعد الحدث منتهياً نجاحاً (`POSTED_SUCCEEDED`) إلا بتأكيد صريح من المحرك عبر بوابة المحرك، ولا ينتقل أي حدث من `REJECTED_ACCOUNTING` تلقائياً دون تدخل أو تصحيح مسبب الرفض.

---

## 7. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) والمراجع الرسمية، يُحظر على مكون العقود الموحدة الوقوع في الأخطاء المعمارية الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | المكون الصحيح للمسؤولية |
| --- | --- | --- |
| **استيراد نماذج أو معرفات المحرك المحاسبي داخل العقود الموحدة** | يكسر عزلة السياق المحدود ويحوّل اللغة المشتركة إلى تبعية مباشرة لعقد المحرك الداخلي | مكون بوابة المحرك (`Engine Gateway`) |
| **تضمين حقول خاصة بنظام قطاعي واحد داخل النموذج الاقتصادي الموحد** | يُفقد النموذج عموميته ويعيد تعقيد الربط المباشر ($N \times M$) | مكون التطبيع (`Normalization`) ومرجع الحمولة الخام |
| **استخدام `float` أو `double` لتمثيل المبالغ أو الضرائب أو الأسعار** | يؤدي لفقدان الدقة العشرية ($0.1 + 0.2 \neq 0.3$) وفشل اتزان القيود المحاسبية | داخل العقود الموحدة (باستخدام `Decimal` / `Minor Units` / `Money`) |
| **دمج وقت الاستلام ووقت الوقوع ووقت السريان الاقتصادي في حقل واحد** | يُفسد إغلاق الفترات المحاسبية والتسويات الراجعة ومسار التدقيق (`Bitemporal History`) | داخل غلاف الحدث الموحد (`Canonical Event Envelope`) |
| **كتابة منطق تنفيذ التحقق أو استعلامات التخزين أو محركات قواعد العمل داخل العقد** | ينتهك قاعدة الاعتماد الصفرية ويخلط التوصيف بالتنفيذ | مكونات `Validation` و`Lifecycle Orchestration` و`Ingestion` |
| **كسر توافق المخطط دون رفع الإصدار الرئيسي (`MAJOR`)** | يتسبب في فشل فك تسلسل الأحداث القديمة المخزنة في `Inbox` أو `DLQ` أثناء `Replay` | سياسة إصدارات العقود (`Versioning`) |

---

## 8. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **اعتماد حزمة عقود مجردة بلا تبعيات (`Zero-Dependency Contract Package`):** تقتصر على تعريف الغلاف، والنموذج الاقتصادي، وكائن القيمة `Money`، وثوابت دورة الحياة، وإصدارات العقود فقط.
2. **توحيد بنية الغلاف بثلاثة أزمنة صريحة:** إلزام كل حدث موحد بتضمين `occurred_at` و`effective_at` و`received_at` بصيغة RFC 3339، إضافةً إلى `contract_version` و`schema_uri` ومعرفات التتبع والربط.
3. **فرض دقة مالية صارمة بالاقتران مع `ISO 4217`:** حظر الأرقام العائمة الثنائية نهائياً في أي عقد مالي، وتوحيد تمثيل المبالغ عبر `Money` (مبلغ دقيق + رمز عملة `ISO 4217` مع مراعاة العملات ذات 0 و2 و3 منازل عشرية) وتوحيد وحدات القياس وفق `UN/ECE Rec. 20`.
4. **بناء النموذج الاقتصادي على مفاهيم `OASIS UBL 2.3`:** فصل المستند، والأطراف، والبنود، والكميات، والأسعار، والخصومات/الرسوم (`AllowanceCharge`)، والضرائب (`TaxTotal`)، والإجماليات (`MonetaryTotal`)، والأبعاد التحليلية بصورة متسقة.
5. **تطبيق التوافق العابر (`Transitive Compatibility`) وآلة حالة صريحة:** ضبط سياسة الإصدارات وفق `SemVer 2.0.0` مع التوافق الخلفي العابر للأحداث القابلة لإعادة التشغيل، وتوثيق جدول انتقالات دورة الحياة كمرجع ملزم لمكون التنسيق.

---

## 9. المصادر الرسمية والموثوقة

1. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Canonical Data Model: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/CanonicalDataModel.html>
2. **Domain-Driven Design & Martin Fowler (Strategic Design & Patterns):**
   - Bounded Context: <https://martinfowler.com/bliki/BoundedContext.html>
   - Ubiquitous Language: <https://martinfowler.com/bliki/UbiquitousLanguage.html>
   - Tolerant Reader Pattern: <https://martinfowler.com/bliki/TolerantReader.html>
   - Money Pattern (PoEAA): <https://martinfowler.com/eaaCatalog/money.html>
   - Bitemporal History: <https://martinfowler.com/articles/bitemporal-history.html>
3. **Cloud Native Computing Foundation (CNCF) — CloudEvents:**
   - CloudEvents v1.0.2 Specification: <https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/spec.md>
4. **OASIS Universal Business Language (UBL) & UN/CEFACT:**
   - OASIS UBL v2.3 Standard Specification: <https://docs.oasis-open.org/ubl/UBL-2.3.html>
   - UN/ECE Recommendation No. 20 (Codes for Units of Measure): <https://unece.org/trade/uncefact/cl-recommendations>
5. **ISO 4217 & Exact Monetary Representation:**
   - SIX Group — ISO 4217 Currency & Funds Code List (Official Maintenance Agency): <https://www.six-group.com/en/products-services/financial-information/data-standards.html>
   - Google APIs Common Types — `google.type.Money` Definition: <https://github.com/googleapis/googleapis/blob/master/google/type/money.proto>
6. **Versioning & Schema Evolution:**
   - Semantic Versioning 2.0.0 Specification: <https://semver.org/>
   - Confluent Schema Registry — Schema Evolution and Compatibility: <https://docs.confluent.io/platform/current/schema-registry/fundamentals/schema-evolution.html>
