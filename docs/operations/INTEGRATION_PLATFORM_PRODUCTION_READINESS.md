# جاهزية منصة التكامل وتأهيل الأنظمة والقطاعات الخارجية (`INTEGRATION_PLATFORM_PRODUCTION_READINESS`)

- **الحالة:** نشط
- **المالك:** Platform / Operations Owner
- **آخر مراجعة:** 2026-12-06
- **المصدر المعتمد (Canonical Source):** ./INTEGRATION_PLATFORM_PRODUCTION_READINESS.md
- **النطاق:** التمييز بين الجاهزية الإنتاجية لمنصة `accountant_integration` ذاتها، ومتطلبات تأهيل واعتماد كل نظام خارجي وموصل وقطاع قبل السماح بتدفق معاملات محاسبية حقيقية.

> [!IMPORTANT]
> **قاعدة حاكمة:** اعتماد المنصة تقنياً للإنتاج لا يعني أن أي نظام خارجي (POS / ERP / WMS / MES) أو قطاع أصبح مؤهلاً تلقائياً. يجب اعتماد كل تكامل خارجي بصورة مستقلة وفق عقده وموصله وأحداثه وقواعده واختباراته وأدلة تشغيله.

---

## 1. الغرض من الوثيقة وموضعها في هرمية التوثيق

تهدف هذه الوثيقة إلى ضبط قرار الإنتاج والتشغيل في `accountant_integration` بوصفه منصة تكامل محاسبي وسيطة بين الأنظمة القطاعية الخارجية ومحرك المحاسبة `accountant_engine`.

تُكمل هذه الوثيقة [سجل الحالة المعتمد (`CURRENT_PROJECT_STATUS.md`)](../../CURRENT_PROJECT_STATUS.md) ولا تحل محله:

- يحتفظ `CURRENT_PROJECT_STATUS.md` بسجل تنفيذ المراحل `P1`–`P21` وأدلة إغلاقها على مستوى المنصة.
- تتولى [خطة المعالجة المعمارية (`architecture_remediation_impl_plan.md`)](../plans/architecture_remediation_impl_plan.md) متابعة إغلاق الملاحظات المعمارية والموثوقية (`F-01` إلى `F-07`).
- تركز هذه الوثيقة على **بوابة الاعتماد الفعلي للتكاملات والقطاعات الخارجية** لمنع الخلط بين جاهزية البنية التحتية للمنصة وجاهزية ربط منتج خارجي بعينه.

---

## 2. منهجية التقييم وقواعد التصنيف

### 2.1 القاعدة الأساسية

لا يُعدّ وجود الشيفرة المصدرية أو مواصفة OpenAPI أو ملف إعداد أو وثيقة تصميم دليلاً كافياً على الجاهزية. يجب إسناد كل حكم إلى دليل تحقق فعلي من الفئات الآتية:

- فحص الشيفرة الفعلية.
- اختبارات الوحدة (`go test -race`).
- اختبارات التكامل مع الاعتماديات الحقيقية (مثل PostgreSQL 16).
- اختبارات العقود (`tests/contract`).
- الاختبارات الأمنية واختبارات الفشل والاسترداد.
- اختبارات القبول من البداية إلى النهاية (`E2E`).
- أدلة التشغيل والنشر والمراقبة.

### 2.2 حالات التصنيف المعتمدة

| الحالة | المعنى |
| --- | --- |
| `IMPLEMENTED & VERIFIED` | التنفيذ موجود وأدلة القبول المطلوبة متاحة وناجحة ضمن النطاق المحدد. |
| `IMPLEMENTED — NOT VERIFIED` | التنفيذ موجود، لكن أدلة التحقق المطلوبة غير مكتملة. |
| `PARTIALLY IMPLEMENTED` | جزء من الوظيفة موجود، بينما توجد متطلبات أو سيناريوهات لازمة غير مكتملة. |
| `NOT IMPLEMENTED` | الوظيفة المطلوبة غير موجودة في المستودع. |
| `NOT ASSESSED` | الأدلة المتاحة لا تكفي للحكم (ولا يجوز تفسيرها كتنفيذ أو عدم تنفيذ). |
| `BLOCKED` | التحقق أو التنفيذ متوقف على متطلب أو اعتماد سابق غير محسوم. |

---

## 3. حدود مسؤوليات طبقة التكامل

### 3.1 المسار المنطقي للبيانات

```text
External Sector Systems (POS / ERP / WMS / MES / ...)
        |
        v
Inbound API / Source Connectors
        |
        v
Authentication, Identity & Ingestion
        |
        v
Canonical Contracts & Normalization
        |
        v
UFIS Derivation / Rules / Validation
        |
        v
Mapping & Routing
        |
        v
Reliability / Outbox / Worker
        |
        v
Engine Gateway (ACL)  --->  accountant_engine
        |
        v
Status, Reconciliation, Audit & Operations
```

### 3.2 ما تتولاه المنصة وما لا تتولاه

| ضمن مسؤولية المنصة | خارج مسؤولية المنصة (محظور) |
| --- | --- |
| استقبال البيانات والتحقق من هوية المصدر وتوقيعه | أن تصبح بديلاً عن المحرك المحاسبي `accountant_engine` |
| عزل بيانات المستأجر والشركة والدفاتر المسموحة | نسخ قواعد الترحيل الأساسية التي يملكها المحرك |
| تطبيق عقود الأحداث وإصداراتها وتطبيع البيانات القطاعية | جعل المحرك يعتمد على نماذج أو أسماء أنظمة خارجية |
| اشتقاق الآثار الاقتصادية والمالية (UFIS) والربط والتوجيه | اعتبار قبول الحدث أو إرساله (`SUBMITTED`) ترحيلاً محاسبياً نهائياً |
| ضمان `Idempotency` وإدارة Outbox وRetry وCircuit Breaker وDLQ | السماح للنظام الخارجي باختيار دفتر غير مصرح به أو تجاوز العزل |
| التواصل مع المحرك عبر `Engine Gateway (ACL)` والمصالحة والتدقيق | تفعيل نظام خارجي دون تأهيل موصله وقواعده المحاسبية |

---

## 4. المعمارية والمكونات المتوفرة حالياً

### 4.1 مداخل التشغيل

| الخدمة / الأداة | المسار | المسؤولية |
| --- | --- | --- |
| API | [`cmd/api`](../../cmd/api/) | استقبال الأحداث الواردة والاستعلام عن الحالة وفحوص الصحة |
| Worker | [`cmd/worker`](../../cmd/worker/) | معالجة الأحداث، السحب المجدول، تصريف Outbox، وتصدير `/metrics` |
| Admin | [`cmd/admin`](../../cmd/admin/) | إدارة الأنظمة المتصلة، قواعد UFIS، والعمليات الإدارية |
| Migrate | [`cmd/migrate`](../../cmd/migrate/) | تطبيق هجرات قاعدة البيانات |

### 4.2 جرد المكونات وفق أدلة المستودع

| المجال | موضع التنفيذ | الحالة الموثقة |
| --- | --- | --- |
| العقود الأساسية | [`internal/contracts`](../../internal/contracts/) | `IMPLEMENTED & VERIFIED` |
| الاستقبال | [`internal/ingestion`](../../internal/ingestion/) و[`cmd/api`](../../cmd/api/) | `IMPLEMENTED & VERIFIED` |
| الهوية والعزل | [`internal/identity`](../../internal/identity/) | `IMPLEMENTED & VERIFIED` |
| التطبيع | [`internal/normalization`](../../internal/normalization/) | `IMPLEMENTED & VERIFIED` (ضمن الأنواع الستة المسجلة) |
| الاشتقاق وUFIS والقواعد | [`internal/derivation`](../../internal/derivation/) و[`internal/rules`](../../internal/rules/) | `IMPLEMENTED & VERIFIED` (ضمن القواعد الحالية) |
| الربط والتوجيه | [`internal/mapping`](../../internal/mapping/) و[`internal/routing`](../../internal/routing/) | `IMPLEMENTED & VERIFIED` (ضمن الخرائط المتاحة) |
| بوابة المحرك (ACL) | [`internal/engine/gateway`](../../internal/engine/gateway/) | `IMPLEMENTED & VERIFIED` (المستورد الوحيد لـ `accountant_engine/pkg/sdk`) |
| الاعتمادية والتنسيق | [`internal/reliability`](../../internal/reliability/) و[`internal/orchestration`](../../internal/orchestration/) | `IMPLEMENTED & VERIFIED` (مع أعمال تقوية جارية في `architecture_remediation`) |
| إطار الموصلات | [`internal/connectors`](../../internal/connectors/) | `IMPLEMENTED & VERIFIED` كإطار عام (Webhook، REST Pull، OAuth2، CSV/JSONL) |
| المصالحة | [`internal/reconciliation`](../../internal/reconciliation/) | `IMPLEMENTED & VERIFIED` (ضمن السيناريوهات المختبرة) |
| قاعدة البيانات | [`internal/persistence/postgres`](../../internal/persistence/postgres/) و[`migrations`](../../migrations/) | `IMPLEMENTED & VERIFIED` (`000001`–`000016`; 16 زوجًا من ملفات up/down) |
| الإدارة | [`internal/admin`](../../internal/admin/) و[`cmd/admin`](../../cmd/admin/) | `IMPLEMENTED & VERIFIED` (REST API دون واجهة رسومية GUI) |
| المراقبة والنشر | [`internal/observability`](../../internal/observability/) و[`deploy`](../../deploy/) | `IMPLEMENTED & VERIFIED` (`/metrics` موصولة في Worker فقط) |

---

## 5. حدود التغطية القطاعية والموصلات

### 5.1 أنواع الأحداث المسجلة فعلياً في `Normalizer`

يسجل [`internal/normalization/normalizer.go`](../../internal/normalization/normalizer.go) ستة أنواع أحداث فقط بإصدار Schema `1.0`:

| النظام المصدر | نوع الحدث المسجل | ما لم يُثبت دعمه بعد (أمثلة تتطلب تأهيلاً) |
| --- | --- | --- |
| `pos` | `commerce.sale.completed`، `commerce.return.completed`، `commerce.proforma.issued` | الإلغاء، الخصومات المركبة، المدفوعات المتعددة، التسويات، البيع الجزئي |
| `erp` | `procurement.invoice.posted` | أوامر الشراء، الاستلام، مردود المورد، الدفعات، فروقات السعر والكمية |
| `wms` | `inventory.movement.posted` | التحويلات، الجرد، التسويات، الهالك، التتبع الدفعي |
| `mes` | `manufacturing.order.completed` | صرف المواد، الإنتاج تحت التشغيل (WIP)، المنتجات الثانوية، الانحرافات |
| قطاعات أخرى (الخدمات، الزراعة، إلخ) | لا يوجد نوع مسجل | تعريف دورة العمل والأحداث والعقود والقواعد بالكامل |

> [!NOTE]
> وجود حدث واحد لقطاع معين لا يعني دعم القطاع بأكمله. أي حدث غير مسجل أو غير مرتبط بقواعد UFIS وخرائط واختبارات قبول يُصنّف `NOT IMPLEMENTED` أو `NOT ASSESSED` حتى يتم بناؤه والتحقق منه.

### 5.2 التمييز بين إطار الموصلات وموصل المنتج

| المستوى | المعنى الفعلي |
| --- | --- |
| **Connector Framework** | آلية عامة موجودة في `internal/connectors` لإدارة السحب والاستيراد والـ Checkpoints. |
| **Protocol Adapter** | تنفيذ بروتوكول اتصال عام (REST / Webhook / CSV / JSONL). |
| **Product Connector** | موصل يفهم API ومخطط بيانات منتج خارجي محدد (مثل نظام POS أو ERP معين). |
| **Qualified Integration** | موصل منتج اجتاز بوابات العقود والبيانات والفشل والمحاسبة والأمن والقبول التشغيلي. |

لا يصح وصف أي منتج خارجي بأنه «مدعوم» لمجرد أنه يوفر REST API أو أن المنصة تدعم REST Pull.

---

## 6. الضوابط الوظيفية والأمنية والتشغيلية الأساسية

### 6.1 دورة الحدث و`Idempotency` و`Engine Gateway`

- تفرض العقود آلة حالات من 13 حالة تفصل بين الاستقبال والإرسال والترحيل والمصالحة والفشل.
- يجب الحفاظ على مفاتيح عدم التكرار وبصمة المحتوى عبر جميع نقاط الدخول (Webhook، Connector Pull، استيراد الملفات، إعادة التشغيل من DLQ، والاسترداد بعد انقطاع المحرك).
- تشكل [`internal/engine/gateway`](../../internal/engine/gateway/) حد العزل الوحيد أمام `accountant_engine/pkg/sdk`، ويجب التحقق عند كل ترقية للمحرك من توافق العقود، ودلالات `Idempotency`، وترجمة الأخطاء، واسترداد العمليات غير المحسومة.

### 6.2 الأمن والعزل وقاعدة البيانات

- **الضوابط المتوفرة:** توقيع `HMAC-SHA256`، عزل `Tenant` و`Company`، تقييد `Allowed Ledger IDs`، تشفير أسرار OAuth2 بـ `AES-GCM`، حماية SSRF في [`internal/netguard`](../../internal/netguard/)، تحديد المعدل في [`internal/server`](../../internal/server/)، وفصل الصلاحيات (SoD) وسجلات التدقيق.
- **قاعدة البيانات:** الهجرات `000001`–`000016` متوفرة مع Up/Down، ويجب تطبيقها من جهة منسقة واحدة مع التحقق من النسخ الاحتياطي والاستعادة وسلوك Lease والـ Checkpoints.

### 6.3 المراقبة ودليل التشغيل

- تتوفر قواعد تنبيه (`deploy/monitoring/alerts.yaml`) ولوحة Grafana (`deploy/monitoring/dashboard.json`)، إلا أن نقطة `GET /metrics` موصولة حالياً في **Worker فقط** دون `API` و`Admin`.
- يُرجع في إجراءات الطوارئ، `DLQ`، `Replay`، والمصالحة، وتدوير الأسرار إلى [دليل التشغيل الإنتاجي (`production-runbook-ar.md`)](./production-runbook-ar.md).

---

## 7. الفجوات ومتطلبات التأهيل المفتوحة

> [!NOTE]
> تعبّر البنود التالية عن متطلبات تأهيل المنصة والتكاملات الخارجية؛ بعضها متطلبات أعمال لكل عميل/نظام خارجي جديد، وبعضها فجوات تقنية/تشغيلية مفتوحة، ولا تلغي اعتماد المنصة الأساسي الموثق في `CURRENT_PROJECT_STATUS.md`.

| المعرّف | الفجوة أو المتطلب | الأثر | الأولوية | الإجراء المطلوب ومعيار الإغلاق |
| --- | --- | --- | --- | --- |
| `IPR-001` | عدم وجود موصلات منتجية مؤهلة لمنتجات ERP/POS محددة في المستودع | تأخر أو تعثر الربط مع منتج مستهدف | حرجة لكل إطلاق | بناء موصل المنتج وتأهيله على Sandbox بمستند تأهيل مكتمل |
| `IPR-002` | اقتصار `Normalizer` على 6 أنواع أحداث | عدم تغطية دورة القطاع كاملة | عالية | اعتماد Event Catalog لكل قطاع مع عقود وقواعد واختبارات |
| `IPR-003` | غياب واجهة رسومية إدارية (Admin UI) | اعتماد التشغيل اليومي على HTTP/SQL | متوسطة | بناء Admin UI مستقل أو اعتماد أداة تشغيل موثقة لفرق العمليات |
| `IPR-004` | حصر `/metrics` التطبيقية في `Worker` دون `API` و`Admin` | رؤية ناقصة لحركة HTTP وأخطائها | عالية | إضافة HTTP metrics للخدمتين وتوحيد التنبيهات واللوحات |
| `IPR-005` | محلية Retry Budget وCircuit Breaker لكل نسخة Worker | تفاوت الحدود الفعلية مع تعدد النسخ | متوسطة | توثيق سياسة الميزانية على مستوى النسخة/المجموعة واختبارها |
| `IPR-006` | الحاجة لبوابة آلية تتحقق من تطابق OpenAPI مع التنفيذ | احتمال انحراف العقود الموثقة عن الشيفرة | متوسطة | إضافة اختبار عقد آلي في CI يفشل عند أي انحراف غير مقصود |
| `IPR-007` | عدم وجود اعتماد محاسبي جاهز لكل شركة ودليل حسابات | قيود غير صحيحة رغم سلامة التنفيذ التقني | حرجة لكل شركة | اعتماد Mapping والضرائب وFX من مالك المحاسبة مع اختبارات مالية |
| `IPR-008` | اختلاف إعدادات البيئة الإنتاجية الفعلية عن القوالب | مخاطر أمن وتشغيل عند النشر | حرجة قبل النشر | استيفاء قائمة جاهزية النشر والأسرار والشبكة والنسخ الاحتياطي |
| `IPR-009` | غياب اختبارات توافق مستمرة مع إصدارات الموردين الخارجيين | انقطاع التكامل عند تحديث النظام الخارجي | عالية | وضع سياسة إصدارات واختبارات توافق دورية |
| `IPR-010` | عدم كفاية مسار البيع وحده لإثبات بقية العمليات القطاعية | مخاطر محاسبية في السيناريوهات غير المختبرة | عالية | بناء مصفوفة اختبارات قبول حسب كل حدث وسيناريو مالي |

*ملاحظة مرتبطة بالوضع الحالي:* تُعالج الملاحظات المعمارية والموثوقية الإضافية (`F-01` إلى `F-07`، مثل `ordering_key` و`UFISProcessor` و`OutboxStore` Fencing وتقييد ذاكرة `RateLimiter`) ضمن [خطة المعالجة المعمارية](../plans/architecture_remediation_impl_plan.md).

---

## 8. شروط اعتماد المنصة وبيئة الإنتاج

قبل تفعيل أي بيئة إنتاجية، يجب التحقق من الآتي على Commit الإصدار المرشح:

- **تقنياً:** نجاح `go vet ./...`، `go build ./...`، `go test -race -count=1 ./...`، اختبارات PostgreSQL 16 الحية، اختبارات `E2E` والعقود، `make docker-build && make docker-smoke`، وتطبيق الهجرات بشكل منسق.
- **أمنياً:** أسرار إنتاجية غير افتراضية، تفعيل TLS، التحقق من HMAC وOAuth2 وتدوير الأسرار، عزل `Tenant`/`Company`/`LedgerID`، حماية SSRF وNetworkPolicy، ومنع تسريب الأسرار في السجلات.
- **تشغيلياً:** تحديد ملاك الخدمات وقاعدة البيانات والحوادث، تفعيل Prometheus وGrafana والتنبيهات، اختبار النسخ الاحتياطي والاستعادة، واعتماد إجراءات DLQ وReplay والمصالحة وخطة Rollback.

---

## 9. بوابات تأهيل كل تكامل خارجي (Integration Qualification Gates)

لا ينتقل أي تكامل خارجي من `DRAFT` إلى `APPROVED` ولا يُسمح له بإرسال معاملات حقيقية إلا بعد استيفاء البوابات السبع الآتية:

| البوابة | التركيز الأساسي | أمثلة شروط الإغلاق |
| --- | --- | --- |
| **Gate A — Contract Readiness** | العقود والبيانات | توثيق الحقول الإلزامية، العملات، التواريخ، الإصدارات، واختبار البيانات الصالحة والخاطئة |
| **Gate B — Connector Readiness** | الموصل والبروتوكول | المصادقة مع Sandbox، Pagination، Rate Limits، Checkpoint، الإلغاءات، وتدوير الأسرار |
| **Gate C — Data & Identity Readiness** | الهوية والنطاق | التحقق من هوية المصدر، `Tenant`/`Company`، `Ledger Scope`، المنطقة الزمنية، والدقة العشرية |
| **Gate D — Accounting Readiness** | المحاسبة وUFIS | صحة التطبيع، قواعد UFIS، اعتماد Mapping والضرائب وFX من المسؤول المحاسبي، وتوازن القيود (`0/1/N`) |
| **Gate E — Reliability & Recovery** | الموثوقية والاسترداد | إعادة إرسال الحدث نفسه، نفس `Idempotency Key` بمحتوى مختلف، انقطاع المصدر/المحرك، DLQ، Replay، والمصالحة |
| **Gate F — Security & Isolation** | الأمن والعزل | انتحال المصدر، اختراق المستأجرين، دفتر غير مصرح به، الصلاحيات، SSRF، وتنقيح السجلات |
| **Gate G — Operational Acceptance** | القبول التشغيلي | توفر المؤشرات والتنبيهات، Runbook خاص بالموصل، إجراءات الإيقاف/التعليق، واجتياز Pilot |

### حالات دورة حياة اعتماد التكامل

| الحالة | السماح بالمعاملات الحقيقية |
| --- | --- |
| `DRAFT` / `DEVELOPMENT` | لا |
| `SANDBOX_VERIFIED` | لا (بيانات اختبار فقط) |
| `PILOT` | محدود ومراقب بموافقة صريحة |
| `APPROVED` | نعم، ضمن النطاق والدفاتر المعتمدة |
| `SUSPENDED` / `RETIRED` | لا |

---

## 10. خطة التأهيل والقبول الرأسي الأول

### 10.1 مراحل تأهيل تكامل جديد (`R0`–`R9`)

`R0 Baseline` (تثبيت الإصدار) -> `R1 Sector Scope` (اعتماد الأحداث) -> `R2 External System` (توفير Sandbox) -> `R3 Contracts` -> `R4 Connector` -> `R5 Accounting` -> `R6 Reliability` -> `R7 Security` -> `R8 E2E Pilot` -> `R9 Production`.

### 10.2 سيناريو القبول الرأسي الأول الموصى به (POS خارجي حقيقي)

1. تسجيل النظام المتصل وضبط `Tenant` و`Company` و`Allowed Ledger IDs` والأسرار.
2. إرسال حدث بيع من Sandbox خارجي فعلي والتحقق من التوقيع والهوية و`Idempotency`.
3. تنفيذ التطبيع، واشتقاق UFIS، والربط والتوجيه، ثم الإرسال عبر `Engine Gateway`.
4. التحقق من الترحيل في المحرك ومطابقته مع الحدث الأصلي، وظهور النتيجة في الاستعلامات الإدارية.
5. إعادة إرسال الحدث نفسه لإثبات عدم التكرار، وتنفيذ اختبار انقطاع واسترداد، ثم توقيع تقرير Pilot.

---

## 11. مصفوفة المسؤوليات والاعتمادات

| الدور | نطاق المسؤولية والاعتماد |
| --- | --- |
| **Platform Owner** | اعتماد إصدار المنصة (`Platform Release Approval`) |
| **Integration Engineer** | الموصل والعقود والتحويل (`Connector & Contract Approval`) |
| **Sector Owner** | صحة معنى الحدث ودورة العمل (`Sector Scope Approval`) |
| **Accounting Owner** | الحسابات والضرائب وFX والأثر المالي (`Accounting Mapping Approval`) |
| **Security Owner** | المصادقة والعزل والأسرار (`Security Approval`) |
| **QA Owner** | الاختبارات والعقود وE2E (`Test Acceptance`) |
| **Operations Owner** | المراقبة والاسترداد والدعم (`Operational Acceptance`) |
| **Project Owner** | قرار الإطلاق النهائي (`Production Authorization`) |

---

## 12. المراجع الداخلية وقواعد التحديث

- **حالة المشروع المعتمدة:** [`CURRENT_PROJECT_STATUS.md`](../../CURRENT_PROJECT_STATUS.md)
- **تقييم ما بعد P21:** [`PROJECT_EVALUATION_P21_AR.md`](../analysis/evaluation/PROJECT_EVALUATION_P21_AR.md)
- **خطة المعالجة المعمارية النشطة:** [`architecture_remediation_impl_plan.md`](../plans/architecture_remediation_impl_plan.md)
- **سجلات الإغلاق والأدلة:** [`docs/ard/`](../ard/)
- **عقود الواجهات:** [`openapi-inbound.yaml`](../api/openapi-inbound.yaml) و[`openapi-admin.yaml`](../api/openapi-admin.yaml)
- **دليل التشغيل والاسترداد:** [`production-runbook-ar.md`](./production-runbook-ar.md)

**قواعد التحديث:** تُحدَّث هذه الوثيقة عند إضافة موصل أو نوع حدث أو قطاع جديد، أو تعديل قواعد UFIS/Mapping/Routing، أو تغيير إصدار `accountant_engine`، أو إغلاق أي فجوة بأدلة تحقق موثقة، أو عند اعتماد/تعليق أي تكامل خارجي.

---

## ملحق A — نموذج سجل اعتماد تكامل خارجي

يتوفر القالب الجاهز للنسخ والتعبئة لكل نظام خارجي جديد في [`integrations/_template.yaml`](./integrations/_template.yaml) وفق التعليمات في [`integrations/README.md`](./integrations/README.md):

```yaml
integration:
  id: ""
  name: ""
  external_product: ""
  vendor: ""
  product_version: ""
  sector: ""
  environment: "sandbox"
  connector_id: ""
  connector_type: "webhook" # webhook | rest_pull | file
  schema_versions: []
  event_types: []

scope:
  tenant_id: ""
  company_id: ""
  allowed_ledger_ids: []

security:
  authentication_method: ""
  secret_reference: ""
  secret_rotation_tested: false
  tenant_isolation_tested: false
  ledger_scope_tested: false

accounting:
  ufis_ruleset_version: ""
  mapping_version: ""
  routing_version: ""
  fx_policy: ""
  accounting_owner_approval: ""

verification:
  contract_tests: "NOT_RUN"
  connector_tests: "NOT_RUN"
  integration_tests: "NOT_RUN"
  idempotency_tests: "NOT_RUN"
  failure_recovery_tests: "NOT_RUN"
  security_tests: "NOT_RUN"
  reconciliation_tests: "NOT_RUN"
  pilot: "NOT_RUN"

approval:
  status: "DRAFT" # DRAFT | DEVELOPMENT | SANDBOX_VERIFIED | PILOT | APPROVED | SUSPENDED | RETIRED
  platform_owner: ""
  integration_owner: ""
  sector_owner: ""
  accounting_owner: ""
  security_owner: ""
  qa_owner: ""
  operations_owner: ""
  approved_at: ""
```

## ملحق B — سجل قرار الإصدار

| الحقل | القيمة |
| --- | --- |
| Release / Tag | يملأ عند الإصدار |
| Commit SHA | يملأ عند الإصدار |
| تاريخ وبيئة الاختبار | يملأ عند الاختبار |
| نتائج CI / PostgreSQL / E2E / الأمن / Docker | روابط أو مراجع النتائج |
| التكاملات المعتمدة / المعلقة | قوائم IDs |
| قرار الإصدار | `APPROVED` / `REJECTED` / `CONDITIONAL` |
| صاحب القرار وتاريخ الاعتماد | الاسم/الدور والتاريخ |
