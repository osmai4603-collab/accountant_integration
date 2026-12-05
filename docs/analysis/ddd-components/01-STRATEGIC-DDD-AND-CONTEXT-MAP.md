# التصميم الاستراتيجي وخريطة السياقات (`Strategic DDD & Context Map`)

- **المرجع النظري:** [ddd-study-ar.md — القسم 3 (التصميم الاستراتيجي)](../../references/ddd-study-ar.md#3-التصميم-الاستراتيجي-strategic-design)
- **المواصفة المرجعية:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)
- **التحليل التكاملي:** [INTEGRATION_AND_ENGINE_ANALYSIS_AR.md](../../archive/analysis/INTEGRATION_AND_ENGINE_ANALYSIS_AR.md)

---

## 1. مساحة المشكلة (`Problem Space`): تصنيف المجالات الفرعية

وفق منهجية إيفانز في [ddd-study-ar.md](../../references/ddd-study-ar.md#32-المجالات-الفرعية-subdomains--مساحة-المشكلة)، لا تتساوى أجزاء النظام في قيمتها التنافسية أو تعقيدها. يوضح الجدول الآتي تصنيف المكونات العشرة لطبقة `accountant_integration` في مساحة المشكلة:

| المجال الفرعي / المكون | التصنيف الاستراتيجي | الميزة التنافسية والتعقيد | استراتيجية الاستثمار والتنفيذ |
| :--- | :---: | :--- | :--- |
| **العقود الموحدة (`Canonical Contracts`)** | **أساسي (`Core`)** | عالية — يثبت اللغة المشتركة (`Published Language`) والدقة المالية والأزمنة الثلاثة وآلة الحالة. | استثمار أقصى: نواة صفرية التبعيات (`Zero-Dependency`) وكائنات قيمة صارمة. |
| **التطبيع (`Normalization`)** | **أساسي (`Core`)** | عالية — يعزل تنوع الأنظمة القطاعية ($N \to 1$) دون فقدان الدلالة أو الأصل. | محوّلات حتمية عديمة الحالة مفهرسة بالإصدار (`ACL` داخلي). |
| **التحقق (`Validation`)** | **أساسي (`Core`)** | عالية — يفرض ثوابت الاتزان الاقتصادي (`EN 16931`) ويكشف الأخطاء في تمريرة واحدة. | قواعد تحقق حتمية بنمط `Notification Pattern` دون ملامسة المحرك. |
| **الهوية والتوجيه والربط (`Identity, Routing & Mapping`)** | **أساسي (`Core`)** | عالية — يمنع `BOLA`، ويدير خرائط العبور المؤرخة (`Bitemporal Crosswalk`) وتثبيت النسخة. | تحقق صارم من السياق المؤسسي وتثبيت بصمة الخريطة لكل حدث. |
| **تنسيق دورة الحياة (`Lifecycle Orchestration`)** | **أساسي (`Core`)** | عالية — يقود التدفق، يفرض `Sequential Convoy`، ويضبط آلة الحالة بالنتيجة المؤكدة فقط. | `Process Manager` مع `SKIP LOCKED` + `Lease` + `Fencing Token` + `CAS`. |
| **منفذ ومحول المحرك (`Engine Port + Gateway ACL`)** | **أساسي (`Core`)** | عالية جداً — عقد إرسال مجرد يفصل حزم التطبيق عن `accountant_engine` (`In-Process SDK` + `JournalDraft`). | واجهات مستقرة في `engine/port` ومحول ACL وحيد في `engine/gateway` يصنف الردود ويدعم `Read-Before-Retry`. |
| **الاستيعاب (`Ingestion`)** | **داعم (`Supporting`)** | متوسطة — يضمن `Durability-Before-Ack` ومنع التكرار الذري في `Inbox`. | تنفيذ موثوق ومباشر في PostgreSQL (`ACID` + قيد تفرد ذري). |
| **الاعتمادية والاسترداد (`Reliability & Recovery`)** | **داعم (`Supporting`)** | متوسطة — يدير `Retry` و`DLQ` و`Check-Before-Replay` و`Transactional Outbox`. | سياسات منضبطة ومباشرة في Go دون بناء محرك سير عمل عام معقد. |
| **الموصلات (`Source Connectors`)** | **داعم (`Supporting`)** | متوسطة/منخفضة — محولات قنوات (`Push/Pull/Batch/CDC`) تفصل البروتوكول عن الاستيعاب. | محولات خفيفة (`Driving Adapters`) تتحقق من التوقيع وتغلف الحمولة الخام. |
| **المطابقة والتحكم الإداري (`Reconciliation & Control`)** | **داعم (`Supporting`)** | متوسطة — رقابة كاشفة ثلاثية الأطراف (`3-Way Reconciliation`) ولوحة تحكم معزولة. | استعلامات تقارير وتدقيق `Control Plane` مفصولة عن `Data Plane`. |
| **الأمن القياسي والتتبع والتراجع الزمني** | **عام (`Generic`)** | قياسية — `HMAC-SHA256`, `W3C Trace Context`, `RFC 9457`, `Full Jitter`, `RBAC`. | استخدام مكتبات ومعايير جاهزة دون اختراع خوارزميات خاصة. |

---

## 2. مساحة الحل (`Solution Space`): السياقات المحدودة (`Bounded Contexts`)

على المستوى الكلي (`Macro Level`)، تقف طبقة **`accountant_integration` بوصفها سياقاً محدوداً مستقلاً (`Bounded Context`)** يفصل بين عالمين مختلفين تماماً في اللغة والدلالة:

1. **الأنظمة القطاعية الخارجية (`External Sector Systems` — Upstream):** تتحدث لغة تشغيلية قطاعية (نقاط بيع، متاجر إلكترونية، فواتير تجارية، طلبات، مرتجعات).
2. **طبقة التكامل المحاسبي (`accountant_integration` — Middle Bounded Context):** تتحدث لغة **الحدث الاقتصادي الموحد (`Canonical Economic Event`)** ودورة حياته من الاستيعاب حتى تأكيد التسليم.
3. **المحرك المحاسبي (`accountant_engine` — Downstream):** يتحدث لغة **القيود المحاسبية (`JournalEntry / JournalDraft`)، شجرة الحسابات، الفترات المحاسبية، وميزان المراجعة**.

### التقسيم الداخلي كـ `Modular Monolith` (السياقات الفرعية المنطقية)

استناداً إلى قاعدة مايكروسوفت في [ddd-study-ar.md (§5.2)](../../references/ddd-study-ar.md#52-قاعدة-مايكروسوفت-لحدود-الخدمات-modular-monolith--microservices)، يُبنى المشروع كـ **Modular Monolith** مقسم إلى **6 وحدات سياقية متماسكة** تغطي المكونات العشرة، مع عزل صارم للحدود:

1. **سياق الاستقبال والحافة (`Inbound Edge & Ingestion Context`):** يضم `Source Connectors (§2.1)` و`Ingestion (§2.2)`.
2. **نواة العقود الموحدة (`Canonical Contracts Kernel`):** يضم `Canonical Contracts (§2.3)` — لغة مشتركة/منشورة داخلية بلا أي تبعيات خارجية.
3. **سياق التأهيل الاقتصادي والربط (`Economic Preparation & Mapping Context`):** يضم `Normalization (§2.4)` و`Validation (§2.5)` و`Identity, Routing & Mapping (§2.6)`.
4. **سياق التنسيق والاعتمادية (`Orchestration & Reliability Context`):** يضم `Lifecycle Orchestration (§2.7)` و`Reliability & Recovery (§2.9)`.
5. **سياق بوابة المحرك (`Engine Gateway ACL Context`):** يضم `Engine Gateway (§2.8)` — الحد الوحيد المسموح له باستيراد `accountant_engine/pkg/sdk`.
6. **سياق الرقابة والتحكم الإداري (`Governance & Control Plane Context`):** يضم `Reconciliation, Security & Control (§2.10)`.

---

## 3. خريطة السياقات (`Context Map`) وأنماط التكامل

يوضّح المخطط الآتي العلاقات الاستراتيجية (Upstream/Downstream) وأنماط التكامل الثمانية المعتمدة في DDD لحماية كلٍّ من مجال التكامل والمحرك المحاسبي:

```mermaid
flowchart LR
    EXT["الأنظمة القطاعية الخارجية<br/>(POS / E-Commerce / ERP)<br/>[Upstream]"]
    
    subgraph INT ["سياق التكامل المحاسبي — accountant_integration (Modular Monolith)"]
        direction LR
        CONN["1. الموصلات<br/>(Source Connectors)<br/>[Driving Adapter]"]
        ING["2. الاستيعاب<br/>(Ingestion Inbox)<br/>[OHS + PL]"]
        CC["3. العقود الموحدة<br/>(Canonical Contracts)<br/>[Published Language / Kernel]"]
        NORM["4. التطبيع<br/>(Normalization)<br/>[Inbound ACL]"]
        VAL["5. التحقق<br/>(Validation)"]
        IRM["6. الهوية والتوجيه والربط<br/>(Identity, Routing & Mapping)"]
        ORCH["7. تنسيق دورة الحياة<br/>(Lifecycle Orchestration)<br/>[Process Manager]"]
        REL["9. الاعتمادية والاسترداد<br/>(Reliability & Recovery)<br/>[Retry / DLQ / Outbox]"]
        GW["8. بوابة المحرك<br/>(Engine Gateway)<br/>[Outbound ACL]"]
        GOV["10. المطابقة والأمن والتحكم<br/>(Control Plane)"]
    end

    ENG["المحرك المحاسبي<br/>accountant_engine (sdk.Engine)<br/>[Downstream / In-Process]"]

    EXT -->|"Push / Pull / Batch / CDC<br/>(Raw Payload)"| CONN
    CONN -->|"ingestion.InboundMessage<br/>(بعد تحقق المصدر)"| ING
    ING -->|"Inbox Event (RECEIVED)"| ORCH
    ORCH -->|"1. Translate"| NORM
    ORCH -->|"2. Validate"| VAL
    ORCH -->|"3. Resolve & Map"| IRM
    ORCH -->|"4. Dispatch / Inquiry"| GW
    GW <-->|"ACL: JournalDraft + Principal<br/>& NormalizedOutcome"| ENG
    ORCH <-->|"Faults / Retry / DLQ / Outbox"| REL
    REL -->|"Signed Webhook (Outbox)"| EXT
    GOV -.->|"3-Way Recon / Audit / Replay<br/>(Control Plane)"| ORCH
    GOV -.->|"Manage Config & Mappings"| IRM
    GOV -.-x|"Separate Ways:<br/>ممنوع تعديل سياسات المحرك أو قيوده"| ENG
    CC -.->|"Zero-Dependency PL"| NORM
    CC -.->|"Zero-Dependency PL"| VAL
    CC -.->|"Zero-Dependency PL"| IRM
    CC -.->|"Zero-Dependency PL"| ORCH
    CC -.->|"Zero-Dependency PL"| GW
```

### مصفوفة أنماط خريطة السياقات (`Context Mapping Patterns`)

| العلاقة (Upstream $\to$ Downstream) | نمط التكامل المعتمد | المبرر الاستراتيجي |
| :--- | :--- | :--- |
| **الأنظمة القطاعية $\to$ الموصلات والتطبيع** | **Anti-Corruption Layer (ACL)** | الأنظمة الخارجية تمتلك هياكل ومصطلحات قطاعية متباينة؛ يحمي `Source Connectors` الحافة تقنياً، ويحمي `Normalization` النموذج الاقتصادي دلالياً عبر ترجمة الحقول والعملات والوحدات إلى `Canonical Contracts`. |
| **الموصلات $\to$ الاستيعاب (`Ingestion`)** | **Open Host Service (OHS) + Published Language (PL)** | يوفّر `Ingestion` منفذاً موحداً (`Inbound Port`) وعقد `ingestion.InboundMessage` ثابتاً يقبل من جميع أنواع الموصلات (`Webhook / Poll / Batch / CDC`) بعد نجاح التحقق من المصدر. يبقى `connectors.RawInboundMessage` ملكاً للموصلات عند الحافة، ويتم التحويل بين العقدين في حد التطبيق فقط. |
| **العقود الموحدة $\to$ مكونات المعالجة (4–8)** | **Published Language (PL) / Shared Contract Kernel** | تمثل `Canonical Contracts` اللغة المنشورة الداخلية الوحيدة، مع **قاعدة اعتماد صفرية (`Zero-Dependency`)** تمنع اعتمادها على أي مكون آخر أو على المحرك. |
| **التنسيق / الهوية والربط $\to$ منفذ المحرك (`Engine Port`) $\to$ محول البوابة** | **Ports & Adapters + Anti-Corruption Layer (ACL)** | يملك `internal/engine/port` عقد الإرسال المستقل (`EngineCommand`, `DraftLine`, `EngineResult` والحالات والواجهات)، ولا يستورد SDK أو تخزين المحرك. تعتمد حزم التطبيق على المنفذ؛ وحده محول `internal/engine/gateway` يترجم العقد إلى `sdk.Engine` و`JournalDraft` و`types.CompanyID` و`application.Principal` ويطبّع أخطاء SDK. |
| **بوابة المحرك $\to$ المحرك المحاسبي (`accountant_engine`)** | **Customer-Supplier / Conformist-at-Edge** | المحرك هو المزود الرسمي للحقيقة المحاسبية (`System of Record`) ويُستدعى داخل العملية (`In-Process Library`). تمتنع البوابة عن استيراد `internal/*` وتلتزم بعقد `pkg/sdk` و`pkg/spi` فقط. |
| **المطابقة والتحكم الإداري $\leftrightarrow$ مسار المعالجة** | **Separate Ways (Data Plane vs. Control Plane)** | تفصل لوحة التحكم الإداري (`Control Plane`) عن تدفق الأحداث اليومي (`Data Plane`)؛ وتُمنع تماماً من الاتصال المباشر بالمحرك لتعديل سياساته أو تعديل أي قيد مرحّل. |
| **الاعتمادية (`Outbox`) $\to$ الأنظمة القطاعية** | **Open Host Service (OHS) + Published Language** | تصدر إشعارات الحالة للأنظمة الطالبة بصيغة موحدة موقّعة عبر جدول `Outbox` المعاملاتي مع معرف منع تكرار. |

> **حد ملكية عقد الاستقبال:** `connectors.RawInboundMessage` مملوك لمكون الموصلات ويحمل سياق التحقق عند الحافة، بينما `ingestion.InboundMessage` مملوك لمكون الاستيعاب ويحمل المدخل الثابت بعد التحقق. التحويل مسؤولية حد التطبيق (`cmd/api` و`cmd/worker`)، ولا تستورد حزمة الاستيعاب حزمة الموصلات. القرار موثق في [ADR-002](../../ard/ADR-002.md).

---

## 4. مخطط المكونات واتجاه الاعتماديات (`Component & Dependency Architecture`)

تتبع الطبقة قاعدة **الاعتماد نحو الداخل (`Dependency Rule`)** في العمارة السداسية (`Hexagonal Architecture`):

```mermaid
flowchart TB
    subgraph CP ["طبقة التحكم الإداري والرقابة (Control Plane)"]
        SEC["الأمن والعزل والتدقيق<br/>Security & Append-Only Audit"]
        RECON["المطابقة ثلاثية الأطراف<br/>3-Way Reconciliation"]
        CTRL["التحكم الإداري<br/>Admin Control API"]
    end

    subgraph DP ["طبقة معالجة الأحداث (Data Plane)"]
        WK["تركيب العامل (cmd/worker)"]
        AD_IN["محولات الدخول (Driving Adapters)<br/>Webhooks / Pollers / Batch / CDC"]
        ING["الاستيعاب الدائم (Inbox + Idempotency)"]
        ORCH["منسق دورة الحياة (State Machine + Convoy)"]
        PIPE["أنبوب التأهيل: Normalization -> Validation -> Identity & Mapping"]
        REL["الاعتمادية (Retry / DLQ / Replay / Outbox)"]
        GW["بوابة المحرك (ACL Adapter -> sdk.Engine)"]
    end

    subgraph KERNEL ["العقود المجردة (Domain Contracts & Engine Port)"]
        CC["العقود الموحدة: Money, EventEnvelope, EconomicEvent, Lifecycle FSM"]
        EP["منفذ إرسال المحرك: EngineCommand, DraftLine, EngineResult, Gateways"]
    end

    subgraph INFRA ["محولات البنية التحتية (Driven Adapters)"]
        PG_INT[("Integration PostgreSQL<br/>Inbox / Outbox / DLQ / Mappings")]
        ENG_SDK["accountant_engine (In-Process sdk.Engine)<br/>+ Engine PostgreSQL (RLS)"]
    end

    AD_IN --> ING
    ING --> ORCH
    ORCH --> PIPE
    ORCH --> REL
    ORCH -. "يعتمد على العقد" .-> EP
    PIPE --> CC
    PIPE --> EP
    ORCH --> CC
    REL -. "يعتمد على العقد" .-> EP
    PG_INT -. "يعتمد على العقد" .-> EP
    GW -. "ينفذ الواجهات" .-> EP
    GW --> ENG_SDK
    WK --> ORCH
    WK --> GW
    ING --> PG_INT
    ORCH --> PG_INT
    REL --> PG_INT
    CP --> SEC
    CTRL --> PG_INT
    RECON --> PG_INT
```

---

## 5. قاموس اللغة المشتركة (`Ubiquitous Language`)

يُلزَم كل مطور ومحلل ووثيقة باستخدام المصطلحات الآتية **حرفياً** في النقاشات والوثائق وشيفرة Go دون ترجمة وسطية أو خلط دلالي:

| المصطلح العربي | المصطلح الإنجليزي المعتمد | الدلالة الدقيقة في السياق المحدود | المقابل في شيفرة Go |
| :--- | :--- | :--- | :--- |
| **غلاف الاستقبال الخام** | `Raw Inbound Message` | الرسالة الخام كما وردت من القناة الخارجية مع سياق التحقق عند الحافة (`Timestamp` و`Signature`) قبل أي تطبيع أو تحويل. | `connectors.RawInboundMessage` |
| **مدخل الاستيعاب** | `Ingestion Inbound Message` | المدخل الثابت لمنفذ الاستيعاب بعد نجاح تحقق المصدر، ويحمل الحمولة والتتبع ووقت الاستلام فقط. | `ingestion.InboundMessage` |
| **غلاف الحدث الموحد** | `Event Envelope` | غلاف السياق الموحد الحاوي للهوية، والأزمنة الثلاثة، وإصدار العقد، ومفتاح التكرار. | `contracts.EventEnvelope` |
| **الحدث الاقتصادي الموحد** | `Canonical Economic Event` | التمثيل الاقتصادي المحايد قطاعياً (أطراف، مستندات، بنود، ضرائب، خصومات، إجماليات) قبل الترجمة المحاسبية. | `contracts.EconomicEvent` |
| **الأزمنة الثلاثة** | `Tri-Temporal Semantics` | فصل `OccurredAt` (وقوع النشاط) عن `EffectiveAt` (السريان الاقتصادي) عن `ReceivedAt` (الحفظ في Inbox). | `OccurredAt`, `EffectiveAt`, `ReceivedAt` |
| **النقود الدقيقة** | `Money` | كائن قيمة يجمع مبلغاً عشرياً دقيقاً (`decimal.Decimal`) مع رمز عملة `ISO 4217` (يُمنع `float64`). | `contracts.Money` |
| **صندوق الوارد الدائم** | `Durable Inbox` | السجل الدائم الذري للحدث الوارد الذي يسبق إقرار الاستلام (`202 Accepted`). | `inbox_events` / `ingestion.InboxStore` |
| **مفتاح عدم التكرار** | `Idempotency Key` | مفتاح حتمي مقيد بنطاق المصدر/الشركة يمنع تكرار السجل عند الاستقبال وتكرار الأثر عند المحرك. | `IdempotencyKey` |
| **السياق المؤسسي المعتمد** | `Verified Tenant Context` | الثلاثي `(TenantID, CompanyID, LedgerID)` المحلول من إعدادات ربط موثوقة لا من حمولة المصدر. | `identity.TenantContext` |
| **بطاقة التوجيه** | `Routing Slip` | مسار المعالجة التشغيلي المحدد لنوع الحدث والقطاع دون منطق محاسبي. | `routing.ProcessingRoute` |
| **ربط العبور المؤرخ** | `Effective-Dated Crosswalk` | ترجمة معرف خارجي إلى كيان معتمد وفق تاريخ `EffectiveAt` مع تثبيت نسخة الخريطة. | `mapping.AppliedSnapshot` |
| **القافلة المتسلسلة** | `Sequential Convoy` | فرض الترتيب التسلسلي على مستوى `(TenantID, CompanyID, OrderingKey)` مع توازي بقية الشركات. | `contracts.OrderingKey` |
| **رمز التسييج** | `Fencing Token` | رقم رتيب متزايد يُمنح مع عقد الحجز (`Lease`) لمنع العامل المتأخر من إفساد الحالة. | `orchestration.FencingToken` |
| **التصنيف الثلاثي للنتيجة** | `Three-Way Outcome` | تصنيف رد المحرك حصراً إلى: نجاح مؤكد، رفض محاسبي نهائي، عطل مؤقت، أو نتيجة مجهولة. | `port.SubmissionStatus` |
| **التحقق قبل إعادة التشغيل** | `Check-Before-Replay` | استعلام حالة المحرك بمفتاح التكرار قبل السماح بأي إعادة إرسال لحدث متعثر أو منقطع. | `port.EngineGateway.GetStatus` |
| **طابور العزل** | `Dead Letter Queue (DLQ)` | سجل دائم للأحداث الفاشلة نهائياً أو السامة مع سبب العزل وسجل المحاولات دون حذف صامت. | `dead_letter_events` |
| **سجل الصادر المعاملاتي** | `Transactional Outbox` | جدول إشعارات صادر يُكتب في نفس معاملة تحديث الحالة لضمان عدم فقدان الإشعارات. | `outbox_messages` |
