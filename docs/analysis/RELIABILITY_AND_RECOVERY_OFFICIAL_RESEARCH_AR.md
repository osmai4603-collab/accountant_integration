# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون الاعتمادية والاسترداد (`Reliability & Recovery`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.9` والقسم `3`)
- **المكون المستهدف:** مكون الاعتمادية والاسترداد (`Reliability & Recovery`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الخمس لمكون الاعتمادية والاسترداد بالاعتماد على المعايير والمصادر الهندسية الرسمية الموثوقة (Microsoft Azure Architecture Center — Transient Fault Handling / Retry / Circuit Breaker، Amazon Builders' Library — Timeouts, Retries, and Backoff with Jitter & Making Retries Safe with Idempotent APIs، Google SRE Book — Addressing Cascading Failures / Retry Budgets، Google AIP-194 — Automatic Retry Configuration، Enterprise Integration Patterns — Dead Letter Channel / Invalid Message Channel / Idempotent Receiver، Microservices.io — Transactional Outbox / Polling Publisher / Transaction Log Tailing، وStripe API Documentation — Idempotent Requests).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون **الاعتمادية والاسترداد (`Reliability & Recovery`)** في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L140-L152) ومصفوفة الحدود (§3) وبين المصادر الهندسية الرسمية الموثوقة أن **المواصفة المحلية تتسق بالكامل مع المعايير القياسية لهندسة الموثوقية ومنع الازدواج المالي في الأنظمة الموزعة**، وذلك عبر المحاور الخمسة الآتية:

1. **التصنيف الصارم للأعطال (`Transient vs. Permanent / Terminal`):** اشتراط فرز الأعطال إلى مؤقتة قابلة لإعادة المحاولة ونهائية تستوجب العزل أو التدخل يتطابق مباشرة مع إرشادات **معالجة الأعطال العابرة في `Azure Architecture Center`** وتصنيف رموز الأخطاء في **`Google AIP-194`**.
2. **إعادة المحاولة بالتدرج الزمني والحد الأقصى (`Exponential Backoff + Jitter + Retry Budget`):** جدولة إعادة المحاولة بتدرج زمني محكوم وبحد أقصى للمحاولات يتوافق مع توصيات **Amazon Builders' Library** (منع ظاهرة التدافع `Thundering Herd` وتضخم الحمل) ومفهوم **ميزانية إعادة المحاولة (`Retry Budget`)** في **Google SRE Book**.
3. **العزل الموثق للأحداث المتعثرة (`DLQ / Invalid Message Channel`):** عزل الأحداث المتعثرة نهائياً مع حفظ سبب العزل وسجل المحاولات الكامل، وحظر حذف الأحداث الفاشلة بصمت، يطابق أنماط **`Dead Letter Channel`** و**`Invalid Message Channel`** في *Enterprise Integration Patterns (EIP)*.
4. **إعادة التشغيل المحكومة ومنع تكرار الأثر المالي (`Controlled Replay & Idempotency Verification`):** إلزامية التحقق من حالة المحرك أولاً قبل إعادة التشغيل المصرح بها، وحظر إعادة إرسال رفض محاسبي نهائي آلياً دون معالجة سببه، يستند إلى نمط **`Idempotent Receiver` (EIP)** و**`Making Retries Safe with Idempotent APIs` (AWS)** ومواصفات **`Idempotency-Key` (Stripe)**.
5. **ضمان تسليم الإشعارات الصادرة (`Transactional Outbox`):** استخدام سجل الرسائل الصادرة (`Outbox`) لضمان تسليم الإشعارات الصادرة للأنظمة الطالبة بشكل موثوق يحل مشكلة **الكتابة المزدوجة (`Dual-Write Problem`)** وفق نمط **`Transactional Outbox`** عند كريس ريتشاردسون (*Microservices.io*).

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.9 و §3) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| تصنيف الأعطال إلى مؤقتة قابلة لإعادة المحاولة ونهائية تتطلب عزلاً أو تدخلاً | Transient Fault Classification & Retryable vs. Non-Retryable Codes | Azure Architecture Center / Google AIP-194 |
| جدولة إعادة المحاولة بتدرج زمني محكوم وبحد أقصى للمحاولات | Exponential Backoff with Full Jitter, Max Attempts & Retry Budgets | Amazon Builders' Library / Google SRE Book |
| عزل الأحداث المتعثرة نهائياً مع حفظ سبب العزل وسجل المحاولات الكامل | Dead Letter Channel (DLQ) & Invalid Message Channel | Enterprise Integration Patterns (EIP) / Azure Architecture Center |
| تنفيذ إعادة التشغيل المصرح بها مع منع تكرار الأثر المالي عبر التحقق من حالة المحرك أولاً | Idempotent Receiver, Request Tokens & Check-Before-Replay | AWS Builders' Library / Stripe Idempotent Requests / EIP |
| ضمان تسليم الإشعارات الصادرة للأنظمة الطالبة بشكل موثوق (`Outbox`) | Transactional Outbox Pattern (Polling Publisher / Log Tailing) | Microservices.io (Chris Richardson) |
| حظر تعديل القيود المرحّلة داخل المحرك أو حذف الأحداث الفاشلة بصمت | Immutability of Posted Ledger Entries & Zero Silent Drops | Accounting Ledger Invariants / EIP DLQ |

---

## 2. التأصيل المعماري والحدود السياقية (`Architectural Boundaries`)

يشكّل مكون **الاعتمادية والاسترداد (`Reliability & Recovery`)** شبكة الأمان التشغيلية لطبقة التكامل المحاسبي، ويعمل جنباً إلى جنب مع **تنسيق دورة الحياة (§2.7)** و**بوابة المحرك (§2.8)** و**المطابقة والأمن والتحكم الإداري (§2.10)**:

- **الفرق الجوهري عن بوابة المحرك (`Engine Gateway — §2.8`):** تنفذ بوابة المحرك النداء الفعلي للمحرك وتطبّع رده وتوفر آلية لاسترجاع حالة الإرسال عند انقطاع النتيجة؛ لكنها **لا تملك** منطق جدولة إعادة المحاولة أو سياسات العزل (`DLQ`) أو إعادة التشغيل (`Replay`). بل تسلم النتيجة المصنفة إلى مكون التنسيق/الاعتمادية ليتخذ القرار المحكوم.
- **الفرق الجوهري عن المحرك المحاسبي:** إذا ترحّل قيد في المحرك المحاسبي ثم وقع خطأ بعد الترحيل أو اكتُشف خطأ في البيانات، **لا يجوز** لمكون الاعتمادية تعديل القيد المرحّل داخل المحرك؛ بل يتوقف أو يرفع حالة للمطابقة والتحكم الإداري لإصدار قيد عكسي أو تسوية عبر المسار المحاسبي النظامي.
- **الفرق الجوهري عن مكون الاستيعاب (`Ingestion — §2.2`):** يضمن الاستيعاب عدم ضياع الرسالة لحظة دخولها ومنع تكرار الاستلام الأولي، بينما يضمن مكون الاعتمادية والاسترداد عدم ضياع المعالجة اللاحقة، وعزل ما يتعذر تسليمه، وضمان وصول الإشعارات الصادرة للأنظمة الطالبة.

---

## 3. تصنيف الأعطال: المؤقتة مقابل النهائية (`Fault Classification`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الأولى: *«1. تصنيف الأعطال إلى مؤقتة قابلة لإعادة المحاولة ونهائية تتطلب عزلاً أو تدخلاً.»* وفي الحدود: *«خارج النطاق: إعادة إرسال رفض محاسبي نهائي آلياً دون معالجة سببه.»*

### 3.1 الفروق المعيارية في تصنيف الأعطال (`Azure Architecture Center` & `Google AIP-194`)

يفرّق كل من **Microsoft Azure Architecture Center** ومعيار **Google AIP-194** بين فئتين رئيسيتين من الإخفاقات:

1. **الأعطال العابرة/المؤقتة (`Transient / Retryable Faults`):**
   - أخطاء ناتجة عن ظروف تشغيلية مؤقتة يُتوقع زوالها خلال ثوانٍ أو دقائق دون تغيير في الحمولة.
   - أمثلتها في المواصفة والمصادر الرسمية: انقطاع الشبكة اللحظي، رمز `UNAVAILABLE` (`HTTP 503`)، انتهاء مهلة الاتصال (`Timeout` — مع إلزامية التحقق من الحالة قبل إعادة الإرسال)، أو تجاوز معدل الطلبات المؤقت (`HTTP 429` مع احترام ترويسة `Retry-After`).
2. **الأعطال النهائية/الدائمة (`Permanent / Non-Retryable Faults`):**
   - أخطاء لن تنجح مهما تكررت إعادة المحاولة بنفس البيانات أو بنفس الإعدادات؛ بل إن إعادة إرسالها آلياً تستهلك الموارد وتغرق المحرك.
   - تشمل وفق **Google AIP-194** وطبيعة التكامل المحاسبي:
     - **أخطاء العقد والبنية (`INVALID_ARGUMENT` / `HTTP 400` / `422`):** فشل التحقق الهيكلي أو المنطقي للحدث الموحد.
     - **أخطاء الهوية والتفويض (`PERMISSION_DENIED` / `HTTP 403` / `UNMAPPED_ENTITY`):** مصدر غير مخوّل للشركة/الدفتر أو معرف صنف/فرع غير مربوط.
     - **الرفض المحاسبي النهائي (`Domain / Accounting Rejection`):** مثل الترحيل في فترة مالية مقفلة، أو عدم توازن القيد، أو حساب موقوف. هذه الحالة محظور إعادة إرسالها آلياً في المواصفة (§2.9)، وتُعزل فوراً لتدخل المشغّل أو معالجة السبب الجذري أولاً.

### 3.2 جدول التصنيف العملي لطبقة `accountant_integration`

| فئة العطل | أمثلة تقنية ومحاسبية | القرار القياسي |
| --- | --- | --- |
| **مؤقت آمن لإعادة المحاولة** | `503 Service Unavailable`، انقطاع اتصال قبل الإرسال، قفل قاعدة بيانات مؤقت | جدولة Retry مع Backoff + Jitter ضمن السقف المسموح |
| **مؤقت غامض النتيجة** | `504 Gateway Timeout` أو انقطاع الشبكة بعد إرسال طلب الترحيل للمحرك | **استعلام الحالة أولاً (`Query State`)** عبر بوابة المحرك قبل أي إعادة إرسال |
| **نهائي تعاقدي/ربطي** | `UNMAPPED_ENTITY`، فشل مخطط JSON، تضارب عملة | عزل فوري في مسار العزل (`Invalid / DLQ`) دون استنزاف محاولات Retry |
| **نهائي محاسبي (رفض من المحرك)** | فترة محاسبية مغلقة، حساب غير نشط، قيد مكرر بمحتوى مختلف | عزل فوري وحظر إعادة الإرسال الآلي حتى تصحيح السبب وإصدار إذن Replay |

---

## 4. سياسات إعادة المحاولة ومنع الانهيار المتسلسل (`Retry, Backoff, Jitter & Circuit Breaker`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الثانية: *«2. جدولة إعادة المحاولة بتدرج زمني محكوم وبحد أقصى للمحاولات.»*

### 4.1 التدرج الزمني العشوائي (`Exponential Backoff with Full Jitter`) — Amazon Builders' Library

في ورقة مارك بروكر الرسمية في **Amazon Builders' Library** بعنوان *Timeouts, retries, and backoff with jitter*:

- **خطر الفواصل الثابتة أو التدرج غير العشوائي:** إذا تعطل المحرك المحاسبي لحظياً وأعادت جميع الخيوط المحاولة بعد 2 ثانية ثم 4 ثوانٍ بالضبط، فإنها تتزامن معاً في موجات ضرب متكررة (**`Thundering Herd` / `Retry Ripples`**) تمنع المحرك من التعافي.
- **الحل القياسي (`Full Jitter`):** يوصي AWS بحساب زمن الانتظار عشوائياً بين الصفر والسقف الأسي للمحاولة $n$:
  $$t_{\text{sleep}}(n) = \text{random}\!\left(0,\; \min\!\left(t_{\max},\; t_{\text{base}} \cdot 2^{n}\right)\right)$$
  حيث $t_{\text{base}}$ هو التأخير الأساسي، و$t_{\max}$ هو سقف الانتظار، و$n \le N_{\max}$ هو رقم المحاولة ضمن الحد الأقصى المعتمد.

### 4.2 ميزانية إعادة المحاولة وتجنب تضخم الطبقات (`Retry Budgets & Amplification`) — Google SRE Book

يحذر فصل **Addressing Cascading Failures** في كتاب **Google SRE** من خطأين قاتلين:

1. **تضخم إعادة المحاولة عبر الطبقات (`Multi-Layer Retry Amplification`):** إذا أعاد الموصل المحاولة 3 مرات، وأعاد المنسق المحاولة 3 مرات، وأعادت بوابة المحرك المحاولة 3 مرات، فإن فشلاً واحداً يتحول إلى $3 \times 3 \times 3 = 27$ طلباً على المحرك! لذلك تركز المواصفة المحلية (§3) جميع سياسات إعادة المحاولة في مكون الاعتمادية والاسترداد وحده وتمنعها داخل بوابة المحرك.
2. **ميزانيات إعادة المحاولة (`Retry Budgets`):** بالإضافة إلى الحد الأقصى لكل حدث ($N_{\max}$)، يوصي Google SRE بوضع **سقف نسبي إجمالي لإعادة المحاولات** (مثلاً ألا تتجاوز طلبات إعادة المحاولة 10% من إجمالي الحركة الصادرة نحو المحرك)؛ وعند تجاوزه تتوقف إعادة المحاولات مؤقتاً ويُفعّل **قاطع الدائرة (`Circuit Breaker`)** وفق نمط **Azure Architecture Center** لحماية المحرك المتعثر من الانهيار الكامل.

---

## 5. العزل ومنع الحذف الصامت (`Dead Letter Queue & Invalid Message Channel`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الثالثة والحدود:

- *«3. عزل الأحداث المتعثرة نهائياً مع حفظ سبب العزل وسجل المحاولات الكامل.»*
- *«خارج النطاق: حذف الأحداث الفاشلة بصمت.»*

### 5.1 التمييز بين `Dead Letter Channel` و`Invalid Message Channel` (EIP)

يميز مرجع *Enterprise Integration Patterns (EIP)* بين آليتي عزل متكاملتين:

1. **قناة الرسائل الميتة (`Dead Letter Channel / DLQ`):** تستقبل الأحداث التي فشلت لأسباب تشغيلية أو بنيوية مستمرة بعد استنفاد الحد الأقصى لمحاولات التسليم (`MaxDeliveryCountExceeded`).
2. **قناة الرسائل غير الصالحة (`Invalid Message Channel`):** تستقبل "الرسائل السامة" (**`Poison Messages`**) التي تحتوي على خلل تعاقدي أو رفض محاسبي نهائي منذ المحاولة الأولى، بحيث تُعزل فوراً دون إضاعة دورة إعادة المحاولة أو سد طابور المعالجة الرئيسي (**`Head-of-Line Blocking`**).

### 5.2 البيانات الإلزامية في سجل العزل (`DLQ Record Anatomy`)

استناداً إلى إرشادات **Azure Service Bus DLQ** و**EIP** ومتطلبات التدقيق المالي، يجب أن يحفظ كل سجل معزول في طبقة التكامل:

- مرجع الحدث الأصلي (`event_id`, `correlation_id`, `tenant_id`, `company_id`, `idempotency_key`) دون تعديل الحمولة الأصلية.
- تصنيف العطل ورمزه الدقيق (`failure_category`: `TRANSIENT_EXHAUSTED` | `CONTRACT_INVALID` | `MAPPING_MISSING` | `ACCOUNTING_REJECTED`).
- سبب العزل التفصيلي (`dead_letter_reason` & `dead_letter_description`).
- **سجل المحاولات الكامل (`attempt_history`)**: الطابع الزمني لكل محاولة، الخطوة التي توقفت عندها، ورمز الرد المستلم.
- حالة العزل (`QUARANTINED`, `UNDER_INVESTIGATION`, `REPLAY_AUTHORIZED`, `RESOLVED_MANUALLY`) مع حظر الحذف الفيزيائي نهائياً.

---

## 6. إعادة التشغيل المحكومة ومنع تكرار الأثر المالي (`Controlled Replay & Idempotency`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الرابعة والحدود:

- *«4. تنفيذ إعادة التشغيل المصرح بها مع منع تكرار الأثر المالي عبر التحقق من حالة المحرك أولاً.»*
- *«داخل النطاق: إدارة مفاتيح منع التكرار.»*

### 6.1 مفاتيح منع التكرار (`Idempotency Keys`) — AWS Builders' Library & Stripe Docs

في كل من ورقة **AWS Builders' Library** (*Making retries safe with idempotent APIs*) وتوثيق **Stripe API** (*Idempotent Requests*):

1. **مفتاح منع التكرار الحتمي:** يُربط كل أثر مالي منطقي بمفتاح فريد غير متغير عبر المحاولات (`idempotency_key` مشتق حتمياً من `(tenant_id, company_id, source_system, source_event_id, action_type)`).
2. **منع إساءة استخدام المفتاح (`Parameter Fingerprint Check`):** يشدد توثيق Stripe على مقارنة بصمة المعاملات عند إعادة استخدام نفس `Idempotency-Key`؛ فإذا تغيرت الحمولة المالية (مثل المبلغ أو الحساب) مع بقاء نفس المفتاح، يجب رفض الطلب فوراً كخطأ تعارض (`IDEMPOTENCY_PAYLOAD_MISMATCH`) بدلاً من تمرير تعديل مقنّع.
3. **إخفاقات ما قبل التنفيذ مقابل ما بعد التنفيذ:** إذا فشل الطلب قبل بدء التنفيذ المحاسبي (مثل رفض التحقق الهيكلي)، لا يُقفل المفتاح كعملية منفذة؛ أما بمجرد بدء الترحيل في المحرك فيجب حفظ النتيجة وربطها بالمفتاح.

### 6.2 بروتوكول التحقق من حالة المحرك قبل إعادة التشغيل (`Check-Before-Replay`)

عندما يصدر مشغّل مخوّل (§2.10) أمراً بإعادة تشغيل (`Replay`) حدث معزول أو متوقف بسبب انقطاع نتيجة (`Timeout`):

1. **التحقق من التصريح والتدقيق:** التأكد من صلاحية المشغّل وإثبات سبب إعادة التشغيل في سجل التدقيق (فصل صلاحية العرض عن صلاحية إعادة التشغيل).
2. **التحقق من حالة المحرك أولاً (`Engine State Probe`):** استدعاء وظيفة الاسترجاع في **بوابة المحرك (§2.8)** للاستعلام عن `idempotency_key` أو `external_reference` داخل المحرك المحاسبي:
   - إذا أكد المحرك أن القيد **قد ترحّل فعلاً** (`POSTED`): يُمنع إعادة الإرسال منعاً باتاً، ويُحدّث مسار الحدث في التكامل إلى مكتمل/مرحّل مع توثيق معرف القيد العائد من المحرك.
   - إذا أكد المحرك **عدم وجود القيد** (`NOT_FOUND`) أو إمكانية الاستئناف الآمن: يُسمح بإعادة التشغيل المحكومة باستخدام نفس مفتاح منع التكرار (أو نسخة خريطة مصححة إذا كان العطل ربطياً ومصرحاً به).
   - إذا كان القيد مرحّلاً بأثر خاطئ: يُحظر التعديل أو الحذف، ويُوجّه الأمر لمسار المطابقة/التسوية المحاسبية لإصدار قيد عكسي نظامي.

---

## 7. سجل الرسائل الصادرة الموثوق (`Transactional Outbox Pattern`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الخامسة والنطاق:

- *«5. ضمان تسليم الإشعارات الصادرة للأنظمة الطالبة بشكل موثوق.»*
- *«داخل النطاق: سجل الرسائل الصادرة (`Outbox`).»*

### 7.1 مشكلة الكتابة المزدوجة (`The Dual-Write Problem`) — Microservices.io

عندما ينتهي مكون الاعتمادية أو التنسيق من تحديث حالة الحدث في قاعدة بيانات التكامل (مثلاً: تحول الحدث إلى `POSTED` أو `QUARANTINED`) ويريد إرسال إشعار صادر (`Webhook` / حدث حالة) إلى النظام القطاعي الطالب:

- **الخطر:** إذا حُفظت الحالة في قاعدة البيانات ثم تعطل التطبيق قبل إرسال الإشعار عبر الشبكة، يفقد النظام الطالب النتيجة للأبد. وإذا أُرسل الإشعار قبل حفظ قاعدة البيانات ثم فشل الحفظ، يتلقى النظام الطالب إشعاراً كاذباً. كما أن المعاملات الموزعة (`2PC`) بين قاعدة البيانات ووسطاء الرسائل أو webhooks غير عملية ومكلفة.

### 7.2 الحل القياسي: جدول الصادر المعاملاتي (`Transactional Outbox`)

يحدد **Chris Richardson (*Microservices.io*)** آلية التنفيذ القياسية على خطوتين:

1. **الكتابة الذرية (`Atomic Local Transaction`):** ضمن نفس معاملة قاعدة البيانات المحلية التي تُحدّث حالة الحدث الموحد، يُدرج سجل الإشعار في جدول `outbox_messages` (حاوياً `outbox_id`, `aggregate_id`, `destination`, `payload`, `idempotency_key`, `status = PENDING`). وبذلك إما أن ينجحا معاً أو يتراجعا معاً.
2. **الناشر غير المتزامن (`Outbox Relay`):** يقوم عامل منفصل بنشر الرسائل المعلقة نحو الأنظمة الطالبة بأحد أسلوبين قياسيين:
   - **تتبّع سجل المعاملات (`Transaction Log Tailing / CDC`):** قراءة سجل تغييرات قاعدة البيانات (مثل PostgreSQL WAL) لتقليل الضغط على الجداول التشغيلية.
   - **الناشر المستعلم (`Polling Publisher`):** استعلام دوري منظم على جدول `outbox_messages` مع قفل التنافس (`SKIP LOCKED`) وإعادة المحاولة بالتدرج الزمني.
3. **ضمان التسليم مرة واحدة على الأقل (`At-Least-Once Delivery`):** نظراً لإمكانية تعطل الناشر بعد إرسال Webhook وقبل تحديث صف `outbox_messages` إلى `SENT`، يجب أن تتضمن الإشعارات الصادرة معرفاً فريداً (`event_id` / `delivery_id`) وتوقيعاً موثوقاً لكي يتمكن النظام المستقبل من تطبيق مبدأ `Idempotent Receiver`.

---

## 8. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) والمصادر الرسمية، يُحظر على مكون الاعتمادية والاسترداد الوقوع في الأخطاء الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | الممارسة الصحيحة البديلة |
| --- | --- | --- |
| **إعادة إرسال الرفض المحاسبي النهائي آلياً** | يستنزف الموارد ويفشل حتمياً ما لم يُعالج السبب الجذري (`AIP-194` / §2.9) | عزل فوري في `Invalid / DLQ` وتوثيق سبب الرفض للتدخل المصرح به |
| **إعادة المحاولة بعد `Timeout` دون فحص حالة المحرك** | خطر ترحيل القيد مرتين وتكرار الأثر المالي (`AWS Builders' Library`) | استعلام حالة المحرك عبر `Engine Gateway` أولاً بمفتاح منع التكرار |
| **إعادة المحاولة بفواصل ثابتة أو عبر طبقات متعددة** | يسبب تدافع الطلبات (`Thundering Herd`) وتضخم الحمل (`Google SRE`) | حصر Retry في مكون الاعتمادية باستخدام `Full Jitter` و`Retry Budget` |
| **حذف الأحداث الفاشلة بصمت أو تفريغ `DLQ` دون تدقيق** | يفقد أثر التدقيق المالي ويخلق فجوات صامتة في المطابقة (§2.10) | حفظ دائم مع سبب العزل وسجل المحاولات وتحديث الحالة عند التسوية فقط |
| **إرسال الإشعارات الصادرة خارج معاملة حفظ الحالة (`Dual-Write`)** | يؤدي إلى فقدان الإشعارات أو إرسال إشعارات مضللة (`Microservices.io`) | استخدام جدول `Transactional Outbox` مع ناشر موثوق |
| **تعديل القيود المرحّلة داخل المحرك المحاسبي** | يكسر ثبات السجل المحاسبي (`Ledger Immutability`) ويتجاوز حدود التكامل | إيقاف التعديل وإحالة الفرق للمطابقة وإصدار قيود عكسية عبر المحرك |

---

## 9. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **مصفوفة تصنيف أعطال صريحة (`Fault Taxonomy`):** تعريف جدول مركزي يربط كل رمز خطأ وارد من التطبيع أو الهوية أو بوابة المحرك بتصنيفه (`TRANSIENT`, `AMBIGUOUS_TIMEOUT`, `CONTRACT_OR_MAPPING_FINAL`, `ACCOUNTING_FINAL`) وسياسة التعامل معه.
2. **محرك إعادة محاولة محكوم (`Bounded Backoff + Jitter + Circuit Breaker`):** تطبيق `Full Jitter` مع سقف محاولات لكل حدث (`max_attempts`) وميزانية إعادة محاولة (`retry_budget`) وقاطع دائرة لكل وجهة محرك.
3. **طابور عزل غني بالبيانات (`Auditable DLQ`):** تخزين الحمولة الأصلية، ومرجع التتبع، وسبب العزل المصنف، وسجل كل محاولة، ومنع الحذف الفيزيائي.
4. **بوابة إعادة تشغيل مشروطة بالفحص (`Check-Before-Replay Gate`):** إلزام مسار `Replay` بالتحقق من صلاحية المشغّل أولاً، ثم فحص حالة القيد في المحرك عبر `Engine Gateway` قبل السماح بأي إعادة إرسال.
5. **تطبيق `Transactional Outbox` للإشعارات الصادرة:** كتابة إشعارات الحالة والـ Webhooks في جدول `outbox_messages` ضمن نفس معاملة تحديث حالة الحدث، ونشرها عبر عامل موثوق يدعم `SKIP LOCKED` أو `CDC` مع تضمين مفتاح منع التكرار في الترويسة.

---

## 10. المصادر الرسمية والموثوقة

1. **Microsoft Learn — Azure Architecture Center:**
   - Transient Fault Handling: <https://learn.microsoft.com/en-us/azure/architecture/best-practices/transient-faults>
   - Retry Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/retry>
   - Circuit Breaker Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/circuit-breaker>
2. **Amazon Web Services — The Amazon Builders' Library:**
   - Marc Brooker, *Timeouts, retries, and backoff with jitter*: <https://aws.amazon.com/builders-library/timeouts-retries-and-backoff-with-jitter/>
   - Malcolm Featonby, *Making retries safe with idempotent APIs*: <https://aws.amazon.com/builders-library/making-retries-safe-with-idempotent-apis/>
3. **Google — Site Reliability Engineering (SRE) & API Improvement Proposals (AIP):**
   - *Site Reliability Engineering* — Chapter: *Addressing Cascading Failures* (Retry Budgets & Avoiding Amplification): <https://sre.google/sre-book/addressing-cascading-failures/>
   - *AIP-194: Automatic Retry Configuration*: <https://google.aip.dev/194>
4. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Dead Letter Channel: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/DeadLetterChannel.html>
   - Invalid Message Channel: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/InvalidMessageChannel.html>
   - Idempotent Receiver: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/IdempotentReceiver.html>
5. **Microservices.io (Chris Richardson):**
   - Pattern: Transactional Outbox: <https://microservices.io/patterns/data/transactional-outbox.html>
   - Pattern: Polling Publisher: <https://microservices.io/patterns/data/polling-publisher.html>
   - Pattern: Transaction Log Tailing: <https://microservices.io/patterns/data/transaction-log-tailing.html>
6. **Stripe API Documentation:**
   - Idempotent Requests (`Idempotency-Key` lifecycle & parameter validation): <https://docs.stripe.com/api/idempotent_requests>
