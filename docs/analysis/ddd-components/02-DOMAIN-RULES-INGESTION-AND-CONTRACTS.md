# قواعد العمل والحدود السياقية: الموصلات، الاستيعاب، والعقود الموحدة

تغطي هذه الوثيقة النطاقات الثلاثة الأولى من [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) استناداً إلى أبحاثها المرجعية:

- [SOURCE_CONNECTORS_OFFICIAL_RESEARCH_AR.md](../SOURCE_CONNECTORS_OFFICIAL_RESEARCH_AR.md)
- [INGESTION_OFFICIAL_RESEARCH_AR.md](../INGESTION_OFFICIAL_RESEARCH_AR.md)
- [CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md](../CANONICAL_CONTRACTS_OFFICIAL_RESEARCH_AR.md)

---

## 1. النطاق الفرعي الأول: مكون الموصلات (`Source Connectors — §2.1`)

- **التصنيف الاستراتيجي:** مجال داعم (`Supporting Subdomain`) — يعمل كـ **محول قائد (`Primary / Driving Adapter`)** على الحافة الخارجية و**`Channel Adapter`** (EIP).
- **الحدود السياقية:**
  - *داخل النطاق:* قراءة الرسالة الخام، التحقق التشفيري من التوقيع/الاعتماد، استخراج بيانات التعريف الأولية، تغليف الرسالة الخام، وفحص جاهزية القناة الخارجية.
  - *خارج النطاق:* فهم الدلالة الاقتصادية أو المحاسبية، التطبيع، تعديل حالة المعالجة، حفظ خرائط الربط، أو الاتصال بالمحرك المحاسبي.

### قواعد العمل والثوابت (`Business Rules — BR-CONN`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-CONN-01`** | **قراءة البايتات الخام قبل التحليل (`Raw Body First`):** يُحظر تحليل JSON أو إعادة تسلسل الحمولة قبل التحقق من التوقيع التشفيري لتجنب فشل التحقق (`Serialization Drift`). | OWASP Webhook Security / Standard Webhooks |
| **`BR-CONN-02`** | **التحقق التشفيري ثابت الزمن (`Constant-Time Verification`):** يجب مقارنة تواقيع `HMAC-SHA256` بدالة مقارنة ثابتة الزمن (`subtle.ConstantTimeCompare`) لمنع هجمات التوقيت، مع دعم `RFC 9421` و`mTLS (RFC 8705)`. | OWASP / IETF RFC 9421 & 8705 |
| **`BR-CONN-03`** | **نافذة الحداثة والفشل المغلق (`Replay Window & Fail-Closed`):** تُرفض فوراً (`400`/`401`) أي رسالة تفتقر لترويسات الأمان أو تتجاوز نافذة السماح الزمنية القياسية (3–5 دقائق) قبل وصولها إلى مكون الاستيعاب. | Standard Webhooks / OWASP |
| **`BR-CONN-04`** | **فصل المؤشر التقني عن منع التكرار المنطقي:** يحتفظ الموصل الساحب (`Pull / Batch / CDC`) بمؤشر الاستئناف التقني (`Cursor / Offset`) لقناته فقط، بينما يظل `IdempotencyKey` ومنع التكرار المالي مسؤولية حصرية لمكون الاستيعاب. | Airbyte Protocol / Kafka Connect |
| **`BR-CONN-05`** | **التغليف الخام دون تطبيع:** يُخرج الموصل `RawInboundMessage` (مستلهماً من `CloudEvents v1.0`: `source`, `external_event_id`, `external_event_type`, `raw_body`, `received_at`) دون تحويل عملات أو وحدات أو بنود. | CNCF CloudEvents v1.0 |
| **`BR-CONN-06`** | **الضغط العكسي وفحص الجاهزية المقيّد (`Backpressure & Readiness`):** عند تشبع الاستيعاب يرد الموصل بـ `429` (في Push) أو يبطئ السحب (في Pull)، وتُحكم فحوصات الجاهزية بمهل زمنية وقواطع دائرة (`Circuit Breaker`) دون استنفاد حصص المصدر. | Azure Architecture Center / Airbyte `check` |
| **`BR-CONN-07`** | **تسليم عقد الاستيعاب بعد التحقق (`Verified Inbound Handoff`):** لا يُسلَّم `connectors.RawInboundMessage` مباشرة إلى منفذ الاستيعاب؛ يحوّله حد التطبيق بعد نجاح التحقق إلى `ingestion.InboundMessage` الذي لا يحمل حقلي التوقيع والطابع الزمني. | Ports & Adapters / [ADR-002](../../ard/ADR-002.md) |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **Value Objects:** `ChannelID`, `ConnectorCursor`, `SignatureHeader`.
- **Ports & Adapters:** يُخرج الموصل `connectors.RawInboundMessage` عبر دالة قبول عامة (`connectors.AcceptFunc`)؛ ويقوم حد التطبيق بتحويله إلى `ingestion.InboundMessage` ثم استدعاء `ingestion.InboundPort`. لا يستورد إطار الموصلات حزمة الاستيعاب ولا منطق حفظ `Inbox`.
- **Go المباشر:** معالجات HTTP (`http.Handler`) أو عمال سحب (`Poller`) مبسطة تكمل التحقق عند الحافة ثم تسلم `ingestion.InboundMessage` للمنفذ بعد التحويل في حد التطبيق.

---

## 2. النطاق الفرعي الثاني: مكون الاستيعاب (`Ingestion — §2.2`)

- **التصنيف الاستراتيجي:** مجال داعم حرج (`Critical Supporting Subdomain`) — يمثل بوابة الدخول الدائمة (`Open Host Service`) ونقطة الفصل الزمني بين الاستلام والمعالجة.
- **الحدود السياقية:**
  - *داخل النطاق:* التثبيت الدائم للحمولة الأصلية وسياق الاستقبال في `Inbox`، منع التكرار الذري عند الدخول، إسناد معرفي التتبع والارتباط، وإصدار إقرار الاستلام.
  - *خارج النطاق:* التطبيع القطاعي، التحقق المحاسبي، توجيه الدفاتر، أو إعلان نجاح الترحيل المحاسبي.

### قواعد العمل والثوابت (`Business Rules — BR-ING`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-ING-01`** | **الحفظ الدائم قبل الإقرار (`Durability-Before-Ack`):** يُحظر إصدار إقرار الاستلام (`202 Accepted`) للموصل أو المصدر إلا بعد نجاح معاملة الحفظ الدائم في سجل `Inbox`؛ وإذا فشل التخزين يُرد بفشل مؤقت صريح (`503`). | EIP Guaranteed Delivery / RFC 9110 §15.3.3 |
| **`BR-ING-02`** | **دلالة الإقرار غير الملتزم بالترحيل:** يعني إقرار الاستيعاب حصراً «تم الحفظ الدائم في `Inbox` للمعالجة» ولا يعني أبداً «تم التحقق أو الترحيل المحاسبي». | IETF RFC 9110 (`202 Accepted`) |
| **`BR-ING-03`** | **التفرد الذري عند الدخول (`Atomic Check-and-Insert`):** يُمنع فصل فحص مفتاح التكرار عن الإدراج؛ يجب فرض قيد تفرد ذري في قاعدة البيانات على `(tenant_or_source_scope, idempotency_key)` لمنع `Race Conditions`. | AWS Builders' Library / IETF `Idempotency-Key` |
| **`BR-ING-04`** | **كشف تعارض الحمولة (`Payload Fingerprint Mismatch`):** تُحفظ بصمة الحمولة (`SHA-256 Digest`) مع المفتاح؛ فإذا أُعيد استخدام المفتاح نفسه مع حمولة متطابقة يُعاد الإقرار المحفوظ، وإذا اختلفت الحمولة يُرفض الطلب صراحةً (`409 Conflict`). | AWS Builders' Library / Stripe |
| **`BR-ING-05`** | **عدم قابلية الحمولة الأصلية للتعديل (`Immutable Raw Payload`):** تظل الحمولة الخام (أو مرجع `Claim-Check` للحمولات الضخمة) غير قابلة للتعديل أو الحذف أبداً لتظل مرجعاً للتدقيق و`Replay`. | Transactional Inbox / Claim-Check |
| **`BR-ING-06`** | **إسناد التتبع والارتباط عند الدخول:** يُسند لكل حدث مقبول `InternalEventID` و`CorrelationID` (مع ربط `W3C traceparent` إن وُجد) ضمن نفس معاملة الحفظ الدائم. | EIP Correlation ID / W3C Trace Context |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **Value Objects:** `IdempotencyKey`, `PayloadDigest`, `CorrelationID`, `InternalEventID`.
- **Ports & Adapters:** واجهة `InboundPort` (للداخل) ومنفذ `InboxStore` (للخارج نحو PostgreSQL). نوع المدخل الثابت هو `ingestion.InboundMessage` بعد تحقق المصدر، ولا تعتمد الحزمة على `connectors`.
- **Go المباشر:** دالة خدمة تطبيقية واحدة (`Ingest(ctx, InboundMessage) (IngestionReceipt, error)`) تنفذ التجزئة، توليد المعرفات، واستدعاء `InboxStore.SaveAtomic`.

---

## 3. النطاق الرئيسي الثالث: مكون العقود الموحدة (`Canonical Contracts — §2.3`)

- **التصنيف الاستراتيجي:** **مجال أساسي (`Core Domain — Published Language`)** — نواة اللغة المشتركة للطبقة بأكملها.
- **الحدود السياقية:**
  - *داخل النطاق:* غلاف الحدث الموحد (`EventEnvelope`)، النموذج الاقتصادي الموحد (`EconomicEvent`)، كائن القيمة `Money`، سياسة الإصدارات (`Versioning`)، وتعريف آلة الحالة المحدودة لدورة الحياة.
  - *خارج النطاق:* قواعد التشغيل الخاصة بمصدر معين، تفاصيل التخزين، منطق التنفيذ، أو عقود المحرك المحاسبي الداخلية والخارجية.

### قواعد العمل والثوابت (`Business Rules — BR-CC`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-CC-01`** | **قاعدة الاعتماد الصفرية (`Zero-Dependency Kernel`):** يُحظر على حزمة العقود الموحدة استيراد أي مكون آخر في الطبقة، أو قواعد البيانات، أو `accountant_engine`؛ جميع المكونات الأخرى هي التي تعتمد عليها للداخل. | Clean Architecture / SPEC §3 |
| **`BR-CC-02`** | **فصل الأزمنة الثلاثة (`Tri-Temporal Separation`):** يجب أن يحمل كل غلاف حدث ثلاثة حقول زمنية مستقلة بصيغة `RFC 3339`: `OccurredAt` (وقت النشاط)، `EffectiveAt` (السريان الاقتصادي/المحاسبي)، و`ReceivedAt` (التثبيت في `Inbox`). | Martin Fowler Bitemporal History / CloudEvents |
| **`BR-CC-03`** | **الحظر المطلق للأرقام العائمة الثنائية (`No float32 / float64`):** يُحظر استخدام الفاصلة العائمة لأي مبلغ أو سعر أو ضريبة أو خصم أو كمية؛ يُستخدم حصراً كائن القيمة `Money` (`decimal.Decimal` + رمز عملة `ISO 4217`). | Martin Fowler Money Pattern / ISO 4217 |
| **`BR-CC-04`** | **مراعاة المنازل العشرية للعملات (`ISO 4217 Minor Units`):** يجب احترام مقياس العملة الرسمي (0 لـ `JPY`، 2 لـ `SAR/USD/EUR`، 3 لـ `KWD/BHD/OMR/JOD`) عند تمثيل المبالغ النهائية. | SIX Group ISO 4217 |
| **`BR-CC-05`** | **تقييس وحدات القياس والنموذج الاقتصادي:** تعتمد وحدات القياس على رموز `UN/ECE Rec. 20` (مثل `C62`, `KGM`, `MTR`)، وتُبنى عناصر المستند والأطراف والبنود والخصومات والضرائب والإجماليات على مفاهيم `OASIS UBL 2.3`. | OASIS UBL 2.3 / UN/ECE Rec. 20 |
| **`BR-CC-06`** | **حوكمة الإصدارات والتوافق العابر (`SemVer & Transitive Compatibility`):** يُمنع كسر التوافق الخلفي (`Breaking Change`) دون رفع الإصدار الرئيسي (`MAJOR`)، مع اشتراط `BACKWARD_TRANSITIVE` أو `Tolerant Reader` لدعم إعادة تشغيل أحداث `Inbox`/`DLQ` التاريخية. | SemVer 2.0.0 / Confluent Schema Registry |
| **`BR-CC-07`** | **فصل تعريف آلة الحالة عن تنفيذها:** تملك العقود الموحدة تعريف الحالات المسموح بها وجدول الانتقالات القانونية كمرجع صوري ثابت، بينما ينفذها مكون `Lifecycle Orchestration`. | Finite State Machine / SPEC §2.3 & §2.7 |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **Value Objects (جوهر المكون):** `Money` (مع عمليات `Add`, `Sub`, `Allocate` ومنع خلط العملات)، `EventEnvelope`, `EconomicEvent`, `EventStatus`.
- **State Machine Spec:** ثوابت `EventStatus` ودالة/جدول `AllowedTransitions`.
- **Go المباشر:** هياكل `struct` نقية قابلة للتسلسل في JSON مع توابع تحقق خفيفة على `Money` والغلاف.
