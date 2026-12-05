# قواعد العمل والحدود السياقية: نواة المعالجة والتنسيق (`Core Domain`)

تغطي هذه الوثيقة النطاقات الأساسية الأربعة في قلب طبقة التكامل (`Core Domain`) وفق [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) وأبحاثها المرجعية:

- [NORMALIZATION_OFFICIAL_RESEARCH_AR.md](../NORMALIZATION_OFFICIAL_RESEARCH_AR.md)
- [VALIDATION_OFFICIAL_RESEARCH_AR.md](../VALIDATION_OFFICIAL_RESEARCH_AR.md)
- [IDENTITY_ROUTING_AND_MAPPING_OFFICIAL_RESEARCH_AR.md](../IDENTITY_ROUTING_AND_MAPPING_OFFICIAL_RESEARCH_AR.md)
- [LIFECYCLE_ORCHESTRATION_OFFICIAL_RESEARCH_AR.md](../LIFECYCLE_ORCHESTRATION_OFFICIAL_RESEARCH_AR.md)

---

## 1. النطاق الرئيسي الرابع: مكون التطبيع (`Normalization — §2.4`)

- **التصنيف الاستراتيجي:** **مجال أساسي (`Core Domain`)** — يعمل كـ **`Inbound Anti-Corruption Layer (ACL)`** دلالي و**`Message Translator`** (EIP).
- **الحدود السياقية:**
  - *داخل النطاق:* اختيار المحوّل المناسب بالإصدار، ترجمة هياكل المصدر وتسمياته، توحيد العملات والوحدات والكميات، وإنتاج `EconomicEvent` مع حفظ سلسلة الأنساب (`Provenance`).
  - *خارج النطاق:* الاتصال بالأنظمة الخارجية (مسؤولية الموصل)، فحص صلاحيات الشركة أو الدفتر، تعديل الحمولة الأصلية، أو تطبيق سياسات محاسبية.

### قواعد العمل والثوابت (`Business Rules — BR-NORM`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-NORM-01`** | **الاختيار الحتمي للمحوّل (`TransformerKey`):** يُختار المحوّل حتمياً بثلاثية `(source_system, external_event_type, source_contract_version)`؛ ولا يجوز التعديل الموضعي لمحوّل قديم عند حدوث تغيير كاسر، بل يُنشأ إصدار محوّل جديد. | CloudEvents / Schema Registry |
| **`BR-NORM-02`** | **الفشل الصريح عند غياب المحوّل (`Fail-Fast`):** إذا غاب المحوّل أو كان إصدار عقد المصدر غير مدعوم، يُمنع التخمين أو إسقاط الحقول صمتاً؛ يجب الفشل الصريح وإرجاع `MISSING_TRANSFORMER` أو `UNSUPPORTED_CONTRACT_VERSION` للمنسق. | EIP Invalid Message Channel |
| **`BR-NORM-03`** | **تحويل عديم الحالة ومقروء فقط للأصل (`Stateless & Immutable Source`):** يعمل التطبيع على الحمولة المستلمة في `Inbox` دون أي اتصال شبكي بالمصدر، ودون تعديل الحمولة الخام الأصلية. | Pipes & Filters / W3C PROV-DM |
| **`BR-NORM-04`** | **تثبيت الأنساب المرجعية (`Provenance Lineage`):** يجب أن يحمل كل `EconomicEvent` ناتجاً مرجع الأصل (`raw_event_id`, `correlation_id`, `transformer_id`, `transformer_version`, `source_contract_version`). | W3C PROV-DM / OpenLineage |
| **`BR-NORM-05`** | **التوحيد المالي والكمي الدقيق:** تحويل جميع المبالغ إلى `Money` (`decimal.Decimal` + `ISO 4217`) مع مراعاة `Minor Unit Exponent`، وتوحيد الوحدات إلى `UN/ECE Rec. 20` دون تمرير أي `float`. | Fowler Money / ISO 4217 / UN/ECE |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **Value Objects:** `TransformerKey`, `ProvenanceMetadata`.
- **Ports & Adapters:** واجهة `Normalizer` + سجل محوّلات (`TransformerRegistry`).
- **Go المباشر:** دوال تحويل نقية (`Pure Functions`) لكل `(source, type, version)` يسهل اختبارها بـ Unit Tests حتمية.

---

## 2. النطاق الرئيسي الخامس: مكون التحقق (`Validation — §2.5`)

- **التصنيف الاستراتيجي:** **مجال أساسي (`Core Domain`)** — مرشح تحقق عديم الحالة (`Stateless Economic Integrity Filter`).
- **الحدود السياقية:**
  - *داخل النطاق:* التحقق الشكلي من المخطط، التحقق الحسابي والمنطقي (البنود، الضرائب، الخصومات، الإجماليات)، منطقية الكميات والأسعار والعملات، وقواعد الاتساق القطاعية.
  - *خارج النطاق:* فحص أرصدة الحسابات، حالة الفترات المحاسبية، قواعد الترحيل المحاسبي، تعديل الحمولة الأصلية، أو الوصول للمحرك.

### قواعد العمل والثوابت (`Business Rules — BR-VAL`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-VAL-01`** | **التحقق التركيبي قبل الدلالي (`Syntactic First, Semantic Second`):** لا تبدأ القواعد الحسابية والدلالية إلا بعد نجاح التحقق الشكلي ومطابقة المخطط المرتبط بإصدار العقد المعلن (`Version-Pinned Schema`). | OWASP Input Validation / JSON Schema |
| **`BR-VAL-02`** | **الاكتفاء الذاتي للحدث (`Self-Contained Validation`):** تُقيَّم كل القواعد بالاعتماد على `EconomicEvent` وقواعد المجال الاقتصادي الثابتة فقط، ويُحظر الاستعلام عن أرصدة الحسابات أو إغلاق الفترات في المحرك. | DDD Bounded Context |
| **`BR-VAL-03`** | **ثوابت الاتزان الاقتصادي القياسية:** فرض معادلات الاتزان (`BR-CO-10/13/14/15`): تساوي مجموع صافي البنود مع `Subtotal`، واتزان `TaxExclusive` و`TaxInclusive` و`PayableAmount` مع حد تسامح تقريب صريح وموثق فقط. | OASIS UBL 2.3 / EN 16931 |
| **`BR-VAL-04`** | **حظر التصحيح الصامت (`No Silent Coercion`):** إذا اختل توازن الإجماليات أو الضرائب، يُمنع «إصلاح» الأرقام تلقائياً؛ بل يُرفض الحدث وتُشخّص الفجوة دون تعديل الحمولة الأصلية. | EN 16931 / Audit Integrity |
| **`BR-VAL-05`** | **تجميع الأخطاء في تمريرة واحدة (`Notification Pattern`):** يُحظر التوقف عند أول خطأ؛ يجمع التحقق كل الأخطاء في تقرير تشخيصي واحد وفق `RFC 9457` + `JSON Pointer (RFC 6901)` مع حجب الـ `PII`. | Martin Fowler Notification Pattern / RFC 9457 |
| **`BR-VAL-06`** | **الرفض النهائي غير القابل لإعادة المحاولة (`Non-Retryable`):** تُصنّف جميع أخطاء التحقق (`SCHEMA_VIOLATION`, `ARITHMETIC_INCONSISTENCY`, `SEMANTIC_OR_CURRENCY_ERROR`, `SECTORAL_RULE_VIOLATION`) كأخطاء نهائية تُعزل فوراً لمنع `Poison Messages`. | EIP Invalid Message Channel |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **Value Objects:** `ValidationReport`, `ValidationIssue` (`Code`, `Category`, `Pointer`, `Detail`).
- **Ports & Adapters:** واجهة `Validator` (`Validate(ctx, EconomicEvent) ValidationReport`).
- **Go المباشر:** قائمة دوال قواعد حتمية (`RuleFunc`) تمر على الحدث وتُضيف إلى شريحة `[]ValidationIssue`.

---

## 3. النطاق الرئيسي السادس: مكون الهوية والتوجيه والربط (`Identity, Routing & Mapping — §2.6`)

- **التصنيف الاستراتيجي:** **مجال أساسي (`Core Domain`)** — حارس العزل المؤسسي (`Zero Trust / Anti-BOLA`)، وموجّه المسارات (`Content-Based Router / Routing Slip`)، ومُثري الخرائط المؤرخة (`Effective-Dated Crosswalk`).
- **الحدود السياقية:**
  - *داخل النطاق:* حل `(TenantID, CompanyID, LedgerID)` من إعدادات ربط موثوقة، التحقق من أهلية المصدر، اختيار مسار المعالجة، وترجمة المعرفات والأبعاد وفق إصدار خريطة مؤرخ وتثبيت نسخته.
  - *خارج النطاق:* قبول معرفات الشركة/الدفتر من حمولة المصدر دون تحقق، تعديل الخرائط بأثر رجعي دون إصدار جديد، أو إنشاء سياسات محاسبية بديلة.

### قواعد العمل والثوابت (`Business Rules — BR-IRM`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-IRM-01`** | **منع `BOLA` وعزل المستأجرين (`Server-Side Context Resolution`):** يُحظر قبول `tenant_id` أو `company_id` أو `ledger_id` من حمولة المصدر دون تحقق؛ يجب حلها والتحقق من أهلية `authenticated_source_id` عبر إعدادات ربط موثوقة (`Control-Plane Binding Store`). | OWASP API1:2023 (BOLA) / NIST SP 800-207 |
| **`BR-IRM-02`** | **التوجيه بدون منطق محاسبي (`Routing Slip`):** يختار المكون مسار المعالجة التشغيلي لنوع الحدث والقطاع (مثل `JournalDraft` مع أبعاد أو تسوية مجمعة) دون تضمين قواعد محاسبية. | EIP Content-Based Router / Routing Slip |
| **`BR-IRM-03`** | **الربط المؤرخ (`Effective-Dated Mapping`):** تُحل جميع معرفات الأصناف والفروع والأطراف والأبعاد وفق **تاريخ السريان الاقتصادي (`EffectiveAt`)** للحدث (`effective_from <= EffectiveAt < effective_to`)، وليس وقت الاستلام. | Martin Fowler Effectivity / Bitemporal |
| **`BR-IRM-04`** | **عدم الغموض والفشل الصريح (`Fail-Fast on Missing/Ambiguous Map`):** يجب أن يكون الربط أحادياً وحتمياً؛ عند غياب الخريطة أو تعددها الغامض يُرفض الحدث فوراً (`UNMAPPED_ENTITY_IDENTIFIER` / `AMBIGUOUS_MAPPING`) دون تخمين. | ISO 8000 / DAMA-DMBOK Crosswalk |
| **`BR-IRM-05`** | **منع التعديل الموضعي وتثبيت النسخة (`Mapping Snapshot Pinning`):** يُمنع تعديل خريطة معتمدة موضعياً (يُنشأ إصدار جديد مؤرخ)، وتُثبت نسخة الخريطة المستخدمة (`applied_mapping_versions`) مع كل معالجة لضمان قابلية التكرار والتدقيق. | Bitemporal History / W3C PROV-DM |
| **`BR-IRM-06`** | **تجهيز مدخلات `JournalDraft` لـ `accountant_engine`:** نظراً لأن مسار `AccountingEvent` المجرد في المحرك يرفض `Dimensions` والعملات الأجنبية، تتولى طبقة الربط تجهيز المعرفات المعتمدة (`AccountID`, `JournalID`, `PartnerID`, `CostCenterID`, `ProjectID`, `SegmentID`, `BusinessUnitID`) لتسليمها إلى `EngineGateway` عبر مسار `JournalDraft`. | [INTEGRATION_AND_ENGINE_ANALYSIS_AR.md](../../archive/analysis/INTEGRATION_AND_ENGINE_ANALYSIS_AR.md) |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **Value Objects:** `TenantContext` (`TenantID`, `CompanyID` كـ `uuid.UUID`, `LedgerID`), `ProcessingRoute`, `MappingSnapshot` (`MappingSetID`, `Version`, `ResolvedAt`), `MappedEvent`.
- **Ports & Adapters:** منافذ `IdentityResolver`, `RouteSelector`, `MappingStore`.

---

## 4. النطاق الرئيسي السابع: مكون تنسيق دورة الحياة (`Lifecycle Orchestration — §2.7`)

- **التصنيف الاستراتيجي:** **مجال أساسي (`Core Domain`)** — المنسق المركزي (`Process Manager / Saga Orchestrator`) الذي يفرض **آلة الحالة المحدودة (`FSM`)**، و**القافلة المتسلسلة (`Sequential Convoy`)**، و**التزامن الآمن (`Lease + Fencing Token + CAS`)**.
- **الحدود السياقية:**
  - *داخل النطاق:* سحب الأحداث الجاهزة وحجزها، قيادة تسلسل الاستدعاء (`Normalization -> Validation -> Identity & Mapping -> Engine Gateway`)، تحديث الحالة بالنتيجة المؤكدة فقط، وإدارة الترتيب المنطقي ضمن نطاق الشركة والكيان.
  - *خارج النطاق:* تفاصيل التخزين المادية، تفاصيل الاتصال بالمحرك، منطق التطبيع التفصيلي، أو قواعد المحاسبة.

### آلة حالة دورة حياة الحدث (`Disciplined Event Lifecycle State Machine`)

توحّد آلة الحالة الآتية الحالات المعرفة في `internal/contracts/envelope.go` مع حالات البحث المرجعي لضمان انضباط التنفيذ في Go:

```mermaid
stateDiagram-v2
    [*] --> RECEIVED : "حفظ دائم ذري (Inbox)"
    RECEIVED --> ACCEPTED : "إقرار الاستلام (202 Accepted)"
    ACCEPTED --> QUEUED : "جاهز للسحب"
    QUEUED --> PROCESSING : "حجز ذري (SKIP LOCKED + Lease + FencingToken)"
    
    PROCESSING --> SUBMITTED : "تسليم لبوابة المحرك (In-Flight)"
    PROCESSING --> TERMINAL_FAILED : "فشل تطبيع/تحقق/ربط نهائي"
    
    SUBMITTED --> POSTED : "تأكيد الترحيل من المحرك (EntryID)"
    SUBMITTED --> RETRY_WAIT : "خطأ مؤقت (503 / 429)"
    SUBMITTED --> RECONCILIATION_REQUIRED : "نتيجة مجهولة (Timeout -> Awaiting Inquiry)"
    SUBMITTED --> ENGINE_REJECTED : "رفض محاسبي نهائي من المحرك"
    
    RETRY_WAIT --> PROCESSING : "استحقاق موعد إعادة المحاولة"
    RETRY_WAIT --> TERMINAL_FAILED : "استنفاد سقف المحاولات (DLQ)"
    
    RECONCILIATION_REQUIRED --> POSTED : "استرجاع الحالة: مرحّل فعلاً"
    RECONCILIATION_REQUIRED --> RETRY_WAIT : "استرجاع الحالة: لم يصل للمحرك"
    RECONCILIATION_REQUIRED --> ENGINE_REJECTED : "استرجاع الحالة: مرفوض نهائياً"
    
    TERMINAL_FAILED --> QUEUED : "إعادة تشغيل مصرح بها (Check-Before-Replay)"
    ENGINE_REJECTED --> QUEUED : "إعادة تشغيل بعد تصحيح السبب"
    
    POSTED --> [*]
```

### قواعد العمل والثوابت (`Business Rules — BR-ORCH`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-ORCH-01`** | **سحب غير حاجز مع عقد حجز ورمز تسييج (`SKIP LOCKED + Lease + Fencing Token`):** تُسحب الأحداث عبر معاملة قصيرة (`FOR UPDATE SKIP LOCKED`) تمنح عقد حجز زمني (`Lease`) ورقم `FencingToken` متزايداً رتيباً؛ ويُرفض أي تحديث لاحق من عامل متأخر يحمل رمزاً أقدم. | PostgreSQL Docs / Martin Kleppmann |
| **`BR-ORCH-02`** | **منع القفز على الحالات والقفل المتفائل (`FSM + CAS`):** يمر كل انتقال عبر جدول الانتقالات المعتمد فقط، ويُنفّذ بـ `Optimistic Offline Lock` (`WHERE id = ? AND state = ? AND version = ? AND fencing_token = ?`). | AWS Step Functions / Martin Fowler PoEAA |
| **`BR-ORCH-03`** | **قاعدة النتيجة المؤكدة فقط (`Confirmed-Outcome Only`):** يُمنع إعلان `POSTED` أو `ENGINE_REJECTED` عند انقطاع الاتصال أو انتهاء المهلة (`Timeout`)؛ يُنقل الحدث إلى حالة وسطية (`RECONCILIATION_REQUIRED` / `Awaiting Inquiry`) حتى يُحسم عبر `EngineGateway.GetStatus`. | Saga Pattern / SPEC §2.7 |
| **`BR-ORCH-04`** | **القافلة المتسلسلة (`Sequential Convoy`):** تُفرض معالجة تسلسلية صارمة (`FIFO`) داخل مفتاح الترتيب `(tenant_id, company_id, entity_type, entity_id)` فقط، مع توازي كامل لبقية الشركات والكيانات لمنع `Head-of-Line Blocking`. | Azure Architecture Center |
| **`BR-ORCH-05`** | **خلو المنسق من منطق المجال والبنية التحتية:** يتخاطب المنسق مع المكونات عبر واجهات مجردة (`Ports`) فقط ولا يحتوي أي SQL أو منطق تطبيع أو سياسات محاسبية أو جدولة `Backoff` تفصيلية. | EIP Process Manager / Hexagonal |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **State Machine (أساس التكتيك):** نوع `contracts.EventStatus` + جدول `AllowedTransitions` + دالة `Transition(from, to)` حتمية.
- **Value Objects:** `FencingToken`, `Lease`, `OrderingKey`, `EventVersion`.
- **Ports & Adapters:** منافذ `EventLifecycleStore`, `Normalizer`, `Validator`, `IdentityMappingPort`, `EngineGateway`, `ReliabilityPort`.
- **Go المباشر:** حلقة عامل (`Worker`) واضحة تقود خطوات الحدث `ProcessNext(ctx)` سطراً بسطر وبأسلوب Go المعتاد في معالجة الأخطاء.
