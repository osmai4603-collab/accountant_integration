# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون الموصلات (`Source Connectors`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.1` والقسم `3`)
- **المكون المستهدف:** مكون الموصلات (`Source Connectors`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الأربع لمكون الموصلات بالاعتماد على المواصفات القياسية والمصادر الهندسية الرسمية الموثوقة (EIP، Hexagonal Architecture، CNCF CloudEvents، Apache Kafka Connect، Airbyte Protocol، Debezium، OWASP، IETF RFCs، Microsoft Azure Architecture Center).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون الموصلات (`Source Connectors`) في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L28-L40) وبين المعايير والمصادر الرسمية المعتمدة في هندسة التكامل أن **المواصفة المحلية متوافقة بدرجة عالية مع الممارسات المعمارية القياسية**، ولا سيما في النقاط الآتية:

1. **فصل النقل عن الاستيعاب والدلالة:** اعتبار الموصل بوابة تقنية لقراءة الرسالة الخام والتحقق الشكلي والأمني من مصدرها، مع حظر التطبيع أو الوصول للمحرك أو حفظ الخرائط، يطابق تماماً نمط **محول القناة (`Channel Adapter`)** في *Enterprise Integration Patterns* ونمط **المحول القائد (`Primary / Driving Adapter`)** في *Hexagonal Architecture*.
2. **تغليف الرسالة الخام قبل التسليم:** إبقاء الحمولة خاماً وتغليفها ببنية استقبال أولية مع بيانات التعريف الأولية يتوافق مع معيار **CloudEvents (CNCF)** ومع متطلبات **OWASP Webhook Security** التي تمنع تحليل الحمولة أو إعادة تسلسلها قبل التحقق التشفيري من التوقيع.
3. **شمولية أنماط الجلب والاستقبال:** تغطية الاستقبال الآني والمجدول والدفعي وفحص الجاهزية تتطابق مع نماذج **Event-Driven Consumer** و**Polling Consumer** في EIP، ومواصفة **Airbyte Protocol** (`check`, `read`, `state/cursor`)، ومعمارية **Apache Kafka Connect** و**Debezium**.

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.1 و §3) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| التعامل مع قنوات الاتصال الخارجية دون منطق مجال | Inbound Channel Adapter / Primary Driving Adapter | Enterprise Integration Patterns / Alistair Cockburn (Hexagonal Architecture) |
| استقبال أو سحب الرسائل (آنية / مجدولة / دفعية) | Event-Driven Consumer / Polling Consumer / Log-based CDC | EIP / Apache Kafka Connect / Debezium / Airbyte Protocol |
| التحقق التقني من سلامة المصدر وأصالة الرسالة | Raw-body HMAC-SHA256, Replay Window, mTLS, HTTP Message Signatures | OWASP Webhook Security / Standard Webhooks / IETF RFC 9421 & RFC 8705 |
| تغليف الرسالة في بنية استقبال أولية خام | Event Envelope & Context Attributes (`id`, `source`, `type`, `time`, `data`) | CNCF CloudEvents v1.0 Specification |
| تسليمها لمكون الاستيعاب (وحظر التطبيع والمحرك) | Pipes and Filters / Boundary Isolation | Microsoft Azure Architecture Center |
| فحص جاهزية القناة الخارجية | `check` Connection Status / Health Endpoint Monitoring | Airbyte Protocol / Azure Architecture Center |

---

## 2. التأصيل المعماري والحدود السياقية (`Architectural Boundaries`)

### 2.1 نمط محول القناة (`Channel Adapter`) — Enterprise Integration Patterns

في مرجع *Enterprise Integration Patterns (EIP)* لغريغور هوبه وبوبي وولف، يُعرَّف **محول القناة (`Channel Adapter`)** بأنه المكون الذي يصل التطبيق أو النظام الخارجي بقناة الرسائل الداخلية دون إجبار المنطق الداخلي للنظام على معرفة تفاصيل واجهات أو بروتوكولات المصدر الخارجي.

- يلتقط **محول القناة الوارد (`Inbound Channel Adapter`)** البيانات من مصدر خارجي (عبر الاستماع لحدث وارد أو سحب دوري) وينشرها كرسالة أولية إلى القناة الداخلية.
- **الدلالة الحدودية:** مهمة المحول تنتهي عند تحويل التفاعل الخارجي (بروتوكول، مصادقة، ترويسات) إلى رسالة خام موجهة للطبقة التالية، دون أن يفهم المعنى الاقتصادي أو المحاسبي للرسالة.

### 2.2 المحول القائد (`Primary / Driving Adapter`) — Hexagonal Architecture

في نموذج *Ports and Adapters* (أليستر كوكبورن)، تقف الأنظمة القطاعية الخارجية في موقع **الفاعل القائد (`Primary Actor`)** الذي يبدأ التفاعل، ويعمل مكون الموصلات بوصفه **محولاً قائداً (`Driving Adapter`)** على الحافة الخارجية للنظام:

- **اتجاه الاعتماد (`Dependency Rule`):** يعتمد الموصل على **منفذ الاستيعاب الوارد (`Inbound Port`)** الذي يتيحه مكون الاستيعاب (`Ingestion`)، بينما لا يعرف مكون الاستيعاب — ولا ما بعده من مكونات التطبيع والتحقق وبوابة المحرك — تفاصيل القناة التي استُقبلت منها الرسالة.
- تتيح هذه القاعدة استبدال قناة الاتصال أو إضافة موصل جديد (مثل Webhook أو Poll API أو File Batch أو CDC) دون تعديل منطق الاستيعاب أو التطبيع أو المحاسبة.

### 2.3 نمط الأنابيب والمرشحات (`Pipes and Filters`) — Azure Architecture Center

يوصي *Azure Architecture Center* بتقسيم تدفقات المعالجة المعقدة إلى مرشحات مستقلة (`Filters`) متصلة بأنابيب (`Pipes`)، بحيث يؤدي كل مرشح مهمة واحدة قابلة للقياس والتوسع المستقل:

- يمثل **مكون الموصلات** المرشح الأول (مرشح الإدخال والتحقق الشكلي والأمني).
- يمثل **مكون الاستيعاب (`Ingestion`)** المرشح الثاني (التخزين الدائم، منع التكرار، وإقرار الاستلام).
- يؤدي خلط هذين المرشحين (مثل قيام الموصل بتحديث حالة المعالجة أو حفظ خرائط الربط أو الاتصال بالمحرك) إلى كسر العزل السياقي وتضخم مسؤولية الحافة الخارجية.

---

## 3. أنماط الاستقبال والسحب (`Push`, `Pull`, `Batch`, `CDC`)

تنص الوظيفة الأولى في المواصفة على: *«استقبال أو سحب الرسائل من مصادر متعددة (آنية أو مجدولة أو دفعية)»*. تغطي المصادر الرسمية ثلاثة أنماط تشغيلية رئيسية لهذا الغرض:

### 3.1 الاستقبال الآني المدفوع بالأحداث (`Event-Driven Consumer` / Webhooks)

- **التوصيف الرسمي (EIP):** يبقى المستهلك ساكناً دون خيوط انتظار نشطة (`Active Polling`)، وعند وصول رسالة على القناة يدفعه الوسيط أو المصدر الخارجي عبر استدعاء (`Callback` / HTTP POST).
- **المزايا:** زمن استجابة فوري وتقليل الطلبات الفارغة.
- **التحدي الحدودي:** يجب أن يرد الموصل بإقرار الاستلام فقط **بعد** التحقق الأمني وتسليم الرسالة بنجاح لمكون الاستيعاب (`Ingestion`) وتثبيتها في سجل الاستقبال الدائم، لا قبل الحفظ الدائم ولا بعد الترحيل المحاسبي (وهو ما تنص عليه المواصفة في §2.2).

### 3.2 السحب المجدول والدفعي (`Polling Consumer` & `Incremental Cursors`)

- **التوصيف الرسمي (EIP & Airbyte Protocol):** يطلب المستهلك البيانات صراحةً من المصدر الخارجي وفق جدول زمني أو سعة معالجة متاحة، مما يمنحه تحكماً دقيقاً في معدل الاستهلاك (`Rate Control`).
- **إدارة الحالة والمؤشر (`State & Cursor`) في مواصفة Airbyte:**
  - يعتمد السحب التزايدي على مؤشر (`Cursor`) مثل حقل `updated_at` أو معرف متسلسل (`id`)، وعلى رسالة حالة (`State`) تمثل نقطة الاستئناف (`Checkpoint`) من آخر عملية سحب ناجحة.
  - عند استئناف السحب المجدول أو الدفعي، يقرأ الموصل آخر مؤشر تقني محفوظ لقناته ويطلب السجلات اللاحقة له فقط.
- **الحد الفاصل في `accountant_integration`:** تتبع موضع القراءة التقني للقناة (`Connector Cursor / Offset`) يخص تشغيل القناة نفسها، بينما **منع التكرار المنطقي للأحداث (`Idempotency`)** وحفظ السجل الدائم يظلان مسؤولية حصرية لمكون الاستيعاب (`Ingestion`).

### 3.3 السحب عبر التقاط تغيرات البيانات (`Log-Based CDC`) — Debezium & Kafka Connect

- **التوصيف الرسمي (Debezium / Apache Kafka Connect):** بدلاً من استعلامات `SELECT` المتكررة التي تثقل قاعدة بيانات المصدر وتفوّت التحديثات الوسيطة، يقرأ موصل CDC سجل المعاملات الداخلي للمصدر (مثل WAL في PostgreSQL أو Binlog في MySQL) مع دعم مرحلة اللقطة الأولية (`Initial / Incremental Snapshot`).
- **فصل التنسيق عن التنفيذ (`Connector` vs. `Task`) في Kafka Connect:**
  - يفصل إطار *Kafka Connect* بين **`Connector`** (منطق الإعدادات والتنسيق وتقسيم العمل) و**`SourceTask`** (وحدة التنفيذ الفعلية التي تسحب السجلات وتتعامل مع الـ `Source Offsets`).
  - يدعم هذا الفصل قابلية التوسع الأفقي وعزل الأعطال بين قنوات المصادر المختلفة.

---

## 4. التحقق التقني من سلامة المصدر وأصالة الرسالة (`Security & Verification`)

تنص الوظيفة الثانية في المواصفة على: *«التحقق التقني من سلامة المصدر وأصالة الرسالة»*. تجمع المعايير الأمنية الرسمية (**OWASP Webhook Security Cheat Sheet**، ومواصفة **Standard Webhooks**، ومعايير **IETF**) على القواعد الصارمة الآتية داخل الموصل:

### 4.1 قراءة البايتات الخام قبل التحليل (`Raw Body Capture`)

- **القاعدة (OWASP & Standard Webhooks):** يُحظر تحليل جسم الرسالة (مثل تحويل JSON إلى كائن برمجي ثم إعادة تسلسله) قبل التحقق من التوقيع التشفيري؛ لأن أي تغيير في المسافات البيضاء أو ترتيب المفاتيح أو تنسيق الأرقام يكسر التطابق التشفيري (`Serialization Drift`).
- **الأثر المعماري:** يؤكد هذا المعيار صحة اشتراط المواصفة المحلية أن يقرأ الموصل **الرسالة الخام** ويسلمها كما هي لمكون الاستيعاب دون تطبيع.

### 4.2 التحقق من التوقيع التشفيري ومقارنة ثابتة الزمن

- **التوقيع (`HMAC-SHA256`):** في مواصفة *Standard Webhooks*، يُحسب التوقيع على نص قياسي يجمع المعرف والطابع الزمني والجسم الخام:
  $$\text{SignedContent} = \text{msg\_id} + \text{"."} + \text{timestamp} + \text{"."} + \text{raw\_body}$$
- **المقارنة ثابتة الزمن (`Constant-Time Comparison`):** تحذر *OWASP* من استخدام مقارنة السلاسل النصية العادية (`==`) لتفادي هجمات التوقيت (`Timing Side-Channel Attacks`)، وتُلزم باستخدام دوال مقارنة ثابتة الزمن (مثل `subtle.ConstantTimeCompare` في Go).

### 4.3 الحماية من هجمات الإعادة (`Replay Protection`) والفشل المغلق (`Fail Closed`)

- **نافذة الطابع الزمني (`Timestamp Tolerance Window`):** تثبت *OWASP* و*Standard Webhooks* أن التوقيع يثبت الأصالة والسلامة لكنه لا يثبت الحداثة؛ لذا يجب التحقق من الطابع الزمني في الترويسة ورفض أي رسالة تتجاوز نافذة السماح القياسية (عادةً **3 إلى 5 دقائق** لمراعاة فروق الساعات).
- **الفشل المغلق (`Fail Closed`):** عند غياب الترويسات الأمنية، أو انتهاء نافذة الوقت، أو فشل التوقيع أو الاعتماد، يرفض الموصل الرسالة فوراً (`400 Bad Request` أو `401 Unauthorized`) قبل تمريرها لمكون الاستيعاب.

### 4.4 المعايير الرسمية للاتصال الموثوق (IETF RFCs)

- **RFC 9421 (HTTP Message Signatures):** معيار IETF الصادر في فبراير 2024 لتوقيع مكونات محددة من رسالة HTTP (الترويسات، المسار، ملخص المحتوى) بما يضمن سلامة الرسالة وأصالتها من الطرف إلى الطرف حتى عند مرورها عبر الوكلاء العكسيين وموازنات الأحمال (`Reverse Proxies / CDNs`).
- **RFC 8705 (OAuth 2.0 Mutual-TLS Client Authentication):** معيار المصادقة المتبادلة بشهادات X.509 (`mTLS`) وربط رموز الوصول بالشهادة (`Certificate-Bound Access Tokens`)، وهو مناسب لقنوات التكامل المؤسسية الحساسة (مثل الأنظمة المالية والمصرفية) سواء عند استقبال الطلبات أو عند سحب البيانات من أنظمة قطاعية.

---

## 5. تغليف الرسالة في بنية استقبال أولية خام (`Raw Envelope Wrapping`)

تنص الوظيفة الثالثة في المواصفة على: *«تغليف الرسالة في بنية استقبال أولية خام وتسليمها لمكون الاستيعاب»*.

### 5.1 معيار `CloudEvents v1.0` (CNCF) كمرجع لبنية الغلاف الأولي

يحدد معيار **CloudEvents** الصادر عن *Cloud Native Computing Foundation (CNCF)* بنية موحدة لبيانات السياق (`Context Attributes`) تفصل بيانات التوجيه والتعريف عن الحمولة (`data`):

- **السمات الإلزامية الأساسية:**
  - `specversion`: إصدار مواصفة الغلاف (مثل `"1.0"`).
  - `id`: معرف الرسالة لدى المصدر؛ ويشكّل مع `source` مفتاحاً أساسياً لتمييز التكرار عند نقطة الاستيعاب.
  - `source`: معرف السياق أو النظام المصدر بصيغة `URI-reference`.
  - `type`: نوع الحدث كما صدر من القناة الخارجية (مثل `pos.invoice.issued`).
- **السمات الاختيارية الشائعة:**
  - `time`: وقت وقوع الحدث بصيغة RFC 3339 (إن وجد في المصدر).
  - `datacontenttype`: نوع المحتوى الخام (مثل `application/json`).
  - `subject` و`dataschema`: موضوع الحدث ومرجع مخطط المصدر.

### 5.2 العلاقة مع مكون العقود الموحدة (`Canonical Contracts`) والاستيعاب (`Ingestion`)

- لا ينشئ الموصل **الحدث الاقتصادي الموحد (`Canonical Economic Event`)**؛ فذلك من اختصاص مكون التطبيع وفق تعريف مكون العقود الموحدة (§2.3 و §2.4).
- ما ينتجه الموصل هو **غلاف استقبال أولي خام (`Raw Inbound Envelope`)** يحمل:
  1. الحمولة الخام كما وردت (`Raw Payload Bytes`) دون تعديل.
  2. بيانات التعريف الأولية المستخرجة من القناة (`source`, `external_event_id`, `external_event_type`, `content_type`, `received_at`, `signature_verified`).
  3. سياق القناة المصرح بها (مثل معرف الموصل أو القناة المسجلة).

- يُعبّر عن هذا الغلاف في الشيفرة بـ `connectors.RawInboundMessage` (ملك الموصلات). بعد نجاح التحقق عند الحافة، يحوّله حد التطبيق (`cmd/api` أو `cmd/worker`) إلى `ingestion.InboundMessage` (ملك الاستيعاب) قبل استدعاء `ingestion.InboundPort`؛ راجع [ADR-002](../ard/ADR-002.md).

---

## 6. فحص جاهزية القناة الخارجية والتحكم في التدفق (`Readiness & Resilience`)

تنص الوظيفة الرابعة في المواصفة على: *«فحص جاهزية القناة الخارجية»*. تدعم المصادر الرسمية هذا البند عبر ثلاث آليات متكاملة:

### 6.1 فحص الاتصال والتحقق من الصلاحيات (`Airbyte check`)

في مواصفة **Airbyte Protocol**، يلتزم كل موصل بتنفيذ عملية `check(Config)` التي تتحقق من:

1. صحة إعدادات الاتصال تركيبياً.
2. صلاحية بيانات الاعتماد (`Credentials / Tokens / Certificates`).
3. القدرة الفعلية على الوصول للقناة الخارجية، مع إرجاع حالة صريحة (`SUCCEEDED` أو `FAILED` مع سبب تشخيصي واضح دون تسريب الأسرار).

### 6.2 نمط مراقبة نقطة الجاهزية (`Health Endpoint Monitoring Pattern`) — Azure Architecture Center

- يوصي *Azure Architecture Center* بفصل الفحص السطحي السريع (`Liveness`) عن فحص الجاهزية المعتمد على القنوات الخارجية (`Readiness`).
- يحذر النمط من تنفيذ فحوصات ثقيلة متكررة قد تُغرق النظام الخارجي أو تستنفد حصص طلباته (`Rate Limits`)؛ لذا يجب أن تكون فحوصات جاهزية القنوات الخارجية خفيفة، محكومة بمهل زمنية (`Timeouts`)، ومخزنة مؤقتاً عند الحاجة.

### 6.3 التحكم في التدفق والمرونة (`Backpressure`, `Throttling`, `Circuit Breaker`)

وفق أنماط *Azure Architecture Center*:

- **الضغط العكسي وتقييد المعدل (`Backpressure & Throttling`):** عندما تتجاوز سرعة تدفق الرسائل الواردة قدرة مكون الاستيعاب أو التخزين الدائم، يجب أن يطبّق الموصل تقييداً للمعدل أو رفضاً صريحاً (`429 Too Many Requests`) في حالة الدفع (`Push`)، أو إبطاء وتيرة الجلب في حالة السحب (`Pull`) لمنع نفاد الذاكرة.
- **قاطع الدائرة (`Circuit Breaker`):** في الموصلات الساحبة (`Polling / API Pull`)، يمنع قاطع الدائرة استمرار إرسال الطلبات إلى مصدر خارجي متعطل، ويسمح له بالتعافي دون إرهاق موارد الموصل.

---

## 7. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L171-L181) والمراجع الرسمية، يُحظر على مكون الموصلات الوقوع في الأخطاء المعمارية الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | المكون الصحيح للمسؤولية |
| --- | --- | --- |
| **تطبيع البيانات أو تحويل العملات/الكميات داخل الموصل** | يخلط مسؤولية النقل بالدلالة القطاعية ويفقد المرجع الخام اللازم للتدقيق والتحقق التشفيري | مكون التطبيع (`Normalization`) |
| **استدعاء المحرك المحاسبي مباشرةً من الموصل** | يكسر عزل السياق المحدود (`ACL`) ويجعل فشل المحرك سبباً في فقدان أحداث المصدر | مكون بوابة المحرك (`Engine Gateway`) |
| **حفظ أو تطبيق خرائط الشركات والدفاتر والأصناف** | يُسرّب منطق الهوية والربط إلى الحافة الخارجية ويسمح بقبول معرفات غير موثوقة من المصدر | مكون الهوية والتوجيه والربط (`Identity, Routing & Mapping`) |
| **تعديل حالة المعالجة المحاسبية أو إعلان الترحيل عند الاستلام** | يضلل المصدر الخارجي بإعلان نجاح محاسبي قبل الحفظ الدائم والمعالجة الفعلية | مكون الاستيعاب (`Ingestion`) وتنسيق دورة الحياة |
| **تحليل JSON قبل التحقق من التوقيع** | يعرض التحقق الأمني لفشل كاذب أو ثغرات بسبب اختلاف التنسيق (`Serialization Drift`) | داخل الموصل نفسه (قبل فك التغليف) |

---

## 8. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **تعريف عقد واجهة موحد للموصلات (`Connector Port`):** فصل تعريف الموصل (`Pull / Push / Batch`) عن بوابة التسليم لمكون الاستيعاب عبر بنية استقبال أولية خام (`connectors.RawInboundMessage`) مستلهمة من `CloudEvents` دون إدخال أي أنواع محاسبية، ثم تحويلها في حد التطبيق إلى `ingestion.InboundMessage` بعد التحقق ([ADR-002](../ard/ADR-002.md)).
2. **فرض مسار تحقق أمني موحد على الحافة:** قراءة البايتات الخام أولاً، ثم التحقق من التوقيع (`HMAC-SHA256` بمقارنة ثابتة الزمن أو `RFC 9421` أو `mTLS / RFC 8705`)، ثم فحص نافذة الطابع الزمني، ثم التسليم لمكون الاستيعاب.
3. **إبقاء مؤشرات السحب منفصلة عن منع التكرار:** إذا دعم الموصل السحب المجدول أو الدفعي، يُحفظ مؤشر التقدم التقني (`Cursor / Offset`) لإدارة استئناف القراءة فقط، بينما يظل `Idempotency Key` ومنع التكرار المنطقي مسؤولية مكون الاستيعاب.
4. **توفير فحص جاهزية صريح لكل قناة (`Channel Readiness Check`):** استلهام نموذج `check` من مواصفة Airbyte مع تطبيق مهل زمنية وقواطع دائرة (`Circuit Breakers`) وفق إرشادات *Azure Architecture Center*.

---

## 9. المصادر الرسمية والموثوقة

1. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Channel Adapter: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/ChannelAdapter.html>
   - Event-Driven Consumer: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/EventDrivenConsumer.html>
   - Polling Consumer: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/PollingConsumer.html>
2. **Hexagonal Architecture / Ports and Adapters (Alistair Cockburn):**
   - Hexagonal Architecture Specification: <https://alistair.cockburn.us/hexagonal-architecture/>
3. **Apache Kafka & Confluent Official Documentation (Kafka Connect):**
   - Apache Kafka Connector Development Guide: <https://kafka.apache.org/documentation/#connectdevelopment>
   - Confluent Kafka Connect Architecture: <https://docs.confluent.io/platform/current/connect/index.html>
4. **Airbyte Official Documentation (Airbyte Protocol):**
   - Airbyte Protocol Specification (`check`, `discover`, `read`, `state`): <https://docs.airbyte.com/understanding-airbyte/airbyte-protocol>
5. **Debezium Official Documentation (CDC & Offsets):**
   - Debezium Architecture: <https://debezium.io/documentation/reference/stable/architecture.html>
6. **Cloud Native Computing Foundation (CNCF) — CloudEvents:**
   - CloudEvents v1.0 Specification: <https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/spec.md>
7. **OWASP & Standard Webhooks & IETF RFCs:**
   - OWASP Webhook Security Cheat Sheet: <https://cheatsheetseries.owasp.org/cheatsheets/Webhook_Security_Cheat_Sheet.html>
   - Standard Webhooks Specification: <https://www.standardwebhooks.com/>
   - IETF RFC 9421 — HTTP Message Signatures: <https://datatracker.ietf.org/doc/html/rfc9421>
   - IETF RFC 8705 — OAuth 2.0 Mutual-TLS Client Authentication: <https://datatracker.ietf.org/doc/html/rfc8705>
8. **Microsoft Learn — Azure Architecture Center:**
   - Health Endpoint Monitoring Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/health-endpoint-monitoring>
   - Pipes and Filters Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/pipes-and-filters>
   - Circuit Breaker Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/circuit-breaker>
   - Throttling Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/throttling>
