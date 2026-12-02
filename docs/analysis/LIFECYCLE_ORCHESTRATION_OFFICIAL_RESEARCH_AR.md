# بحث مرجعي من المصادر الرسمية الموثوقة حول مكون تنسيق دورة الحياة (`Lifecycle Orchestration`)

- **تاريخ الإعداد:** 2026-12-02
- **الوثيقة المرجعية في المشروع:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) (القسم `2.7` والقسم `3`)
- **المكون المستهدف:** مكون تنسيق دورة الحياة (`Lifecycle Orchestration`) في طبقة التكامل المحاسبي (`accountant_integration`)
- **نطاق البحث:** تأصيل المسؤولية الجوهرية، والحدود السياقية، والوظائف الأربع لمكون تنسيق دورة الحياة بالاعتماد على المعايير والمصادر الهندسية الرسمية الموثوقة (Enterprise Integration Patterns — Process Manager & Competing Consumers، Microsoft Azure Architecture Center — Saga Orchestration, Competing Consumers & Sequential Convoy، Microservices.io — Saga Pattern، Martin Kleppmann — Distributed Locking & Fencing Tokens، Martin Fowler — Optimistic & Pessimistic Offline Lock، PostgreSQL Official Documentation — `FOR UPDATE SKIP LOCKED`، AWS Step Functions — State Machine Transitions، Temporal — Durable Execution).

---

## 1. الخلاصة التنفيذية ومطابقة المواصفة المحلية مع المعايير الرسمية

تُظهر المقارنة بين توصيف مكون تنسيق دورة الحياة (`Lifecycle Orchestration`) في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L111-L122) وبين المعايير والمصادر الهندسية الرسمية أن **المواصفة المحلية تتطابق بدقة مع الأنماط القياسية لتنسيق التدفقات الموزعة، والتحكم في التزامن، ومعالجة القوائم المتسلسلة المقسمة**، وذلك في المحاور الآتية:

1. **التنسيق المركزي الصريح (`Orchestration`) بدلاً من الرقص الموزع (`Choreography`):** قيادة خطوات المعالجة من الاستلام إلى الإرسال والنتيجة عبر منسق واضح دون احتواء منطق محاسبي يتطابق مع نمط **مدير العمليات (`Process Manager`)** في *Enterprise Integration Patterns*، ونمط **منسق الساغا (`Saga Orchestrator`)** في *Microservices.io* و*Azure Architecture Center*.
2. **سحب الأحداث وحجزها لمنع المعالجة المزدوجة المتزامنة:** آلية سحب الأحداث الجاهزة وحجزها للمعالجة عبر عمال متعددين تتطابق مع نمط **المستهلكين المتنافسين (`Competing Consumers`)**، وتُنفذ موثوقاً في قواعد البيانات العلائقية عبر **`SELECT ... FOR UPDATE SKIP LOCKED`** (توثيق PostgreSQL الرسمي) معززةً بأقفال مؤقتة (`Leases`) و**رموز تسييج رتيبة (`Fencing Tokens`)** كما أصّلها مارتن كليبمان لمنع تداخل العمال المتعثرين.
3. **ضبط انتقالات الحالة والتحديث بالنتيجة المؤكدة فقط:** حصر الانتقالات ضمن **آلة حالة محدودة (`Finite State Machine`)** وتنفيذ التحديث عبر **القفل المتفائل (`Optimistic Offline Lock / Compare-and-Swap`)** يضمن عدم تجاوز الحالات المعتمدة، ويمنع الانتقال إلى حالة نهائية عند انقطاع الاتصال أو غموض الرد قبل التحقق المؤكد من بوابة المحرك.
4. **الترتيب المنطقي للأحداث المترابطة دون تعطيل بقية الشركات:** فرض التسلسل على مستوى `(company_id, entity_id)` مع السماح بالتوازي التام بين الشركات والكيانات الأخرى يطابق نمط **القافلة المتسلسلة (`Sequential Convoy`)** في *Azure Architecture Center*، ويمنع مشكلة **حظر رأس الطابور (`Head-of-Line Blocking`)** على مستوى المنصة.

### جدول المطابقة المرجعية لبنود المواصفة

| البند في المواصفة المحلية (§2.7) | المفهوم القياسي المقابل | المصدر الرسمي المعتمد |
| --- | --- | --- |
| سحب الأحداث الجاهزة للمعالجة وحجزها لمنع المعالجة المزدوجة المتزامنة | Competing Consumers + Row-Level Claim (`SKIP LOCKED`) + Lease & Fencing Tokens | EIP / PostgreSQL Docs / Martin Kleppmann |
| تنسيق استدعاء التطبيع والتحقق وحل الهوية والربط ثم تسليم الأمر لبوابة المحرك | Process Manager / Saga Orchestrator / Durable Workflow | EIP / Microservices.io / Azure Architecture Center / Temporal |
| ضبط انتقالات الحالة وضمان عدم تجاوز الحالات المعتمدة | Finite State Machine (FSM) Transitions + Optimistic Offline Lock (CAS) | AWS Step Functions (ASL) / Martin Fowler (PoEAA) |
| تحديث حالة الحدث بناءً على النتيجة المؤكدة فقط | Confirmed-Outcome Transition & Ambiguous State Holding | Saga Pattern / Durable Execution |
| إدارة الترتيب المنطقي للأحداث المترابطة ضمن نطاق الشركة والكيان دون تعطيل بقية الشركات | Sequential Convoy Pattern (Per-Key FIFO Partitioning) | Microsoft Azure Architecture Center |
| خلو المنسق من تفاصيل التخزين المادية والاتصال بالمحرك ومنطق التطبيع والمحاسبة | Separation of Orchestration Control Flow from Domain & Infrastructure Details | EIP (Process Manager) / DDD / Clean Boundaries |

---

## 2. التأصيل المعماري والحدود السياقية (`Architectural Boundaries`)

يمثّل مكون **تنسيق دورة الحياة (`Lifecycle Orchestration`)** العمود الفقري لتدفق التنفيذ داخل طبقة التكامل المحاسبي (`accountant_integration`)؛ فهو يدير **«متى وبأي ترتيب وتحت أي حالة»** ينتقل الحدث بين المكونات الوظيفية دون أن ينفذ أياً من مهامها الداخلية:

- **الفرق عن الاستيعاب (`Ingestion — §2.2`):** الاستيعاب يقبل الرسالة الخام ويحفظها ويصدر إقرار الاستلام. بعد حفظ الحدث كـ «جاهز للمعالجة»، يتولى مكون تنسيق دورة الحياة سحبه وقيادة رحلته.
- **الفرق عن التطبيع والتحقق والربط (`§2.4–§2.6`):** المنسق يستدعي هذه المكونات بالترتيب المعتمد (أو وفق `Routing Slip`)، لكنه لا يعرف قواعد القطاع ولا صيغ الخرائط ولا منطق التحقق المحاسبي.
- **الفرق عن بوابة المحرك (`Engine Gateway — §2.8`):** المنسق يطلب من البوابة تسليم الحدث المربوط أو استعلام حالته عند الغموض، لكنه لا يعرف بروتوكول المحرك ولا صيغة عقده ولا تفاصيل اتصاله.
- **الفرق عن الاعتمادية والاسترداد (`Reliability & Recovery — §2.9`):** المنسق يلتزم بقواعد الانتقال والحجز وتحديث الحالة عند النتائج المؤكدة؛ أما سياسات التراجع الزمني (`Backoff`) والعزل (`DLQ`) وإعادة التشغيل الجدولية (`Replay`) فتقودها آليات الاعتمادية بالتنسيق مع حالات دورة الحياة.

---

## 3. سحب الأحداث وحجزها ومنع المعالجة المزدوجة (`Competing Consumers, Leasing & Fencing`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الأولى: *«1. سحب الأحداث الجاهزة للمعالجة وحجزها لمنع المعالجة المزدوجة المتزامنة»* وفي النطاق: *«إدارة أقفال المعالجة المتزامنة»*.

### 3.1 نمط المستهلكين المتنافسين (`Competing Consumers`) — EIP & Azure

في *Enterprise Integration Patterns* و*Azure Architecture Center*:

- عند تشغيل عدة نسخ من عمال المعالجة (`Workers`) لرفع الإنتاجية وتحقيق التوافر العالي، تتنافس هذه النسخ على سحب الأحداث الجاهزة من القناة أو الجدول نفسه.
- يفرض النمط ألا يُسلّم الحدث الواحد إلا **لعامل واحد فقط في اللحظة الواحدة**، مع وجود آلية استرداد إذا تعطل العامل قبل إتمام المعالجة.

### 3.2 الحجز العلائقي غير الحاجز (`PostgreSQL SELECT ... FOR UPDATE SKIP LOCKED`)

في حال اعتماد مخزن علائقي (مثل PostgreSQL) لإدارة قائمة الأحداث الجاهزة:

- يوثّق دليل **PostgreSQL الرسمي** عبارة **`FOR UPDATE SKIP LOCKED`** بوصفها الآلية القياسية لقوائم الانتظار الموزعة (`Queue-like tables`):
  - عندما يطلب العامل `W1` دفعة من الأحداث الجاهزة، يحجز الصفوف المحددة بقفل صفّي (`Row-Level Lock`).
  - عندما يطلب العامل `W2` في اللحظة نفسها أحداثاً جاهزة، يتجاوز الصفوف المقفولة فوراً (`SKIP LOCKED`) دون انتظار أو تنافس (`Lock Contention`)، ويسحب أحداثاً أخرى متاحة.
- **من القفل العابر إلى الحجز المؤقت (`Lease`):** لا ينبغي إبقاء معاملة قاعدة البيانات مفتوحة طوال زمن استدعاء البوابة والمحرك (لأن ذلك يستنزف الاتصالات). بدلاً من ذلك، تُحوّل عملية السحب في معاملة قصيرة إلى **عقد إيجار زمني (`Lease`)**: تُحدث الحالة إلى `IN_PROGRESS` (أو `PROCESSING_LOCKED`) مع تسجيل `locked_by` و`lease_expires_at` وزيادة عداد الحجز.

### 3.3 رموز التسييج (`Fencing Tokens`) — Martin Kleppmann

في دراسته المرجعية *"How to do distributed locking"* وكتاب *Designing Data-Intensive Applications*، يبيّن **مارتن كليبمان** خطراً جوهرياً في الأقفال المعتمدة على المهلة الزمنية (`TTL / Lease`) وحدها:

- **سيناريو الفشل:** يحصل العامل `W1` على عقد حجز لمدة 30 ثانية، ثم يتعرض لتوقف طويل (`GC Pause` أو بطء شبكة) لمدة 40 ثانية. تنتهي مهلة الحجز، فيسحب العامل `W2` الحدث نفسه ويبدأ معالجته. ثم يستيقظ `W1` معتقداً أنه ما زال يملك الحجز، ويحاول تحديث الحالة أو إرسال الطلب!
- **الحل القياسي (`Fencing Token`):**
  1. عند كل عملية حجز/تمديد حجز، يُولّد مخزن الحالة رقماً متزايداً رتيباً (**`fencing_token` / `attempt_token`**).
  2. يحمل العامل هذا الرمز في كل خطوة انتقال حالة أو طلب تعديل على مخزن الحالة (ويمكن تمريره ضمن سياق التتبع).
  3. يرفض مخزن الحالة أي تحديث يحمل رمزاً أقدم من أحدث رمز مسجل للحدث (`WHERE event_id = :id AND fencing_token = :token`)، مما يمنع العامل المتأخر («الزومبي») من إفساد الحالة.

---

## 4. تنسيق خطوات المعالجة (`Process Manager & Saga Orchestration`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الثانية: *«2. تنسيق استدعاء التطبيع والتحقق وحل الهوية والربط ثم تسليم الأمر لبوابة المحرك»*.

### 4.1 نمط مدير العمليات (`Process Manager`) — EIP

في *Enterprise Integration Patterns*:

- يصف نمط **`Process Manager`** وحدةً مركزيةً تدير تسلسل الخطوات لحدث أو معاملة متعددة المراحل:
  - يحتفظ بالحالة الحالية لتقدم الحدث.
  - يحدد الخطوة التالية بناءً على نتيجة الخطوة السابقة وبطاقة التوجيه (`Routing Slip`).
  - يفصل **منطق التنسيق (`Orchestration Logic`)** عن **منطق الخدمات/المكونات المتخصصة**، فلا تتصل المكونات الفرعية ببعضها عشوائياً.

### 4.2 التنسيق (`Orchestration`) مقابل الرقص (`Choreography`) — Microservices.io & Azure

يميز كل من **كريس ريتشاردسون (*Microservices.io*)** و**Azure Architecture Center** بين أسلوبين لتنسيق التدفقات متعددة الخطوات:

| المعيار | الرقص الموزع (`Choreography`) | التنسيق المركزي (`Orchestration` — المعتمد هنا) |
| --- | --- | --- |
| **آلية التحكم** | كل مكون ينشر أحداثاً ويتفاعل معها الآخرون ضمنياً | منسق صريح يقود الخطوات ويتلقى النتائج |
| **وضوح دورة الحياة** | مبعثرة بين المكونات ويصعب تتبعها | مركزة في مكان واحد يسهل تدقيقه واختباره |
| **الاعتمادية الدورية** | عرضة لتشابك التبعيات (`Spaghetti Events`) | تبعية خطية واضحة من المنسق إلى المكونات |
| **ضبط الترتيب والحالات** | صعب الضبط عند تعدد الشروط والفشل | مباشر عبر آلة حالة صريحة |

وتتفق المصادر الرسمية (بما فيها توثيق **Temporal — Durable Execution**) على أن أنظمة المعالجة المالية والتكامل متعدد المراحل تفضّل **التنسيق المركزي الصريح** لسهولة التتبع (`Observability`)، ووضوح مسارات الفشل، ومنع تضارب الحالات، شريطة ألا يتحول المنسق إلى «حاضنة لمنطق الأعمال المحاسبي».

---

## 5. ضبط انتقالات الحالة والتحديث بالنتيجة المؤكدة فقط (`FSM & Confirmed Outcomes`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الثالثة: *«3. تحديث حالة الحدث بناءً على النتيجة المؤكدة فقط»* وفي النطاق: *«ضمان عدم تجاوز الحالات المعتمدة»*.

### 5.1 آلات الحالة المحدودة (`Finite State Machines`) — AWS Step Functions / ASL

تُنمذج دورة حياة الحدث في أنظمة التنسيق الموثوقة (مثل نموذج **Amazon States Language** في AWS Step Functions) بوصفها **آلة حالة محدودة (`FSM`)** ذات حالات مسموح بها وانتقالات صريحة (`Allowed Transitions`):

- لا يجوز الانتقال من `RECEIVED` إلى `POSTED` مباشرة دون المرور بمراحل التحقق والربط والتسليم (`NORMALIZED -> VALIDATED -> RESOLVED_AND_MAPPED -> DISPATCHING -> POSTED`).
- يجب أن يرفض المنسق ومخزن الحالة أي انتقال غير مدرج في جدول الانتقالات المعتمدة (`InvalidStateTransitionError`)، مما يحمي النظام من أخطاء البرمجة أو إعادة التشغيل العشوائية.

### 5.2 القفل المتفائل خارج الجلسة (`Optimistic Offline Lock`) — Martin Fowler

في كتاب *Patterns of Enterprise Application Architecture*، يصف **مارتن فاولر** نمط **`Optimistic Offline Lock`**:

- عند كل انتقال حالة، يُنفّذ التحديث شرطياً باستخدام رقم الإصدار والحالة المتوقعة (`Compare-and-Swap`):
  $$\text{UPDATE events SET state } = s_{\text{next}}, \text{ version } = v + 1 \text{ WHERE id } = e \;\land\; \text{state } = s_{\text{expected}} \;\land\; \text{version } = v$$
- إذا تأثرت `0` صفوف، فهذا يعني أن عاملًا آخر غيّر الحالة أو انتهى عقد الحجز، فيتوقف التنفيذ فوراً دون كتابة فوقية صامتة (`Lost Update`).

### 5.3 قاعدة «النتيجة المؤكدة فقط» والتعامل مع الغموض (`Ambiguous Outcome`)

في التكاملات المالية، أخطر حالات الخطأ هي **النتيجة المجهولة (`Unknown / Ambiguous Outcome`)** (مثلاً: انقطاع الاتصال أو انتهاء المهلة بعد إرسال الطلب إلى بوابة المحرك وقبل استلام الرد):

- **المحظور:** افتراض نجاح الترحيل (`Optimistic Success`) أو افتراض فشله النهائي (`Assumed Failure`) قبل التأكد.
- **الإجراء القياسي:**
  1. قبل استدعاء البوابة، يُثبت المنسق انتقال الحدث إلى حالة وسطية صريحة مثل `DISPATCH_IN_FLIGHT` (مع تثبيت `idempotency_key` و`fencing_token`).
  2. إذا أعادت بوابة المحرك **نتيجة مؤكدة** (ترحيل مؤكد مع `engine_entry_id`، أو رفض محاسبي نهائي مؤكد)، ينتقل الحدث إلى الحالة المقابلة (`POSTED` أو `REJECTED_PERMANENT`).
  3. إذا أعادت البوابة **نتيجة مجهولة** (`UNKNOWN_OUTCOME` / Timeout)، يُبقي المنسق الحدث في حالة `AWAITING_OUTCOME_VERIFICATION` ويفوّض التحقق/الاسترجاع إلى بوابة المحرك وآليات الاعتمادية، ولا يعلن النجاح أو الفشل النهائي إلا بعد ورود تأكيد صريح.

---

## 6. إدارة الترتيب المنطقي دون تعطيل بقية الشركات (`Sequential Convoy`)

تغطي المواصفة المحلية هذا المحور في الوظيفة الرابعة: *«4. إدارة الترتيب المنطقي للأحداث المترابطة ضمن نطاق الشركة والكيان دون تعطيل بقية الشركات»*.

### 6.1 مشكلة الترتيب مقابل التوازي (`Head-of-Line Blocking`)

في المعالجة المحاسبية، قد ترتبط بعض الأحداث بترتيب منطقي صارم (مثلاً: إنشاء فاتورة ثم تعديلها أو إلغاؤها، أو حركات متتالية على المستند أو الكيان نفسه):

- **الحل الساذج السيئ:** معالجة جميع الأحداث عبر عامل واحد (`Single Global Queue Consumer`) — يحفظ الترتيب لكنه يقتل التوازي ويجعل تأخر شركة واحدة يعطل المنصة كلها (**Head-of-Line Blocking**).
- **الحل المتوازي غير المنضبط السيئ:** سحب جميع الأحداث بالتوازي المطلق — يسبب سباقاً زمنياً (`Race Condition`) قد يعالج فيه الإلغاء قبل الإنشاء!

### 6.2 نمط القافلة المتسلسلة (`Sequential Convoy`) — Azure Architecture Center

يوثّق **Azure Architecture Center** نمط **`Sequential Convoy`** حلاً قياسياً لهذه المعضلة:

- **المبدأ:** تُصنّف الأحداث بمفتاح تجميع منطقي (`Correlation / Ordering Key`) يمثل نطاق الترابط المطلوب، مثل:
  $$\text{ordering\_key} = (\text{tenant\_id},\; \text{company\_id},\; \text{entity\_type},\; \text{entity\_id})$$
- **التنفيذ:**
  1. **تسلسل صارم (`FIFO`) داخل نفس المفتاح:** لا يُسمح بسحب الحدث الثاني لنفس `ordering_key` ما دام الحدث السابق في السلسلة قيد المعالجة أو معلقاً بانتظار التحقق (`In-Flight / Blocked`).
  2. **توازي كامل بين المفاتيح المختلفة:** يمكن لبقية الشركات (وحتى الكيانات المستقلة داخل الشركة نفسها) الاستمرار في المعالجة بالتوازي عبر `Competing Consumers` دون أي تعطيل.
  3. **عزل التعثر على مستوى السلسلة:** إذا تعثر الحدث الأول في سلسلة `(Company-A, Invoice-100)` ودخل في إعادة محاولة أو عزل، تتوقف *تلك السلسلة وحدها* حفاظاً على الترتيب المنطقي للكيان، بينما تستمر `Company-B` و`Company-C` وبقية فواتير `Company-A` بالعمل طبيعياً.

---

## 7. المحظورات المعمارية والأخطاء الشائعة (`Anti-Patterns`)

استناداً إلى مصفوفة الحدود في [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md (§2.7 و §3)](../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md#L111-L181) والمصادر الرسمية، يُحظر على مكون تنسيق دورة الحياة الوقوع في الأخطاء المعمارية الآتية:

| الخطأ المعماري (`Anti-Pattern`) | السبب المرجعي لخطورته | المكون الصحيح للمسؤولية |
| --- | --- | --- |
| **تضمين قواعد التطبيع أو السياسات المحاسبية داخل المنسق** | يكسر نمط `Process Manager` ويحوّل المنسق إلى وحدة متضخمة يصعب صيانتها واختبارها | التطبيع (`Normalization`) والربط (`Identity & Mapping`) والمحرك |
| **الاعتماد على قفل زمني (`Lease`) دون رمز تسييج (`Fencing Token`) أو CAS** | يعرّض النظام لسباق العامل الزومبي وتكرار الإرسال أو إفساد الحالة (Kleppmann) | المنسق ومخزن الحالة (`fencing_token` + `version`) |
| **تحديث الحالة إلى `POSTED` أو `FAILED` عند انقطاع الشبكة أو غموض الرد** | ينتهك قاعدة النتيجة المؤكدة وقد يسبب قيوداً مفقودة أو مكررة | بوابة المحرك للاستعلام + الاعتمادية للاسترداد |
| **استخدام قفل شامل على مستوى المنصة أو الشركة كاملة لفرض الترتيب** | يسبب حظر رأس الطابور (`Head-of-Line Blocking`) ويعطل بقية الشركات | نمط `Sequential Convoy` بمفتاح `(company_id, entity_id)` |
| **تخطي مراحل التحقق والربط أو السماح بانتقالات حالة غير معرفة** | يكسر ضمانات آلة الحالة المحدودة (`FSM`) ويسلم أحداثاً ناقصة للمحرك | جدول انتقالات الحالة الصارم داخل المنسق |
| **معرفة تفاصيل التخزين المادية أو بروتوكول اتصال المحرك مباشرة** | يخلق اقتراناً محكماً (`Tight Coupling`) بالبنية التحتية | مستودع الحالة المجرد وبوابة المحرك (`Engine Gateway`) |

---

## 8. خلاصة توصيات التصميم لمشروع `accountant_integration`

1. **تعريف جدول انتقالات حالة صريح (`State Transition Table`):** تمثيل دورة حياة الحدث كآلة حالة محدودة تتحقق برمجياً من كل انتقال مسموح به، مع تنفيذ التحديث بآلية `Optimistic Offline Lock` (`WHERE id = ? AND state = ? AND version = ?`).
2. **حجز ذري بالجمع بين `SKIP LOCKED` و`Lease` و`Fencing Token`:** سحب الأحداث الجاهزة عبر معاملة قصيرة غير حاجزة تمنح عقد حجز زمني ورقم `fencing_token` متزايداً يُتحقق منه في كل خطوة لاحقة.
3. **إلزامية الترتيب المقسم (`Sequential Convoy`):** ربط كل حدث بمفتاح ترتيب اختياري أو إلزامي على مستوى `(tenant_id, company_id, ordering_key)` بحيث يضمن الاستعلام الساحِب وجود حدث واحد نشط فقط لكل مفتاح ترتيب، دون أي أثر على بقية الشركات.
4. **فصل حالة «قيد التسليم / بانتظار التأكيد» عن الحالات النهائية:** إبقاء الحدث في حالة انتقالية محكومة عند أي رد مجهول من بوابة المحرك حتى يتم استرجاع النتيجة المؤكدة.
5. **حقن المكونات عبر واجهات مجردة (`Ports`):** يتعامل المنسق مع واجهات مجردة للتطبيع، التحقق، الهوية والربط، وبوابة المحرك، ومخزن الحالة، بحيث يظل نقياً من تفاصيل التخزين المادية وبروتوكولات المحرك.

---

## 9. المصادر الرسمية والموثوقة

1. **Enterprise Integration Patterns (Gregor Hohpe & Bobby Woolf):**
   - Process Manager: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/ProcessManager.html>
   - Competing Consumers: <https://www.enterpriseintegrationpatterns.com/patterns/messaging/CompetingConsumers.html>
2. **Microsoft Learn — Azure Architecture Center:**
   - Saga Design Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/saga>
   - Competing Consumers Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/competing-consumers>
   - Sequential Convoy Pattern: <https://learn.microsoft.com/en-us/azure/architecture/patterns/sequential-convoy>
3. **Microservices.io (Chris Richardson):**
   - Pattern: Saga: <https://microservices.io/patterns/data/saga.html>
4. **Martin Kleppmann (Distributed Systems & Concurrency):**
   - How to do distributed locking (Fencing Tokens): <https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html>
5. **Martin Fowler — Patterns of Enterprise Application Architecture (PoEAA):**
   - Optimistic Offline Lock: <https://martinfowler.com/eaaCatalog/optimisticOfflineLock.html>
   - Pessimistic Offline Lock: <https://martinfowler.com/eaaCatalog/pessimisticOfflineLock.html>
6. **PostgreSQL Global Development Group (Official Documentation):**
   - `SELECT` — The Locking Clause (`FOR UPDATE ... SKIP LOCKED`): <https://www.postgresql.org/docs/current/sql-select.html#SQL-FOR-UPDATE-SHARE>
7. **Amazon Web Services (AWS Step Functions):**
   - Amazon States Language — States & Transitions: <https://docs.aws.amazon.com/step-functions/latest/dg/concepts-states.html>
8. **Temporal Technologies:**
   - Understanding Temporal & Durable Execution: <https://docs.temporal.io/evaluate/understanding-temporal>
