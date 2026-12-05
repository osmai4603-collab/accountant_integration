# التحليل المعماري والتكاملي الشامل لمشروع `accountant-integration` مقابل المحرك المحاسبي `accountant_engine`

> [!NOTE] وثيقة تاريخية مؤرشفة
> هذه الوثيقة لقطة تحليلية/تقييمية تاريخية. الحالة التنفيذية المعتمدة الحالية موثقة في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md). للتقييم الأحدث راجع [PROJECT_EVALUATION_P21_AR.md](../../analysis/evaluation/PROJECT_EVALUATION_P21_AR.md) عند الحاجة.

- **تاريخ الإعداد:** 2026-12-02
- **المشروع الحالي:** `accountant_integration` (مستهدف بناؤه بلغة Go)
- **المشروع المتكامل معه:** `accountant_engine` (`github.com/osmai4603-collab/accounting_engine` — Go `1.26.0` / toolchain `1.26.3`)
- **نطاق التحليل:**
  1. تحليل وثائق مشروع `accountant_integration` داخل مجلد `docs/`.
  2. مراجعة كود ووثائق مشروع `accountant_engine` والتحقق من التزامه بخصائصه المعمارية.
  3. رصد فجوات التكامل والتعارضات التعاقدية والتوثيقية بين المشروعين.
  4. تحديد خارطة البناء العملية لمشروع `accountant_integration` بلغة Go.

> **منهجية التحقق:** جميع الحقائق التقنية المنسوبة للكود في هذا التقرير تم التحقق منها مباشرة من قراءة ملفات المصدر في `accountant_engine` (مثل `go.mod`، `pkg/sdk/*.go`، `pkg/api/v1/*`، `pkg/spi/*`، `internal/kernel/journal/entry.go`) ومن تشغيل اختبارات الحزم العامة للمحرك.

---

## 1. الخلاصة التنفيذية

1. **جاهزية التصميم في `accountant_integration`:** الوثيقة المعمارية (`accountant-integration-architecture-spec-ar (1).md`) ودراسة `ddd-study-ar.md` متماسكتان معمارياً وتلتزمان بمبادئ فصل المسؤوليات (DDD، CQS/CQRS، ACL، Modular Monolith، Inbox/Idempotency). لكنها لا تزال «مسودة تأسيسية» تحتاج تحديثاً لتعكس العقد الفعلي لـ `accountant_engine` (خصوصاً حقيقة أن المحرك مكتبة Go مضمّنة In-Process لا خدمة شبكية، وغياب `GetStatus`، وقيود مسار القواعد في `ProcessEvent`).
2. **جاهزية `accountant_engine`:** المحرك مكتمل بوصفه **نواة محاسبية بحتة ومجرّدة (Pure & Abstract Kernel)**، ونجحت اختبارات حزمه العامة (`pkg/sdk`, `pkg/spi/...`, `storage/memory`) في هذه الجلسة. غياب HTTP/gRPC وJWT/OIDC وOutbox/Webhooks وMetrics الكاملة **ليس نقصاً في المحرك**، بل هو التزام صارم بوثائقه الحاكمة (`PRIN-INTEG-01..03`، `RULE-ENG-002..004`، `TARGET_ACCOUNTING_KERNEL §7`).
3. **الفجوات الفعلية المرصودة:**
   - **داخل `accountant_engine`:** عيب وظيفي فعلي في عدم ربط `SubledgerARAP` رغم وجود `WithSubledgerARAP`؛ غياب `GetStatus` عام لاستعلام حالة استيعاب الأحداث؛ وتضارب توثيقي في `SDK_INTERNALS_AND_LIFECYCLE.md §14` (حول `YearEndClosing` المربوط فعلاً في الكود) وفي `docs/README.md` (حول `docs/archive/plans/`).
   - **على حدود التكامل:** وجود نسختين من وثيقة المعمارية في `docs/`؛ افتراض `GetStatus` في `EngineGateway`؛ عدم حسم اعتماد `JournalDraft` مقابل مسار القواعد الذي يرفض `Dimensions` والعملات غير الوظيفية؛ وعدم توثيق نموذج التضمين التشغيلي (أي عملية Go تستضيف `sdk.Engine`).

---

## 2. تحليل وثائق مشروع `accountant_integration/docs/`

يحتوي مجلد `docs/` حالياً على ثلاث وثائق (ولا توجد شيفرة Go بعد):

| الملف | الحجم / الطول | الدور والمحتوى | التقييم |
| --- | --- | --- | --- |
| `ddd-study-ar.md` | 237 سطراً | دراسة مرجعية لـ DDD (التصميم الاستراتيجي والتكتيكي، Bounded Contexts، Context Mapping، ACL، Aggregates، Clean/Hexagonal، Modular Monolith) | **ممتازة كمرجع نظري**؛ تنسجم مع اختيار `EngineGateway` كـ Anti-Corruption Layer (ACL) ومع عزل طبقة التكامل كـ Bounded Context مستقل. |
| `accountant-integration-architecture-spec-ar.md` | 894 سطراً | النسخة الأساسية من وثيقة التصميم المعماري (الأقسام 1–18 + الملاحق أ–د). | **نسخة سابقة متكررة**؛ يجب أرشفتها أو حذفها بعد اعتماد النسخة المحدّثة لتفادي التشتت. |
| `accountant-integration-architecture-spec-ar (1).md` | 1181 سطراً | النسخة الأحدث؛ مطابقة للأولى مع إضافة **ملحق هـ: معمارية تطبيق إدارة طبقة التكامل (`accountant-integration-console`)**. | **المرشحة للاعتماد كمرجع وحيد** بعد إصلاح ترقيم الفهرس وتحديث قسم التكامل مع المحرك. |

### 2.1 نقاط القوة في الوثيقة المعمارية (`spec (1)`)

- **فصل المسؤوليات (Separation of Concerns):** تمنع صراحةً تنفيذ القيود المحاسبية داخل طبقة التكامل، أو استيراد حزم `internal/*` من المحرك، أو الاتصال بقاعدة بيانات المحرك (§1.3، §4.1، §15.1).
- **معمارية Go واضحة:** تقترح Modular Monolith بعمليتي تشغيل (`cmd/api` للاستقبال و`cmd/worker` للمعالجة الخلفية)، مع قواعد اعتماد صارمة بين الحزم (`contracts` معزولة، و`engine/gateway` هي الوحيدة التي تستورد `pkg/sdk`).
- **دقة مالية وهندسية:** تمنع استخدام `float64` للمبالغ والكميات (§6.3، §6.5)، وتفصل بين `OccurredAt` و`EffectiveAt` و`ReceivedAt` (§6.2)، وتفصل حالة `ACCEPTED` عن `SUBMITTED` عن `POSTED` (§7.2).
- **الاعتمادية:** تعتمد DB-backed Inbox + Idempotency + Lease + Retry + DLQ + Replay دون تعقيد مبكر بـ Kafka (§9، §11، §14.2).
- **ملحق هـ (Console):** يحفظ الحدود المعمارية بدقة؛ فالواجهة (`web/console` بـ Next.js/TypeScript) تتواصل عبر Admin API فقط ولا تصل لقاعدة البيانات ولا للمحرك مباشرةً.

### 2.2 ملاحظات وفجوات في الوثيقة المعمارية تحتاج معالجة

1. **ازدواجية الملفات وأخطاء تنسيق الفهرس:**
   - وجود `accountant-integration-architecture-spec-ar.md` و`accountant-integration-architecture-spec-ar (1).md` معاً يسبب التباساً؛ يجب اعتماد ملف واحد نظيف التسمية.
   - في فهرس المحتويات (الأسطر 42–76 من النسخة `(1)`)، جميع الأقسام تحمل الرقم `1.` بدلاً من `1.` إلى `18.`.
2. **عدم حسم طبيعة الاتصال بالمحرك (In-Process Library vs Network Service):**
   - تتحدث الوثيقة في §4 و§8 عن "الواجهات العامة للمحرك (SDK/API/SPI)" وعن "انقطاع الاتصال بالمحرك" و`EngineGateway` وكأنه قد يكون خدمة شبكية أو SDK.
   - **الواقع في `accountant_engine`:** المحرك مكتبة Go مضمّنة (In-Process) فقط ولا يملك خادم HTTP/gRPC. بالتالي، استدعاء `sdk.Engine` يتم داخل عملية Go نفسها (غالباً `cmd/worker` أو خدمة موحدة)، و"انقطاع الاتصال" يكون فعلياً مع قاعدة بيانات المحرك (PostgreSQL) أو مهلة سياق التنفيذ (`context.DeadlineExceeded`).
3. **افتراض `GetStatus` في `EngineGateway` (§8.1):**
   - تقترح الواجهة `GetStatus(ctx context.Context, submissionID string) (EngineResult, error)`.
   - **الواقع في `accountant_engine`:** `sdk.Engine.Events()` لا يوفر `GetStatus`؛ يوفر فقط `ProcessEvent(ctx, event)`. الاستعلام يتطلب استخدام منفذ `ports.Events.Idempotency.GetPublicEventIngestion(...)` أو توسيع `pkg/sdk`.
4. **مواءمة `EventEnvelope` مع أنواع المحرك (§6.1):**
   - `CompanyID` في الوثيقة معرف كـ `string`، بينما في `accountant_engine/pkg/api/v1/types` هو `types.CompanyID` (مبني على `uuid.UUID`). يجب أن يتولى `Identity & Routing` أو `EngineGateway` التحويل والتحقق من صحة الـ UUID وربط `TenantID` + `CompanyIDs` داخل `application.Principal`.
5. **الأسئلة المفتوحة في §18.1:**
   - الأسئلة الثلاثة الأولى في §18.1 (ما العقد العام؟ كيف يضمن المحرك Idempotency؟ هل النتيجة متزامنة؟) أصبحت **محسومة تقنياً** من كود المحرك (انظر القسم 3 و4 أدناه)، ويجب نقلها من "أسئلة مفتوحة" إلى "قرارات مثبتة".
6. **تعارض مسارات الإدارة مع مسارات API الأولية:**
   - §10.1 يقترح `GET /v1/events` كبحث إداري و`POST /v1/events/{event_id}/replay`، بينما ملحق هـ (§هـ.5) يقترح `/admin/v1/events` و`POST /admin/v1/events/{id}/retry`. يجب توحيد اتفاقية المسارات (`public/inbound` مقابل `admin/v1`).

---

## 3. مراجعة مشروع المحرك المحاسبي (`accountant_engine`) ووثائقه

### 3.1 الهوية والالتزام بالخصائص المعمارية

تمت مراجعة وثائق المحرك المرجعية:

- `docs/architecture/ARCHITECTURAL_PRINCIPLES_CHARTER.md`
- `docs/architecture/TARGET_ACCOUNTING_KERNEL.md`
- `docs/architecture/SDK_OVERVIEW.md`
- `docs/architecture/SDK_INTERNALS_AND_LIFECYCLE.md`
- `docs/analysis/INTEGRATION_LAYER_GAP_ANALYSIS_2026-12-02.md`

**نتيجة التحقق من الخصائص:**

| الخاصية / القاعدة | الوصف في وثائق المحرك | التحقق من الكود الفعلي |
| --- | --- | --- |
| `PRIN-ENG-01` (Library-First) | المحرك حزمة Go مضمّنة | **متوافق:** لا يوجد `cmd/` ولا `main()` ولا خادم شبكي في `accountant_engine`. |
| `PRIN-INTEG-01` & `RULE-ENG-003` | حظر HTTP/gRPC/Protobuf/WebSocket | **متوافق:** السطح العام محصور في `pkg/sdk`, `pkg/api/v1`, `pkg/spi/*`. |
| `PRIN-INTEG-03` & `RULE-ENG-004` | Auth-Free (لا JWT/OIDC/RBAC تنفيذي) | **متوافق:** يوفّر فقط `application.Principal` و`application.Authorizer` كعقود مجرّدة. |
| `RULE-ENG-002` (Encapsulation) | منع استيراد `internal/*` خارجياً | **متوافق:** `test/external_consumer` يثبت الاستهلاك الخارجي عبر `pkg/*` و`storage/*` فقط. |
| `PRIN-ENG-02` (Explicit Opt-in) | القدرات الاختيارية تفشل مغلقة | **متوافق:** `ErrCapabilityNotImplemented` + `WithRequiredCapabilities(...)`. |
| `RULE-ENG-008/009/010` | مفتاح تكرار إلزامي وكشف تعارض الحمولة | **متوافق:** `publicEventFingerprint` (SHA-256 v1) + `IdempotencyStore` بنطاق `(CompanyID, SourceSystem, IdempotencyKey)`. |

> **التحقق التشغيلي:** تم تنفيذ `go test ./pkg/sdk ./pkg/spi/... ./storage/memory -count=1` داخل `accountant_engine` ونجحت جميع حزم الاختبارات (`pkg/sdk`, `pkg/spi/application`, `pkg/spi/events`, `pkg/spi/masterdata`, `pkg/spi/standards`, `pkg/spi/storage`, `storage/memory`). *(ملاحظة: اختبارات PostgreSQL الحية لم تُشغّل في هذه الجلسة).*

### 3.2 الفجوات والعيوب المرصودة في `accountant_engine` (الواقع الكودي مقابل الوثائق)

| # | البند | التصنيف | التفاصيل الموثقة من الكود | الأثر على `accountant_integration` |
| --- | --- | --- | --- | --- |
| 1 | **`SubledgerARAP` غير موصولة** | **عيب وظيفي فعلي في المحرك** | في `pkg/sdk/builder.go:269` يوجد الحقل `arapService`، وفي `pkg/sdk/engine.go:86` دالة `SubledgerARAP(engine)` تستدعي `provider.SubledgerARAP()`، لكن `Build()` لا يبني الخدمة و`engineInstance` لا يعرّف `SubledgerARAP()`، فتعيد `ErrCapabilityNotImplemented` دائماً رغم قبول `WithSubledgerARAP`. | يمنع استخدام الذمم المدينة/الدائنة عبر SDK حتى يُصلح في `accountant_engine`. |
| 2 | **غياب `GetStatus` لاستيعاب الأحداث** | **فجوة تعاقدية في SDK** | `sdk.EventIngestionService` يعرض `ProcessEvent` فقط. لا توجد دالة عامة للاستعلام عن حالة مفتاح التكرار (`started`/`completed`/`retryable_failure`/`terminal_failure`). | يحتاج `EngineGateway` إما لاستخدام `ports.Events.Idempotency.GetPublicEventIngestion` مباشرةً، أو توسيع `sdk.EventIngestionService` في المحرك. |
| 3 | **تضارب توثيق `YearEndClosing` في `SDK_INTERNALS §14`** | **تضارب توثيقي (الوثيقة متأخرة عن الكود)** | `SDK_INTERNALS_AND_LIFECYCLE.md §14` (#1 و#2) تدّعي أن `engineInstance` لا يعرّف `YearEndClosing()` وأن `applicationService` لا ينفّذها. **الكود الفعلي** (`pkg/sdk/builder.go:144,312,352` و`pkg/sdk/application.go:273`) يربطها فعلاً وتنجح في `phase2_capabilities_test.go`. | `YearEndClosing` قابلة للاستخدام فعلياً عبر `sdk.YearEndClosing(engine)`، ويجب تحديث توثيق المحرك فقط. |
| 4 | **تضارب `docs/archive/plans/` في `docs/README.md`** | **تضارب توثيقي** | يدّعي حذف `docs/archive/plans/` بينما المجلد موجود ويحتوي 5 ملفات خطط. | لا أثر تقني على التكامل، لكنه يربك المطورين عند مراجعة وثائق المحرك. |
| 5 | **قيود مسار `ProcessEvent` بالخرائط (`event_ingestion.go`)** | **حد قدرة موثق** | (أ) `len(event.Dimensions) > 0` يُرجع `ErrEventDimensionsUnsupported` (السطر 160).<br>(ب) `JournalDraft != nil && len(Payload) > 0` يُرجع `ErrEventPayloadUnsupported` (السطر 163).<br>(ج) يشترط مطابقة العملة للعملة الوظيفية وإلا `ErrExchangeRateUnavailable`.<br>(د) عند غياب `IdempotencyKey` يتجاوز المتجر الدائم.<br>(هـ) عند عدم وجود خريطة/قاعدة (السطر 247) يعيد `fmt.Errorf` غير مصنّف كـ `ErrEventMappingNotFound`. | **حاسم:** يجب أن تعتمد `accountant_integration` مسار **`JournalDraft`** كمسار رئيسي لإرسال القيود (لأن `journal.EntryLine` يدعم `PartnerID`, `CostCenterID`, `ProjectID`, `SegmentID`, `BusinessUnitID`, `TransactionCurrency`, `ExchangeRate`). |
| 6 | **عدم توفر `MasterData()` على `sdk.Engine`** | **حد تصميمي / قرار تعاقدي** | إنشاء الشركات والمجلات والحسابات والفترات متاح عبر `Adapter.MasterDataStore()` (`pkg/spi/masterdata`) وليس عبر `sdk.Engine`. | طبقة التكامل (أو أداة التجهيز الإدارية) تستدعي `Adapter.MasterDataStore()` مباشرةً لتجهيز الشركات/الدفاتر قبل إرسال الأحداث. |
| 7 | **ميزات محدودة أو غير مفعلة** | **حد قدرة موثق** | `GetDisclosures` يعيد `ErrCapabilityNotImplemented`؛ وحدات IFRS 9/15/16 وIAS 12 مصنّفة `Limited`؛ و`FindPostedEntryByIdempotencyKey` يعيد `false, nil`. | يجب عدم الإعلان عن دعم الإفصاحات أو الامتثال الكامل للمعايير عبر التكامل حالياً. |

---

## 4. فجوات التكامل والتوصيات الهندسية لبناء `accountant_integration` بلغة Go

### 4.1 فجوات يجب حسمها قبل كتابة الكود (Pre-Code Blockers)

1. **نموذج استضافة المحرك (Hosting Topology):**
   - بما أن `accountant_engine` مكتبة Go مضمّنة وليس خدمة HTTP/gRPC، يجب أن تضمّن عملية `cmd/worker` (أو خدمة موحدة) كلاً من `pkg/sdk` و`storage/postgres` وتفتح اتصالين منفصلين: اتصالاً بقاعدة بيانات التكامل (`Inbox`, `Mappings`, `DLQ`, `Reconciliation`) واتصالاً بقاعدة بيانات المحرك (`storage/postgres` مع RLS).
   - **قاعدة أمان:** `cmd/api` لا يحتاج لاستيراد `sdk.Engine` أو الاتصال بقاعدة المحرك؛ يكتفي بحفظ الأحداث في `Inbox` بقاعدة التكامل، مما يعزز العزل ويحقق §15.1.
2. **اعتماد مسار `JournalDraft` في `EngineGateway`:**
   - بدلاً من الاعتماد على `AccountingEvent` المجرد (الذي يرفض `Dimensions` والعملات الأجنبية ويكتفي بقيد من سطرين)، يجب أن تقوم طبقة `Mapping` + `EngineGateway` ببناء `journal.JournalEntry` (`JournalDraft`) متضمنةً:
     - `CompanyID`, `JournalID`, `EffectiveDate`, `PostingDate`, `SourceModule`, `ReferenceID`
     - `Lines` مع `AccountID`, `PartnerID`, `CostCenterID`, `ProjectID`, `SegmentID`, `BusinessUnitID`, `TransactionAmount`, `TransactionCurrency`, `ExchangeRate`, `FunctionalDebit`, `FunctionalCredit`.
   - مع تمرير `IdempotencyKey` إلزامي وغير فارغ دائماً، و`SourceSystem` صريح، وترك `event.Dimensions` و`event.Payload` فارغين عند إرسال `JournalDraft` لتفادي `ErrEventDimensionsUnsupported` و`ErrEventPayloadUnsupported`.
3. **حقن `Principal` في `context.Context`:**
   - المحرك يتحقق من `Principal` وعضوية `CompanyID` في كل استدعاء. على `EngineGateway` بناء `application.Principal{ActorID, TenantID, CompanyIDs, Permissions}` وتمريره في الـ `context` (عبر `application.WithPrincipal`) بعد التحقق من هوية المصدر/المستخدم في بوابة التكامل.
4. **حسم استعلام الحالة (`GetStatus`):**
   - إما طلب إضافة `GetEventStatus(ctx, companyID, sourceSystem, idempotencyKey)` في `accountant_engine/pkg/sdk`، أو حقن `ports.Events.Idempotency` في `EngineGateway` لقراءة `GetPublicEventIngestion` عند انقطاع الاتصال أو عند استلام `ErrIdempotencyInProgress` / حالة غير محسومة.
5. **خريطة الأخطاء (Error Taxonomy Mapping):**
   - ربط أخطاء `pkg/spi/application/errors.go` (`ErrValidation`, `ErrNotFound`, `ErrConflict`, `ErrPeriodClosed`, `ErrForbidden`, `ErrDependencyUnavailable`) وأخطاء `pkg/sdk/errors.go` (`ErrIdempotencyKeyConflict`, `ErrIdempotencyInProgress`, `ErrIdempotencyTerminalFailure`) بتصنيف `Retryable` مقابل `Terminal/EngineRejected` في `accountant_integration`، مع عدم إعادة المحاولة آلياً للأخطاء المحاسبية أو تعارضات المفتاح.

### 4.2 هيكل `go.mod` والربط المبدئي

في المرحلة التطويرية داخل `accountant_platform/`:

```go
module github.com/osmai4603-collab/accountant_integration

go 1.26.0

require (
 github.com/osmai4603-collab/accounting_engine v0.0.0
 github.com/google/uuid v1.6.0
 github.com/jackc/pgx/v5 v5.12.0
 github.com/shopspring/decimal v1.6.0
)

replace github.com/osmai4603-collab/accounting_engine => ../accountant_engine
```

*(يُنصح لاحقاً باعتماد Semantic Versioning ووسوم Git في `accountant_engine` وإزالة `replace` عند النشر المستقل).*

---

## 5. خطة التنفيذ المرحلية المقترحة

1. **تنظيف التوثيق (فوري):**
   - توحيد وثيقتي المعمارية في نسخة مرجعية واحدة نظيفة الاسم وإصلاح فهرس المحتويات وتحديث §8 و§18.1 لتعكس حقائق `accountant_engine`.
   - (في `accountant_engine`): إصلاح `INT-GAP-01` (`SubledgerARAP`) وحسم قرار `GetStatus` وتحديث `SDK_INTERNALS §14` و`docs/README.md`.
2. **المسار العمودي الأول (MVP — P0):**
   - تهيئة `go.mod`، `cmd/api`، `cmd/worker`، وقاعدة PostgreSQL الخاصة بالتكامل (`inbox_events`, `event_processing_attempts`, `mapping_configs`, `engine_submissions`, `dead_letter_events`).
   - تنفيذ `Connector` (Webhook/REST) + `Ingestion` (حفظ ذري في Inbox + رد `202 Accepted`).
   - تنفيذ `Normalizer` + `Validator` + `Identity/Mapping` لحدث واحد (`commerce.sale.completed`).
   - تنفيذ `EngineGateway` مع `sdk.NewBuilder(sdk.WithStoragePorts(...), sdk.WithObserver(...), sdk.WithAuthorizer(...))` عبر مسار `JournalDraft`، مع `Health/Ready` (`Adapter.Ping` + DB التكامل).
   - اختبار E2E كامل + اختبار تكرار (`Idempotency`) + اختبار انقطاع/نتيجة مجهولة + اختبار عزل شركات (RLS).
3. **الاعتمادية والتوسع (P1–P2):**
   - `Outbox` وإشعارات Webhooks موقّعة، `Circuit Breaker`، `Rate Limiting`، مزوّد FX، `Reconciliation`، ثم واجهات `Admin API` و`web/console` (ملحق هـ).
