# قواعد العمل والحدود السياقية: بوابة المحرك، الاعتمادية، والمطابقة والأمن والتحكم

تغطي هذه الوثيقة النطاقات الثلاثة الأخيرة من [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md) استناداً إلى أبحاثها المرجعية والتحليل التكاملي:

- [ENGINE_GATEWAY_OFFICIAL_RESEARCH_AR.md](../ENGINE_GATEWAY_OFFICIAL_RESEARCH_AR.md)
- [RELIABILITY_AND_RECOVERY_OFFICIAL_RESEARCH_AR.md](../RELIABILITY_AND_RECOVERY_OFFICIAL_RESEARCH_AR.md)
- [RECONCILIATION_SECURITY_AND_CONTROL_OFFICIAL_RESEARCH_AR.md](../RECONCILIATION_SECURITY_AND_CONTROL_OFFICIAL_RESEARCH_AR.md)
- [INTEGRATION_AND_ENGINE_ANALYSIS_AR.md](../../archive/analysis/INTEGRATION_AND_ENGINE_ANALYSIS_AR.md)

---

## 1. النطاق الرئيسي الثامن: بوابة المحرك (`Engine Gateway — ACL — §2.8`)

- **التصنيف الاستراتيجي:** **مجال أساسي حرج (`Critical Core Domain`)** — الحد العازل الوحيد (**`Outbound Anti-Corruption Layer`** و**`Messaging Gateway`**) بين طبقة التكامل والمحرك المحاسبي (`accountant_engine`).
- **الحدود السياقية:**
  - *داخل النطاق:* الترجمة إلى العقد العام للمحرك (`sdk.Engine` / `JournalDraft`)، تمرير سياق الهوية والصلاحيات (`application.Principal`) والتتبع ومفاتيح منع التكرار، تنفيذ الاستدعاء الواحد، تطبيع الردود والأخطاء ثلاثياً، استعلام الحالة عند الغموض، وفحص جاهزية المحرك.
  - *خارج النطاق:* تسريب نماذج المحرك أو أخطائه الخام لبقية المكونات، استيراد `internal/*` من المحرك، احتواء منطق جدولة إعادة المحاولة (`Backoff/Retry`)، التطبيع القطاعي، أو إنشاء قيود محلية بديلة.

### قواعد العمل والثوابت (`Business Rules — BR-GW`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-GW-01`** | **الحصرية التامة في استيراد المحرك (`Single ACL Boundary`):** حزمة `internal/engine/gateway` هي الحزمة **الوحيدة** في `accountant_integration` المسموح لها باستيراد `accounting_engine/pkg/sdk` و`pkg/api/v1/*` و`pkg/spi/*`، مع حظر استيراد `internal/*` من المحرك مطلقاً. | DDD ACL / `RULE-ENG-002` |
| **`BR-GW-02`** | **اعتماد مسار `JournalDraft` مع حفظ الأبعاد والعملات:** تترجم البوابة `EngineCommand` إلى `events.AccountingEvent` يحمل `JournalDraft` جاهزاً (مع `Lines` والأبعاد وأسعار الصرف)، مع ترك `event.Dimensions` و`event.Payload` فارغين لتفادي قيود مسار القواعد (`ErrEventDimensionsUnsupported`). | [INTEGRATION_AND_ENGINE_ANALYSIS_AR.md](../../archive/analysis/INTEGRATION_AND_ENGINE_ANALYSIS_AR.md) |
| **`BR-GW-03`** | **إلزامية ثلاثي السياق (`Idempotency + Principal + Trace`):** يُمنع إرسال أي طلب دون `IdempotencyKey` ثابت غير فارغ، و`SourceSystem` صريح، وحقن `application.Principal` (`ActorID`, `TenantID`, `CompanyIDs`) في `context.Context`، وتمرير `W3C Trace Context`. | IETF `Idempotency-Key` / NIST SP 800-207 / W3C |
| **`BR-GW-04`** | **التصنيف الرباعي/الثلاثي الحصري للنتائج:** يُترجم كل رد أو خطأ من المحرك حصراً إلى: `POSTED` (نجاح مؤكد بـ `EntryID`)، `ENGINE_REJECTED` (رفض محاسبي/تحققي نهائي)، `RETRYABLE_FAILURE` (عطل مؤقت)، أو `IN_PROGRESS / UNKNOWN_OUTCOME` (مهلة أو انقطاع يستوجب الاستعلام). | RFC 9457 / Google AIP-193 / AWS Builders' Library |
| **`BR-GW-05`** | **حظر جدولة إعادة المحاولة داخل البوابة:** تنفذ البوابة محاولة إرسال أو استعلام واحدة بمهلة محددة (`Bounded Timeout`)، ويُحظر احتواؤها على حلقات `Retry` أو `Backoff` لمنع تضخم الحمل (`Retry Amplification`). | AWS Builders' Library / SPEC §3 |
| **`BR-GW-06`** | **استعلام الحالة وفحص الجاهزية (`Read-Before-Retry` & `Readiness`):** توفر البوابة `GetStatus(ctx, companyID, sourceSystem, idempotencyKey)` عبر منفذ `publicevents.IdempotencyStore` لحسم النتائج المجهولة، و`HealthCheck(ctx)` عبر `Adapter.Ping` (لأن `sdk.Engine` مكتبة In-Process). | Stripe Idempotent Requests / Kubernetes Probes |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **عقد منفذ الإرسال:** `internal/engine/port` يملك `EngineCommand`, `DraftLine`, `EngineResult`, `SubmissionStatus` وواجهات `EngineGateway`/`ReversalGateway`؛ وهو منفصل عن عقود الأعمال في `internal/contracts`.
- **Ports & Adapters:** `internal/engine/gateway.SDKGateway` ينفّذ واجهة `port.EngineGateway` ويحوّل الطلب إلى `sdk.Engine` المضمّن؛ لا تستورد حزم التطبيق المحول.

---

## 2. النطاق الفرعي التاسع: الاعتمادية والاسترداد (`Reliability & Recovery — §2.9`)

- **التصنيف الاستراتيجي:** مجال داعم (`Supporting Subdomain`) — شبكة الأمان التشغيلية (`Retry`, `DLQ`, `Replay`, `Outbox`).
- **الحدود السياقية:**
  - *داخل النطاق:* تصنيف الأعطال، جدولة إعادة المحاولة بـ `Full Jitter` وسقف محاولات وميزانية إعادة محاولة، عزل الأحداث المتعثرة نهائياً (`DLQ`)، إعادة التشغيل المحكومة (`Check-Before-Replay`)، وسجل الرسائل الصادرة المعاملاتي (`Outbox`).
  - *خارج النطاق:* تعديل القيود المرحّلة داخل المحرك، إعادة إرسال رفض محاسبي نهائي آلياً دون معالجة سببه، أو حذف الأحداث الفاشلة بصمت.

### قواعد العمل والثوابت (`Business Rules — BR-REL`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-REL-01`** | **منع إعادة الإرسال الآلي للأخطاء النهائية:** أي رفض تعاقدي (`SCHEMA_VIOLATION`, `UNMAPPED_ENTITY`) أو رفض محاسبي نهائي (`ENGINE_REJECTED`) يُعزل فوراً في `DLQ / Invalid Message Channel` ويُحظر إعادة محاولته آلياً. | Google AIP-194 / EIP Invalid Channel |
| **`BR-REL-02`** | **التدرج الأسي العشوائي وميزانية المحاولات (`Full Jitter + Retry Budget`):** تُجدول الأعطال المؤقتة فقط بحساب `random(0, min(t_max, t_base * 2^n))` مع سقف `max_attempts` وميزانية إعادة محاولة شاملة وقاطع دائرة (`Circuit Breaker`). | Amazon Builders' Library / Google SRE |
| **`BR-REL-03`** | **العزل الموثق وحظر الحذف الصامت (`Zero Silent Drops`):** يحفظ سجل `DLQ` مرجع الحدث، تصنيف الفشل، السبب التفصيلي، وسجل المحاولات الكامل (`attempt_history`) دون تعديل الحمولة الأصلية، ويُحظر الحذف الفيزيائي لأي حدث فاشل. | EIP Dead Letter Channel / SPEC §2.9 |
| **`BR-REL-04`** | **بروتوكول التحقق قبل إعادة التشغيل (`Check-Before-Replay`):** قبل تنفيذ أي `Replay` مصرح به، يجب استدعاء `EngineGateway.GetStatus` أولاً؛ فإذا تبيّن ترحيل القيد في المحرك (`POSTED`) يُمنع إعادة الإرسال وتُحدّث الحالة فوراً بالمرجع العائد. | AWS Builders' Library / Stripe |
| **`BR-REL-05`** | **سجل الصادر المعاملاتي (`Transactional Outbox`):** تُدرج الإشعارات الصادرة للأنظمة الطالبة في جدول `outbox_messages` ضمن **نفس معاملة قاعدة البيانات** التي تُحدّث حالة الحدث لمنع مشكلة الكتابة المزدوجة (`Dual-Write`)، وتُنشر عبر عامل يحمل `IdempotencyKey` وتوقيعاً موثوقاً. | Microservices.io Transactional Outbox |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **Value Objects:** `FaultClass`, `RetryPolicy`, `BackoffSchedule`, `DeadLetterRecord`, `OutboxMessage`.
- **Ports & Adapters:** منافذ `DeadLetterStore`, `OutboxStore`, `ReplayAuthorizer`.
- **Go المباشر:** دالة حساب `NextRetryAt(attempt)` نقية + عامل `OutboxRelay` بسيط بـ `SKIP LOCKED`.

---

## 3. النطاق الفرعي العاشر: المطابقة والأمن والتحكم الإداري (`Reconciliation, Security & Control — §2.10`)

- **التصنيف الاستراتيجي:** مجال داعم رقابي (`Governance & Control Supporting Subdomain`) — يعمل كـ **`Control Plane`** مفصول تماماً عن مسار المعالجة (`Data Plane`).
- **الحدود السياقية:**
  - *داخل النطاق:*
    1. **المطابقة:** مقارنة ثلاثية الأطراف (`Source` $\leftrightarrow$ `Integration` $\leftrightarrow$ `Engine`) على مستوى العدد والمبلغ والعملة والحالة، تصنيف الفروقات الخمسة، وتوثيق التسوية بدليل.
    2. **الأمن والتدقيق:** التحقق من الهوية والصلاحيات (`RBAC/ABAC` + أقل صلاحية + فصل المهام)، عزل المستأجرين والشركات في كل عملية، حجب الأسرار والـ `PII` في السجلات، وحفظ سجل تدقيق `Append-Only`.
    3. **التحكم الإداري:** إدارة الموصلات والخرائط ومراقبة الأحداث وإطلاق `Replay` المحكوم ومراجعة المطابقة.
  - *خارج النطاق:* تنفيذ عمليات محاسبية، تجاوز عزل الشركة، أو الاتصال المباشر بالمحرك لتعديل سياساته أو قيوده المرحّلة.

### قواعد العمل والثوابت (`Business Rules — BR-GOV`)

| المعرف | قاعدة العمل | المصدر المرجعي |
| :--- | :--- | :--- |
| **`BR-GOV-01`** | **المطابقة ثلاثية الأطراف (`3-Way Reconciliation`):** تقارن المطابقة دورياً وعند الطلب بين ملخص النظام القطاعي، وسجل `accountant_integration`، ومؤكدات الترحيل في المحرك على مستوى `(company_id, currency, period)`، وتصنّف الفروقات حصراً إلى: `MISSING`، `DUPLICATE`، `DELAYED`، `REJECTED`، و`VALUE_MISMATCH`. | COSO Framework / Stripe & Modern Treasury |
| **`BR-GOV-02`** | **توثيق التسوية بدليل تدقيقي (`No Silent Resolution`):** يُمنع إغلاق أي فرق مطابقة بالصمت؛ يجب ربط التسوية بسجل غير قابل للتعديل يوثق `actor_id`، الطابع الزمني، السبب، والمرجع الإثباتي (`engine_posting_id` / `replay_id` / `reversal_ref`). | COSO Principles 10–13 |
| **`BR-GOV-03`** | **عزل المستأجرين ومنع `BOLA` (`Deny-by-Default`):** يُفرض قيد `(tenant_id, company_id)` خادمياً في كل استعلام أو إجراء إداري أو مطابقة أو `Replay`. | OWASP API1:2023 / Azure Multitenancy |
| **`BR-GOV-04`** | **فصل المهام وأقل صلاحية (`SoD & Least Privilege`):** تُفصل صلاحية العرض والتدقيق (`READ_ONLY_AUDIT`) عن صلاحية إدارة الخرائط والموصلات (`CONFIG_ADMIN`) وعن صلاحية إعادة التشغيل (`REPLAY_OPERATOR`) مع التحقق الخادمي لكل وظيفة (`Anti-BFLA`). | NIST SP 800-53 (`AC-5`, `AC-6`) / OWASP API5:2023 |
| **`BR-GOV-05`** | **سجل التدقيق غير القابل للتعديل وحجب الحساسيات (`AU-9 & Redaction`):** يُمنع أي `UPDATE` أو `DELETE` على `audit_logs` (`Append-Only`)، وتُحجب الأسرار والـ `PII` والحمولة الخام الكاملة من السجلات التشغيلية مع تعقيم المدخلات ضد حقن السجلات (`CWE-117`). | NIST SP 800-53 (`AU-9`) / OWASP Logging |
| **`BR-GOV-06`** | **عزل طبقة التحكم عن القيود المرحّلة (`Control Plane Boundary`):** لا تملك واجهات التحكم الإداري أي مسار لتعديل سياسات المحرك المحاسبية أو تعديل القيود المرحّلة؛ أي تصحيح لمرحّل يتم عبر مسار قيد عكسي نظامي داخل المحرك. | Azure Control vs. Data Plane / SPEC §2.10 |

### المكونات التكتيكية الانتقائية (20–30% DDD)

- **Value Objects:** `ActorPrincipal`, `TenantScope`, `DiscrepancyClass`, `ReconciliationEvidence`, `AuditRecord`.
- **Ports & Adapters:** منافذ `Authorizer`, `AuditLogStore` (Append-Only), `ReconciliationStore`.
- **Go المباشر:** Middleware للتحقق من `Principal` و`TenantScope`، واستعلامات تجميعية واضحة للمطابقة.
