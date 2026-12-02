# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون الاستيعاب (`Ingestion`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.2` والقسم `3`)
- **المكون المستهدف:** مكون الاستيعاب (`Ingestion`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الأربع لمكون الاستيعاب بالاعتماد على المواصفات القياسية والمصادر الهندسية الرسمية الموثوقة (Enterprise Integration Patterns، Microservices.io، Microsoft Azure Architecture Center، AWS Builders' Library، IETF RFC 9110 & `Idempotency-Key` Draft، W3C Trace Context، Apache Kafka Documentation).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون الاستيعاب (`Ingestion`) في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L42-L54) وبين المعايير والمصادر الرسمية المعتمدة في هندسة الأنظمة الموزعة والتكامل المؤسسي أن **المواصفة المحلية دقيقة ومتوافقة بالكامل مع الممارسات القياسية**، ولا سيما في المرتكزات الآتية:

1. **الفصل الصارم بين لحظة الاستلام ولحظة المعالجة المحاسبية:** اعتبار الاستيعاب بوابة دخول دائمة تضمن عدم فقدان أي حدث وارد قبل معالجته، مع حظر التطبيع أو التحقق المحاسبي أو إعلان نجاح الترحيل، يتطابق مع أنماط **التسليم المضمون (`Guaranteed Delivery`)** في *EIP* و**الطلب والرد غير المتزامن (`Asynchronous Request-Reply`)** وموازنة الأحمال عبر الطوابير (`Queue-Based Load Leveling`) في *Azure Architecture Center*.
2. **الحفظ الدائم قبل الإقرار (`Durability Before Ack`):** اشتراط إصدار إقرار الاستلام للمصدر **بعد الحفظ الدائم فقط (وليس بعد الترحيل)** يتوافق مع دلالات الحالة **`202 Accepted`** في معيار **IETF RFC 9110** ومع قواعد التثبيت الدائم قبل الإقرار في **Apache Kafka** و**Transactional Inbox**.
3. **منع التكرار الذري عند نقطة الدخول:** فحص مفتاح عدم التكرار ومنع إنشاء سجل منطقي مكرر يطابق نمط **المستقبل المتماثل (`Idempotent Receiver`)** في *EIP* و**Idempotent Consumer** في *Microservices.io*، وتوصيات **AWS Builders' Library**، ومسودة **IETF `Idempotency-Key`**.

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.2 و §3) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| فصل لحظة الاستلام عن المعالجة المحاسبية | Asynchronous Request-Reply / Queue-Based Load Leveling | Microsoft Azure Architecture Center |
| تثبيت الحمولة الأصلية وسياق الاستقبال بشكل دائم (Inbox) | Guaranteed Delivery / Transactional Inbox / Claim-Check | EIP / Microservices.io / Azure Architecture Center |
| التحقق الأولي من الهوية وفحص مفتاح عدم التكرار | Idempotent Receiver / Idempotent Consumer / `Idempotency-Key` | EIP / Microservices.io / AWS Builders' Library / IETF Draft |
| إسناد معرف تتبع داخلي ومعرف ارتباط للعملية | Correlation Identifier / W3C Trace Context (`traceparent`) | EIP / W3C Trace Context Specification |
| إقرار الاستلام بعد الحفظ الدائم فقط (دون إعلان الترحيل) | `202 Accepted` (Noncommittal Acceptance) / Durability-Before-Ack | IETF RFC 9110 (§15.3.3) / Apache Kafka Documentation |

---

## 2. التأصيل المعماري والحدود السياقية (`Architectural Boundaries`)

### 2.1 نمط التسليم المضمون (`Guaranteed Delivery`) — Enterprise Integration Patterns

في مرجع *Enterprise Integration Patterns (EIP)* لغريغور هوبه وبوبي وولف، يعالج نمط **التسليم المضمون (`Guaranteed Delivery`)** مشكلة فقدان الرسائل عند تعطل الشبكة أو توقف العقد الوسيطة:

- **الآلية:** تعتمد البوابة على مخزن محلي دائم (`Persistent Data Store` على القرص) بحيث **لا تكتمل عملية الاستقبال** ولا يُبلَّغ المرسل بنجاح الاستلام إلا بعد تثبيت الرسالة في المخزن الدائم.
- **الدلالة الحدودية في `accountant_integration`:** بمجرد عبور الرسالة من مكون الموصلات (`Source Connectors`) إلى مكون الاستيعاب (`Ingestion`) وتثبيتها في سجل الاستقبال الدائم (`Inbox`)، يصبح الحدث محمياً من الفقدان حتى لو تعطل مكون التطبيع أو المحرك المحاسبي لاحقاً.

### 2.2 نمط الطلب والرد غير المتزامن وموازنة الأحمال (`Asynchronous Request-Reply` & `Queue-Based Load Leveling`) — Azure Architecture Center

يوضح *Microsoft Azure Architecture Center* أن ربط نقطة الاستقبال الأمامية بزمن تنفيذ المعالجة الخلفية الثقيلة يؤدي إلى مهلات انتظار (`Timeouts`) وانهيار متسلسل عند ذروة الأحمال:

- **فصل زمن الاستقبال عن زمن المعالجة:** يقبل مكون الاستيعاب الحدث بسرعة في سجل دائم، ويُنهي تفاعل المصدر بإقرار استلام صريح، ثم تُسحب الأحداث لاحقاً لمعالجتها عبر مكون تنسيق دورة الحياة (`Lifecycle Orchestration`) بالسرعة التي تتحملها المنصة والمحرك.
- **موازنة الأحمال (`Load Leveling`):** يعمل سجل الاستيعاب كحاجز امتصاص (`Buffer`) ضد طفرات الطلبات القادمة من الأنظمة القطاعية (مثل إغلاق نقاط البيع في نهاية اليوم أو دفعات الفواتير)، دون إغراق مكونات التطبيع أو المحرك المحاسبي.

### 2.3 موقع المكون في العمارة السداسية (`Hexagonal Architecture`)

بالمقارنة مع مكون الموصلات الذي يمثل المحول القائد (`Driving Adapter`) على الحافة الخارجية، يمثل مكون الاستيعاب **أول حدود السياق الداخلي** التي توفر منفذ الدخول (`Inbound Ingestion Port`):

- لا يعرف مكون الاستيعاب تفاصيل بروتوكول المصدر (Webhook أم Polling أم Batch)، بل يستقبل غلاف الاستقبال الأولي الخام الموحد من الموصل.
- في المقابل، لا يتجاوز مكون الاستيعاب حدوده إلى التطبيع القطاعي أو التحقق المحاسبي أو توجيه الدفاتر؛ لأن إدخال هذه القواعد في بوابة الدخول يجعل أي خطأ دلالي أو محاسبي سبباً في رفض الحدث وفقدانه بدلاً من حفظه وتشخيصه ومعالجته لاحقاً.

---

## 3. تثبيت الحمولة الأصلية وسياق الاستقبال بشكل دائم (`Durable Inbox & Claim-Check`)

تنص الوظيفة الأولى في المواصفة على: *«تثبيت الحمولة الأصلية وسياق الاستقبال بشكل دائم قبل أي معالجة لاحقة»*.

### 3.1 نمط صندوق الوارد المعاملاتي (`Transactional Inbox` / `Idempotent Consumer`) — Microservices.io

توضح وثائق *Microservices.io* (كريس ريتشاردسون) ومعالجات الرسائل المؤسسية مثل *NServiceBus* أن الاعتماد على الذاكرة المؤقتة أو النشر المباشر لوسيط رسائل دون حفظ معاملاتي يعرّض النظام لمشكلة **الكتابة المزدوجة (`Dual-Write Dilemma`)**:

- **التثبيت الذري (`Atomic Persistence`):** يجب حفظ الحمولة الأصلية وسياق الاستقبال (المصدر، نوع الحدث الخارجي، وقت الاستلام، حالة التحقق الأمني، ومعرف القناة) مع سجل مفتاح عدم التكرار في معاملة قاعدة بيانات ذرية واحدة (`ACID Transaction`)، بحيث لا يُسجل المفتاح دون الحمولة ولا تُحفظ الحمولة دون تسجيل مفتاحها.
- **عدم قابلية الحمولة الأصلية للتعديل (`Immutable Raw Payload`):** يؤكد مبدأ التدقيق المالي وسجل الأحداث (`Append-Only Event Log`) أن الحمولة الخام المثبتة في `Inbox` تظل مرجعاً أصيلاً غير قابل للتعديل أو الحذف، وتعتمد عليها مكونات التطبيع والمطابقة وإعادة التشغيل (`Replay`) لاحقاً.

### 3.2 نمط تذكرة المطالبة (`Claim-Check Pattern`) للحمولات الضخمة — Azure Architecture Center

عندما ترد أحداث أو دفعات ذات أحجام كبيرة قد تتجاوز حدود صفوف الرسائل أو تُبطئ فهارس سجل الاستقبال:

- يوصي *Azure Architecture Center* في نمط **`Claim-Check`** بفصل الحمولة الثقيلة وحفظها في مخزن دائم مخصص (مثل مخزن كائنات موثوق)، مع تمرير مرجع خفيف (`Claim-Check Token / Payload URI + Digest`) داخل سجل التنسيق.
- **الأثر في `accountant_integration`:** يحافظ هذا النمط على تثبيت الحمولة الأصلية كاملة قبل أي معالجة، مع إبقاء مسار التنسيق خفيفاً وسريعاً دون تسريب بيانات حساسة إلى طوابير التوجيه الوسيطة.

---

## 4. فحص مفتاح عدم التكرار ومنع التكرار عند نقطة الدخول (`Idempotency & Deduplication`)

تنص الوظيفة الثانية في المواصفة على: *«فحص مفتاح عدم التكرار عند نقطة الدخول ومنع إنشاء سجل منطقي مكرر»*.

### 4.1 نمط المستقبل المتماثل (`Idempotent Receiver`) — Enterprise Integration Patterns

في الأنظمة الموزعة، توفر قنوات النقل والاستقبال ضمان **التسليم مرة واحدة على الأقل (`At-Least-Once Delivery`)**؛ مما يعني أن إعادة الإرسال من المصدر أو الموصل أمر طبيعي عند انقطاع الشبكة أو انتهاء المهلة.

- يعرّف *EIP* المستقبل المتماثل بأنه المكون الذي يضمن أن استقبال الرسالة نفسها عدة مرات لا يُحدث أثراً منطقياً يتجاوز استقبالها مرة واحدة:
  $$f(x) = f(f(x))$$
- **الآلية:** يفحص مكون الاستيعاب معرف الرسالة الفريد أو مفتاح عدم التكرار في مخزن دائم **قبل** إنشاء أي سجل منطقي جديد للمعالجة.

### 4.2 مسودة معيار `Idempotency-Key` في IETF (`draft-ietf-httpapi-idempotency-key-header`)

تضع مجموعة عمل `httpapi` في منظمة **IETF** مواصفة قياسية لترويسة `Idempotency-Key` في العمليات غير المتماثلة بطبيعتها (مثل `POST`):

- **تكرار الطلب المتطابق (`Duplicate Retry`):** إذا أعاد المصدر أو الموصل إرسال حدث يحمل مفتاح عدم التكرار نفسه مع الحمولة نفسها، يتعرف مكون الاستيعاب على المفتاح المسجل مسبقاً، ويمنع إنشاء سجل منطقي جديد، ويعيد نتيجة الاستلام الأصلية المحفوظة.
- **نطاق المفتاح (`Scoping`):** يجب أن يكون مفتاح عدم التكرار مقيداً بسياق المصدر/المستأجر (`Tenant / Source + Idempotency Key`)؛ حتى لا يتصادم مفتاح من نظام قطاعي مع مفتاح مطابق من نظام آخر.

### 4.3 متطلبات التنفيذ الآمن (`Making retries safe with idempotent APIs`) — AWS Builders' Library

يؤكد المهندس الرئيسي في AWS *مالكوم فيتونبي* في مكتبة *AWS Builders' Library* على ثلاث قواعد حرجة في بوابات الاستيعاب المتماثلة:

1. **الذرية عند الإنشاء (`Atomic Check-and-Insert`):** لا يجوز الفصل بين «فحص وجود المفتاح» و«إدراج السجل» في معاملتين منفصلتين، لأن الطلبات المتزامنة (`Concurrent Retries`) ستمر كلاهما من الفحص وتُنشئ سجلين مكررين (`Race Condition`). الحل القياسي هو قيد تفرد (`Unique Constraint`) في قاعدة البيانات على `(source_scope, idempotency_key)`.
2. **التحقق من تطابق الحمولة (`Payload Equivalence / Fingerprint`):** إذا أُعيد استخدام مفتاح عدم التكرار نفسه مع حمولة مختلفة (`Payload Hash Mismatch`)، فهذا ليس إعادة محاولة مشروعة بل خطأ في العميل أو تلاعب، ويجب رفضه بصراحة (`Conflict`) دون مسح السجل الأصلي.
3. **تبسيط منطق إعادة المحاولة للمصدر:** عندما تضمن بوابة الاستيعاب التماثل (`Idempotency`)، يستطيع الموصل أو النظام الخارجي إعادة إرسال أي حدث عند الأعطال المؤقتة بأمان تام دون الحاجة لاستعلامات استكشافية معقدة.

---

## 5. إسناد معرف التتبع الداخلي ومعرف الارتباط (`Tracing & Correlation`)

تنص الوظيفة الثالثة في المواصفة على: *«إسناد معرف تتبع داخلي ومعرف ارتباط للعملية»*.

### 5.1 نمط معرف الارتباط (`Correlation Identifier`) — Enterprise Integration Patterns

يحدد *EIP* نمط **معرف الارتباط (`Correlation Identifier`)** بوصفه الآلية القياسية لربط الرسالة الواردة بسلسلة المعالجة غير المتزامنة والردود اللاحقة:

- بما أن الاستيعاب يفصل لحظة الاستلام عن لحظة المعالجة المحاسبية، فإن إسناد **معرف ارتباط (`Correlation ID`)** و**معرف تتبع داخلي (`Internal Event / Trace ID`)** عند لحظة الدخول يتيح:
  1. ربط السجل الخام في `Inbox` بسجلات التطبيع والتحقق وبوابة المحرك وسجل التدقيق.
  2. تمكين النظام المصدر أو المشغّل من الاستعلام عن مصير الحدث أو استلام إشعار النتيجة (`Outbox`) لاحقاً بالاستناد إلى معرف الارتباط.

### 5.2 معيار سياق التتبع الموزع (`W3C Trace Context`)

يحدد معيار **W3C Trace Context** الترويسات القياسية لنشر سياق التتبع الموزع عبر حدود الخدمات:

- **`traceparent`:** يحمل معرف التتبع العام (`trace-id`) ومعرف الامتداد الأب (`parent-id`) ورايات التتبع (`trace-flags`).
- **`tracestate`:** يحمل بيانات وصفية إضافية خاصة بأنظمة المراقبة.
- **التطبيق في مكون الاستيعاب:** إذا ورد سياق تتبع صالح من الموصل، يحافظ مكون الاستيعاب على ارتباطه مع إسناد معرف تتبع داخلي للعملية؛ وإذا لم يرد، ينشئ مكون الاستيعاب جذر التتبع (`Root Trace / Correlation Context`) ويحفظه مع سجل الاستقبال لضمان قابلية الرصد من الطرف إلى الطرف (`End-to-End Observability`).

---

## 6. إقرار الاستلام بعد الحفظ الدائم فقط (`Durability-Before-Ack Semantics`)

تنص الوظيفة الرابعة في المواصفة على: *«إقرار استلام الحدث للمصدر بعد الحفظ الدائم فقط (وليس بعد الترحيل)»*.

### 6.1 دلالة الحالة `202 Accepted` في معيار `IETF RFC 9110` (القسم `15.3.3`)

ينص معيار **RFC 9110 (*HTTP Semantics*)** في القسم `15.3.3` صراحةً على أن رمز الحالة `202 (Accepted)` يعني:

- أن الطلب **قُبل للمعالجة، ولكن المعالجة لم تكتمل بعد**.
- أن الاستجابة **غير ملتزمة بالنتيجة النهائية (`Noncommittal`)**؛ فقد يُرفض الطلب أو يفشل لاحقاً عند تنفيذ المعالجة الخلفية.
- يُستحسن أن يتضمن الإقرار معرف الحالة أو رابط متابعة يتيح للمرسل تتبع حالة التنفيذ لاحقاً.

يتطابق هذا التعريف حرفياً مع منع المواصفة المحلية لمكون الاستيعاب من إعلان النجاح المحاسبي؛ فإقرار الاستلام يعني **«تم الحفظ الدائم في سجل الاستقبال بنجاح»** ولا يعني **«تم الترحيل المحاسبي»**.

### 6.2 مبدأ الحفظ الدائم قبل الإقرار في أنظمة التدفق (`Apache Kafka`)

توضح وثائق **Apache Kafka** الرسمية (في قسم *Message Delivery Semantics* وضمانات المتانة مثل `acks=all`) قاعدة أساسية في هندسة الاستيعاب:

- **الإقرار قبل الحفظ الدائم يسبب فقداناً صامتاً:** إذا أقرّ المستقبل بالاستلام وهو لا يزال في الذاكرة المؤقتة قبل الكتابة الدائمة (`Commit / Flush to Durable Storage`)، ثم تعطل النظام، فسيعتقد المصدر أن الحدث وصل بأمان ولن يعيد إرساله، بينما الحدث قد ضاع فعلياً.
- **القاعدة الإلزامية:** لا يخرج إقرار الاستلام من مكون الاستيعاب إلى الموصل/المصدر إلا بعد نجاح معاملة الحفظ الدائم في سجل `Inbox`؛ أما إذا تعذر الحفظ الدائم (عطل تخزين أو تشبع)، فيجب إرجاع فشل مؤقت صريح (`503 Service Unavailable` / فشل تسليم) ليحتفظ المرسل أو الموصل بالرسالة ويعيد المحاولة لاحقاً.

---

## 7. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) والمراجع الرسمية، يُحظر على مكون الاستيعاب الوقوع في الأخطاء المعمارية الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | المكون الصحيح للمسؤولية |
| --- | --- | --- |
| **إعلان النجاح المحاسبي عند إقرار الاستلام** | ينتهك دلالة `202 Accepted` في `RFC 9110` ويضلل المصدر باعتبار الترحيل مكتملاً قبل التحقق والتسجيل | مكون تنسيق دورة الحياة وبوابة المحرك |
| **إقرار الاستلام قبل الحفظ الدائم في `Inbox`** | يخرق مبدأ `Guaranteed Delivery` ويؤدي لفقدان صامت للأحداث المالية عند تعطل الخادم | داخل الاستيعاب (تثبيت دائم أولاً ثم إقرار) |
| **تنفيذ التطبيع القطاعي أو التحقق المحاسبي داخل الاستيعاب** | يؤدي إلى رفض أو ضياع أحداث صالحة تشغيلياً بسبب خطأ في محول قطاعي أو خريطة ربط | مكون التطبيع (`Normalization`) والتحقق (`Validation`) |
| **فصل فحص مفتاح عدم التكرار عن معاملة الحفظ الدائم** | يفتح ثغرة سباق تزامن (`Race Condition`) عند وصول إعادات متزامنة | قيد تفرد ذري (`Atomic Unique Constraint`) داخل الاستيعاب |
| **تعديل الحمولة الأصلية أو استبدالها عند الحفظ** | يدمر المرجع الأصلي اللازم للتدقيق وإعادة التشغيل (`Replay`) والمطابقة | حفظ خام غير قابل للتغيير (`Immutable Raw Payload`) |

---

## 8. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **اعتماد سجل `Inbox` معاملاتي وغير قابل للتعديل:** حفظ الحمولة الخام (أو مرجع `Claim-Check` عند الأحجام الكبيرة) مع سياق الاستقبال والحالة الأولية (`RECEIVED`) ضمن معاملة ذرية واحدة قبل إرجاع أي إقرار.
2. **فرض التفرد الذري عند نقطة الدخول:** استخدام قيد تفرد في قاعدة البيانات على `(tenant/source_scope, idempotency_key)` مع تخزين بصمة الحمولة (`Payload Digest / Hash`) للتمييز بين إعادة المحاولة المتطابقة (إرجاع إقرار الاستلام المحفوظ) وتعارض الحمولة (رفض صريح).
3. **إسناد معرفي التتبع والارتباط منذ لحظة الدخول:** توليد `internal_event_id` و`correlation_id` (وربطهما بسياق `W3C Trace Context` إن وُجد) وإرجاعهما ضمن إقرار الاستلام لتتبع الحدث عبر جميع المكونات اللاحقة.
4. **عقد إقرار استلام صريح الدلالة (`Accepted / Stored`):** الفصل التام بين نتيجة الاستيعاب («تم الحفظ الدائم في `Inbox`» بما يكافئ `202 Accepted`) ونتيجة المعالجة المحاسبية النهائية التي تصدر لاحقاً عبر تنسيق دورة الحياة وبوابة المحرك.

---

## 9. المصادر الرسمية والموثوقة

1. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Guaranteed Delivery: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/GuaranteedMessage.html>
   - Idempotent Receiver: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/IdempotentReceiver.html>
   - Correlation Identifier: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/CorrelationIdentifier.html>
   - Claim Check: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/StoreInLibrary.html>
2. **Microservices.io (Chris Richardson):**
   - Idempotent Consumer Pattern: <https://microservices.io/patterns/communication-style/idempotent-consumer.html>
   - Transactional Outbox Pattern: <https://microservices.io/patterns/data/transactional-outbox.html>
3. **Microsoft Learn — Azure Architecture Center:**
   - Asynchronous Request-Reply Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/async-request-reply>
   - Queue-Based Load Leveling Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/queue-based-load-leveling>
   - Claim-Check Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/claim-check>
4. **Amazon Web Services — AWS Builders' Library:**
   - Making retries safe with idempotent APIs (Malcolm Featonby): <https://aws.amazon.com/builders-library/making-retries-safe-with-idempotent-APIs/>
5. **IETF Standards & Internet-Drafts:**
   - IETF RFC 9110 — HTTP Semantics (`202 Accepted`, Section 15.3.3): <https://www.rfc-editor.org/rfc/rfc9110#section-15.3.3>
   - IETF `Idempotency-Key` HTTP Header Field (`draft-ietf-httpapi-idempotency-key-header`): <https://datatracker.ietf.org/doc/draft-ietf-httpapi-idempotency-key-header/>
6. **W3C (World Wide Web Consortium):**
   - W3C Trace Context Specification (`traceparent`, `tracestate`): <https://www.w3.org/TR/trace-context/>
7. **Apache Kafka Official Documentation:**
   - Message Delivery Semantics (At-least-once, Idempotence & Durability): <https://kafka.apache.org/documentation/#semantics>
