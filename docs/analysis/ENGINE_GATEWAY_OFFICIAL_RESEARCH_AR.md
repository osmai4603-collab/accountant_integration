# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون بوابة المحرك (`Engine Gateway — Anti-Corruption Layer`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.8` والقسم `3`)
- **المكون المستهدف:** مكون بوابة المحرك (`Engine Gateway — Anti-Corruption Layer`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الخمس لمكون بوابة المحرك بالاعتماد على المصادر الهندسية والمعيارية الرسمية الموثوقة (Domain-Driven Design — Anti-Corruption Layer، Microsoft Azure Architecture Center، Enterprise Integration Patterns — Message Translator & Messaging Gateway، IETF `Idempotency-Key` Header Draft، Stripe Idempotent Requests، W3C Trace Context، NIST SP 800-207، IETF RFC 9457 Problem Details، Google AIP-193 Errors، AWS Builders' Library — Timeouts, retries, and backoff with jitter، Kubernetes Readiness Probes & Health Check API).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون بوابة المحرك (`Engine Gateway — Anti-Corruption Layer`) في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L125-L137) ومصفوفة الحدود (§3) وبين المعايير والمصادر الهندسية الرسمية أن **المواصفة المحلية مصممة بدقة عالية وتطابق الأنماط القياسية لعزل السياقات المحاسبية ومنع تسرب تعقيدات المحرك إلى طبقة التكامل**، وذلك في المحاور الآتية:

1. **العزل المعماري بوصفه الحد الوحيد مع المحرك (`Anti-Corruption Layer`):** حصر دور المكون في الترجمة إلى العقد العام للمحرك وتطبيع ردوده وأخطائه، مع حظر تسريب نماذج المحرك الداخلية أو إنشاء قيود محلية بديلة (§2.8 و§3)، يتطابق تماماً مع نمط **طبقة منع التآكل (`Anti-Corruption Layer — ACL`)** في *Domain-Driven Design* وإرشادات **Microsoft Azure Architecture Center**، ومع نمطي **مترجم الرسائل (`Message Translator`)** و**بوابة المراسلة (`Messaging Gateway`)** في *Enterprise Integration Patterns (EIP)*.
2. **نقل السياق الأمني والتتبعي ومنع التكرار:** إرفاق سياق الهوية المعتمدة ومعرفات التتبع ومفتاح عدم التكرار يستند مباشرةً إلى مواصفة **W3C Trace Context** (`traceparent` / `tracestate`)، ومسودة **IETF `Idempotency-Key` HTTP Header**، وممارسات **Stripe Idempotent Requests**، ومبادئ **NIST SP 800-207** في تمرير السياق الموثوق.
3. **التصنيف الثلاثي الدقيق لنتائج المحرك وفصل جدولة إعادة المحاولة:** التمييز الدقيق بين *الرفض المحاسبي النهائي* و*الخطأ المؤقت* و*النتيجة المجهولة* مع حظر احتواء منطق إعادة المحاولة الجدولية داخل البوابة يتطابق مع معيار **RFC 9457 (Problem Details)**، ومعيار **Google AIP-193 (`google.rpc.Status` / `ErrorInfo`)**، وإرشادات **AWS Builders' Library** حول فصل تصنيف الأعطال عن سياسات التأخير والتراجع (`Backoff & Jitter`).
4. **حسم الغموض قبل إعادة الإرسال وفحص الجاهزية التشغيلية:** استرجاع حالة الإرسال أو المعالجة عند انقطاع النتيجة يطابق مبدأ **الاستعلام قبل إعادة المحاولة (`Read-Before-Retry`)** لمنع القيود المزدوجة، بينما يطابق فحص جاهزية المحرك التشغيلية معايير **Readiness Probes** في **Kubernetes** ونمط **Health Check API**.

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.8 و §3) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| الحد الوحيد العازل بين طبقة التكامل والمحرك المحاسبي | Anti-Corruption Layer (`ACL`) + Messaging Gateway | Eric Evans (DDD) / Microsoft Azure Architecture Center / EIP |
| تحويل الحدث الاقتصادي المربوط إلى صيغة الطلب الرسمية للمحرك | Message Translator + Outbound Port Adapter | EIP (`Message Translator`) / Hexagonal Architecture |
| إرفاق سياق الهوية المعتمدة ومعرفات التتبع ومفتاح عدم التكرار | Verified Context Propagation + `W3C Trace Context` + `Idempotency-Key` | NIST SP 800-207 / W3C Trace Context / IETF Draft / Stripe |
| التمييز بين الرفض المحاسبي النهائي، والخطأ المؤقت، والنتيجة المجهولة | Canonical Error Normalization & Three-Way Outcome Classification | RFC 9457 / Google AIP-193 / AWS Builders' Library |
| استرجاع حالة الإرسال أو المعالجة من المحرك عند انقطاع النتيجة | Ambiguous Outcome Inquiry (`Read-Before-Retry` / Idempotent Lookup) | Stripe Idempotent Requests / Distributed Transactions Best Practices |
| فحص جاهزية المحرك التشغيلية | Dependency Readiness Check (`readinessProbe` / Health Check API) | Kubernetes Documentation / Microservices.io |
| حظر احتواء منطق إعادة المحاولة الجدولية أو التطبيع القطاعي أو قيود بديلة | Strict Separation of Gateway Translation vs. Retry Policy & Domain Ledger | EIP / AWS Builders' Library / DDD Bounded Context |

---

## 2. التأصيل المعماري والحدود السياقية (`Anti-Corruption Layer & Architectural Boundaries`)

### 2.1 نمط طبقة منع التآكل (`Anti-Corruption Layer`) — DDD و`Microsoft Azure Architecture Center`

عرّف إريك إيفانز في كتاب *Domain-Driven Design* ووثّق **Microsoft Azure Architecture Center** نمط **Anti-Corruption Layer (ACL)** بوصفه طبقة ترجمة وعزل توضع بين نظامين فرعيين أو سياقين محدودين (`Bounded Contexts`) لا يتشاركان الدلالات أو النماذج نفسها:

- **المشكلة التي يعالجها:** إذا تواصلت مكونات طبقة التكامل (`Normalization`، `Identity & Mapping`، `Lifecycle Orchestration`) مباشرةً مع نماذج المحرك المحاسبي ورموز أخطائه وبروتوكولاته، فإن تغييرات المحرك أو قيوده الهيكلية تتسرب إلى كامل الطبقة وتُفسد النموذج الاقتصادي الموحد (**Model Corruption**).
- **الحل المعماري:** تكون **بوابة المحرك (`Engine Gateway`)** هي المنفذ الوحيد (`Single Egress Boundary`) نحو المحرك المحاسبي؛ فتترجم في الاتجاه الصادر من **العقد الموحد المربوط** إلى **العقد العام للمحرك**، وتترجم في الاتجاه الوارد من **ردود المحرك وأخطائه الخاصة** إلى **نتائج وتصنيفات معيارية موحدة** تفهمها مكونات التنسيق والاعتمادية.

### 2.2 نمطا `Messaging Gateway` و`Message Translator` — Enterprise Integration Patterns

في مرجع *Enterprise Integration Patterns (EIP)*:

- **بوابة المراسلة (`Messaging Gateway`):** تغلف كل تفاصيل النقل والبروتوكول والتسلسل والاتصال بالنظام الخارجي (HTTP/REST أو gRPC أو Message Broker الخاص بالمحرك) خلف واجهة برمجية نظيفة؛ بحيث لا تعرف بقية مكونات `accountant_integration` شيئاً عن عناوين المحرك أو ترويساته أو صيغة استجابته.
- **مترجم الرسائل (`Message Translator`):** يحوّل الرسالة من صيغتها الداخلية المعتمدة (الحدث الموحد المربوط) إلى صيغة الطلب الرسمية التي يفرضها عقد المحرك العام، دون تغيير المعنى الاقتصادي أو اختلاق بيانات.

### 2.3 الفصل الصارم عن المكونات المجاورة (§3)

تفرض مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) حدوداً مانعة للتداخل:

- **مقارنةً بالتطبيع (`Normalization — §2.4`):** يُحظر على بوابة المحرك القيام بأي تطبيع قطاعي (لا تتعامل مع صيغ نقاط البيع أو المتاجر)، بل تستقبل الحدث الموحد المربوط فقط.
- **مقارنةً بالاعتمادية والاسترداد (`Reliability & Recovery — §2.9`):** يُحظر على بوابة المحرك احتواء منطق إعادة المحاولة الجدولية (`Retry Scheduling / Backoff / DLQ`)؛ فالبوابة تنفذ محاولة الإرسال أو الاستعلام الواحدة، وتصنّف النتيجة بدقة، بينما يتولى مكون الاعتمادية قرار متى وكيف يُعاد الإرسال أو يُعزل الحدث.
- **مقارنةً بالمحرك المحاسبي:** يُحظر على بوابة المحرك إنشاء قيود محلية بديلة عند رفض المحرك، لأن سلطة إنشاء القيود وتطبيق السياسات المحاسبية حكر على المحرك وحده.

---

## 3. الترجمة إلى عقد المحرك ونقل السياق (`Contract Translation & Context Propagation`)

تغطي المواصفة المحلية هذا المحور في الوظيفتين الأولى والثانية:

- *«1. تحويل الحدث الاقتصادي المربوط إلى صيغة الطلب الرسمية المعتمدة لدى المحرك.»*
- *«2. إرفاق سياق الهوية المعتمدة ومعرفات التتبع ومفتاح عدم التكرار.»*

### 3.1 التحويل الحتمي إلى العقد العام للمحرك (`Deterministic Contract Translation`)

- تستند البوابة إلى **العقد العام الرسمي للمحرك** (`Public Engine API / Contract`) فقط، ولا تعتمد على الجداول الداخلية للمحرك أو تفاصيل تخزينه.
- تحافظ الترجمة على الدقة المالية (المبالغ العشرية الدقيقة والعملات والأزمنة الثلاثة) وعلى المعرفات المربوطة (`company_id`، `ledger_id`، معرفات الأصناف والأطراف والأبعاد) كما حُلّت في مكون الهوية والربط (§2.6)، مع إرفاق المراجع اللازمة للتدقيق.

### 3.2 مفتاح عدم التكرار (`IETF Idempotency-Key` & `Stripe Idempotent Requests`)

في المعاملات المالية والمحاسبية، تمثل عمليات الترحيل عمليات غير متكافئة بطبيعتها (`Non-Idempotent Operations` مثل `POST`)؛ وإعادة إرسالها دون مفتاح منع تكرار يؤدي إلى قيد مزدوج:

1. **معيار `Idempotency-Key` (مسودة `IETF draft-ietf-httpapi-idempotency-key-header`):**
   - يُمرّر مفتاح عدم التكرار في ترويسة أو حقل مخصص ثابت للحدث الواحد عبر جميع محاولات الإرسال وإعادة التشغيل.
   - يضمن المعيار أنه إذا استقبل المحرك الطلب نفسه بالمفتاح نفسه، يعيد النتيجة المحفوظة بدلاً من تنفيذ الأثر المحاسبي مرة ثانية.
2. **التحقق من تطابق البصمة (`Payload Fingerprint Binding` — Stripe):**
   - تؤكد وثائق **Stripe Idempotent Requests** ضرورة ربط مفتاح عدم التكرار ببصمة الطلب/الحمولة؛ فإذا تغيرت الحمولة لنفس المفتاح يجب رفض الطلب لمنع استخدام مفتاح قديم لعملية مختلفة.

### 3.3 تمرير معرفات التتبع (`W3C Trace Context`) وسياق الهوية المعتمدة (`NIST SP 800-207`)

- **معيار `W3C Trace Context`:**
  - يفرض المعيار تمرير ترويستي `traceparent` (المحتوية على `Trace-ID` و`Parent-ID` و`Trace-Flags`) و`tracestate` عبر حدود الخدمات.
  - بفضل ذلك، يرتبط طلب المحرك وسجلاته ارتباطاً مباشراً بسجل الاستيعاب والتنسيق في `accountant_integration` ضمن أثر تتبع موحد (`End-to-End Distributed Trace`).
- **تمرير سياق الهوية والصلاحيات (`NIST SP 800-207`):**
  - تماشياً مع مبدأ الثقة الصفرية في **NIST SP 800-207**، تنقل البوابة سياق الهوية المؤسسية الموثق (`tenant_id`، `company_id`، `ledger_id`، وهوية المصدر/المشغّل المفوّض) عبر قناة مصادق عليها ومشفرة، ولا تسمح بتمرير سياق غير موثق.

---

## 4. تطبيع الردود والتصنيف الثلاثي للأخطاء (`Response Normalization & Three-Way Classification`)

تنص الوظيفة الثالثة في المواصفة على: *«3. التمييز الدقيق بين الرفض المحاسبي النهائي، والخطأ المؤقت، والنتيجة المجهولة.»*

### 4.1 تطبيع الأخطاء عبر `RFC 9457` و`Google AIP-193`

تُرجع المحركات والخدمات الخارجية أخطاءً بصيغ متفاوتة. لتوحيد التعامل معها دون تسريب صيغة المحرك:

- **معيار `RFC 9457 (Problem Details for HTTP APIs)`:** يوفر بنية قياسية موحدة للأخطاء (`type`، `title`، `status`، `detail`، `instance`، مع حقول امتداد موثقة) تُستخدم لتطبيع ردود المحرك إلى لغة موحدة تفهمها طبقة التكامل.
- **معيار `Google AIP-193 (Errors)`:** يوصي بالاعتماد على رموز حالة معيارية (`google.rpc.Code`) مع بيانات مهيكلة (`google.rpc.ErrorInfo`: `domain`، `reason`، `metadata`) لتمكين الأنظمة المستهلكة من اتخاذ قرارات آلية حتمية دون تحليل النصوص البشرية (`String Parsing`).

### 4.2 التصنيف الثلاثي لنتائج المحرك وفصله عن منطق إعادة المحاولة (`AWS Builders' Library`)

استناداً إلى مقال **AWS Builders' Library — Timeouts, retries, and backoff with jitter** ومعايير **AIP-193**، يجب أن تترجم البوابة كل استجابة أو إخفاق اتصال إلى إحدى الفئات الثلاث الحصرية الآتية:

| الفئة المطبّعة (`Normalized Outcome`) | أمثلة الأسباب الواردة من المحرك / الشبكة | الدلالة المعمارية | الإجراء المترتب خارج البوابة (في `Orchestration` / `Reliability`) |
| --- | --- | --- | --- |
| **1. الرفض المحاسبي النهائي (`Permanent / Terminal Rejection`)** | `400/422`، `INVALID_ARGUMENT`، `FAILED_PRECONDITION`، `PERMISSION_DENIED` (فترة محاسبية مغلقة، حساب غير صالح، قيد غير متوازن، عدم تطابق مفتاح عدم التكرار) | المحرك استلم الطلب ورفضه بسبب قاعدة عمل أو عدم صلاحية؛ إعادة الإرسال بنفس البيانات ستفشل حتماً | **يُمنع إعادة المحاولة آلياً**؛ يُحدّث الحدث بحالة الفشل النهائي ويُعزل أو يُبلغ النظام الطالِب للمعالجة |
| **2. الخطأ المؤقت (`Transient Failure`)** | `429 Too Many Requests`، `503 Service Unavailable`، `RESOURCE_EXHAUSTED`، `UNAVAILABLE` مع تأكيد عدم التنفيذ | عطل عابر أو ضغط لحظي قبل إتمام الترحيل | يُسلَّم إلى **مكون الاعتمادية (`Reliability & Recovery`)** ليطبق سياسة إعادة المحاولة المتدرجة (`Exponential Backoff + Jitter`) |
| **3. النتيجة المجهولة (`Ambiguous / Unknown Outcome`)** | انتهاء مهلة الاتصال/القراءة (`Timeout` / `DEADLINE_EXCEEDED`)، انقطاع الاتصال (`Connection Reset`)، أو `500/502/504` دون تأكيد | قد يكون المحرك قد رحّل القيد فعلاً لكن الرد لم يصل | **يُحظر افتراض الفشل أو إعادة الإرسال العمياء**؛ يجب استدعاء وظيفة **استرجاع الحالة (الوظيفة 4)** أولاً لحسم النتيجة |

> **لماذا لا تجدول البوابة إعادة المحاولة بنفسها؟** يوضح مرجع *AWS Builders' Library* أن خلط منطق إعادة المحاولة داخل عملاء البوابات المتعددة يؤدي إلى **عواصف إعادة المحاولة (`Retry Storms`)** وتضاعف الحمل عند تعافي المحرك. لذلك تحصر المواصفة المحلية الجدولة والتأخير والحد الأقصى للمحاولات في مكون الاعتمادية (§2.9) وتكتفي البوابة بالتصنيف الدقيق.

---

## 5. استرجاع الحالة عند الغموض وفحص جاهزية المحرك (`Status Inquiry & Readiness`)

### 5.1 استرجاع حالة الإرسال أو المعالجة عند انقطاع النتيجة (الوظيفة 4)

عند وقوع **نتيجة مجهولة (`Unknown Outcome`)** بسبب انقطاع الشبكة أو انتهاء المهلة (`Timeout`):

- توفر البوابة عملية **استعلام الحالة (`GetSubmissionStatus / LookupByIdempotencyKey`)** بالاستناد إلى `idempotency_key` أو `correlation_id` المرفق بالطلب الأصلي.
- يُمكّن ذلك مكون **تنسيق دورة الحياة (§2.7)** ومكون **الاعتمادية والاسترداد (§2.9)** من تطبيق قاعدة **التحقق قبل إعادة التشغيل (`Read-Before-Retry`)**؛ فإن تبيّن أن المحرك قد رحّل القيد، تُثبّت النتيجة المؤكدة دون إعادة إرسال، وإن تبيّن عدم وصوله أو عدم معالجته، يُسمح بجدولة إعادة الإرسال بأمان.

### 5.2 فحص جاهزية المحرك التشغيلية (الوظيفة 5)

- استناداً إلى توثيق **Kubernetes (Liveness, Readiness and Startup Probes)** ونمط **Health Check API (Microservices.io)**:
  - يميز معيار **Kubernetes** بين **فحص الحيوية (`Liveness`)** (هل العملية تعمل؟) وبين **فحص الجاهزية (`Readiness`)** (هل الخدمة جاهزة فعلاً لاستقبال طلبات المعالجة الآن؟).
  - توفر بوابة المحرك دالة **فحص جاهزية المحرك التشغيلية (`CheckEngineReadiness`)** للاستعلام عن قدرة المحرك على قبول طلبات الترحيل (بما يشمل صحة الاتصال واعتمادياته الحرجة)، وتعيد حالة معيارية (`READY` / `DEGRADED` / `UNAVAILABLE`) إلى مكونات التنسيق والاعتمادية والمراقبة، دون أن تتخذ قراراً منفرداً بإسقاط الأحداث أو تخزينها.

---

## 6. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) والمصادر الرسمية، يُحظر على بوابة المحرك الوقوع في الأخطاء الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | المكون الصحيح للمسؤولية |
| --- | --- | --- |
| **تسريب نماذج المحرك أو رموز أخطائه الخام إلى طبقة التكامل** | ينسف الغرض من نمط `Anti-Corruption Layer` (DDD / Azure) ويقترن منطق الطبقة بتغييرات المحرك | البوابة تترجم الردود والأخطاء إلى عقد موحد معياري |
| **تضمين منطق إعادة المحاولة الجدولية (`Retry Loops / Backoff`) داخل البوابة** | يسبب عواصف إعادة المحاولة (`AWS Builders' Library`) ويفقد التنسيق والاعتمادية التحكم في الحالة والأقفال | مكون الاعتمادية والاسترداد (`Reliability & Recovery — §2.9`) |
| **إعادة إرسال طلب انقطعت نتيجته (`Timeout`) دون استعلام الحالة أولاً** | يهدد بحدوث ترحيل مالي مزدوج عند تعطل آلية عدم التكرار أو انتهاء صلاحيتها | استرجاع الحالة أولاً (`Status Inquiry`) ثم قرار الاعتمادية |
| **إنشاء قيود محلية بديلة أو تعديل قواعد الترحيل عند رفض المحرك** | ينتهك حدود السياق المحاسبي ويخلق دفاتر ظل غير متطابقة | المحرك المحاسبي وحده؛ والرفض النهائي يُصعَّد للمشغّل/المطابقة |
| **تنفيذ التطبيع القطاعي أو حل خرائط الأصناف والأطراف داخل البوابة** | يخلط مسؤولية التطبيع والربط بمسؤولية الاتصال بالمحرك | التطبيع (`Normalization — §2.4`) والهوية والربط (`§2.6`) |

---

## 7. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **تعريف واجهة مجردة للبوابة (`EngineGatewayPort`) تفصل العقد الداخلي عن المحول التنفيذي:** بحيث تتعامل طبقة التنسيق والاعتمادية مع عمليات محددة بوضوح: `submit_event`، و`query_submission_status`، و`check_readiness`، وتُرجع جميعها نماذج استجابة موحدة ومطبّعة.
2. **إلزامية ثلاثي السياق في كل طلب صادر:** عدم السماح بإرسال أي طلب ترحيل إلى المحرك ما لم يحمل `idempotency_key` ثابتاً للحدث، وسياق الهوية المؤسسية الموثق (`tenant_id`, `company_id`, `ledger_id`)، ومعرفات التتبع وفق `W3C Trace Context`.
3. **توحيد مصفوفة تصنيف أخطاء المحرك (`Error Mapping Table`):** بناء جدول ترجمة صريح يربط كل رمز خطأ من عقد المحرك العام بأحد التصنيفات الثلاثة (`PERMANENT_REJECTION`، `TRANSIENT_FAILURE`، `UNKNOWN_OUTCOME`) مع تضمين بنية خطأ معيارية متوافقة مع `RFC 9457` / `AIP-193`.
4. **عزل مهلة الانتظار (`Bounded Timeouts`) واعتبار أي انتهاء مهلة نتيجة مجهولة:** ضبط مهل اتصال وقراءة صريحة على عميل البوابة، وتحويل كل `Timeout` أو انقطاع شبكة إلى `UNKNOWN_OUTCOME` يستدعي استعلام الحالة قبل أي إعادة إرسال.

---

## 8. المصادر الرسمية والموثوقة

1. **Microsoft Learn — Azure Architecture Center:**
   - Anti-corruption Layer pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/anti-corruption-layer>
2. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Messaging Gateway: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/MessagingGateway.html>
   - Message Translator: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/MessageTranslator.html>
3. **Internet Engineering Task Force (IETF):**
   - The `Idempotency-Key` HTTP Header Field (`draft-ietf-httpapi-idempotency-key-header`): <https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/>
   - RFC 9457 — Problem Details for HTTP APIs: <https://www.rfc-editor.org/info/rfc9457>
4. **Stripe Official Documentation:**
   - Idempotent Requests: <https://docs.stripe.com/api/idempotent_requests>
5. **World Wide Web Consortium (W3C):**
   - W3C Trace Context (`traceparent` / `tracestate`): <https://www.w3.org/TR/trace-context/>
6. **National Institute of Standards and Technology (NIST):**
   - NIST Special Publication 800-207 — Zero Trust Architecture: <https://csrc.nist.gov/pubs/sp/800/207/final>
7. **Google Cloud API Design Guide:**
   - AIP-193 — Errors (`google.rpc.Status` & `google.rpc.ErrorInfo`): <https://google.aip.dev/193>
8. **Amazon Builders' Library (Marc Brooker):**
   - Timeouts, retries, and backoff with jitter: <https://aws.amazon.com/builders-library/timeouts-retries-and-backoff-with-jitter/>
9. **Kubernetes Official Documentation & Microservices.io:**
   - Configure Liveness, Readiness and Startup Probes: <https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/>
   - Health Check API Pattern: <https://microservices.io/patterns/observability/health-check-api.html>
