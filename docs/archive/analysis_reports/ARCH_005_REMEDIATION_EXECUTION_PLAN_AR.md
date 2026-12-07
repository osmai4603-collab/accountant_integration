# الخطة التنفيذية الشاملة لمعالجة المشكلة المعمارية `ARCH-005`

> [!NOTE]
> **وثيقة مؤرشفة:** خطة تاريخية لمعالجة `ARCH-005`. لا تمثل دليل إغلاق أو حالة تنفيذ قيد التشغيل؛ انظر [سجلات ARD](../../ard/) و[حالة المشروع](../../../CURRENT_PROJECT_STATUS.md).

> **المشكلة المستهدفة:** `ARCH-005` — خطر توقف طابور المفتاح الترتيبي (`Head-of-Line Blocking`) في `Sequential Convoy`  
> **المرجع:** [ARCHITECTURE_AUDIT_REPORT_AR.md](./ARCHITECTURE_AUDIT_REPORT_AR.md) (القسم 7 — `ARCH-005`، والقسم 16 و18)  
> **الوثيقة المعمارية المرجعية:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)  
> **التنسيق مع الخطط السابقة:** [ARCH-001](./ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md)، [ARCH-002](./ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md)، [ARCH-003](./ARCH_003_REMEDIATION_EXECUTION_PLAN_AR.md)، و[ARCH-004](./ARCH_004_REMEDIATION_EXECUTION_PLAN_AR.md)  
> **المراجعة المرجعية للشيفرة:** الالتزام `20d7588` (فرع `main`) مع مراعاة وجود `orchestration.ClaimPolicy` في `ClaimNext`  
> **تاريخ الإعداد:** `2026-12-07`  
> **النطاق:** معالجة `ARCH-005` حصراً مع الحفاظ التام على التوافق مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وخطط `ARCH-001`..`ARCH-004`.

---

## 1. تشخيص المشكلة وحصر الدليل الفعلي والدليل المضاد

1. **السلوك المرصود في الشيفرة:**
   - في `internal/persistence/postgres/ingestion/lifecycle_store.go:53-59`، يمنع استعلام `ClaimNext` سحب أي حدث `q` يحمل `ordering_key` إذا وُجد حدث أقدم `prior` بنفس `ordering_key` في حالة ليست ضمن `('POSTED', 'REJECTED', 'NO_FINANCIAL_IMPACT')`.
   - الحالات `TERMINAL_FAILED` و`ENGINE_REJECTED` و`RECONCILIATION_REQUIRED` ليست ضمن الاستثناءات.
2. **الحقيقة المثبتة من اختبارات التكامل (الدليل المضاد الحاسم):**
   - يختبر `internal/persistence/postgres/schema/p2_postgres_integration_test.go:185-187` هذا السلوك صراحةً كشرط نجاح:
     `later convoy item should remain blocked after TERMINAL_FAILED`.
   - **الخلاصة التصميمية:** حظر الأحداث اللاحقة عند فشل الحدث الأقدم في نفس `ordering_key` **مقصود معمارياً** للحفاظ على الترتيب المحاسبي الصارم (مثل تسلسل حركات مستند أو مخزون). لذا فإن «إلغاء الحظر تلقائياً» في `ClaimNext` يُعدّ كسراً لمتطلب نطاقي مختبر.
3. **الفجوة الحقيقية التي تسبب الخطر التشغيلي (`ARCH-005`):**
   - **غياب الرصد والتنبيه (`Observability Blind Spot`):** لا يعرض `OperationalSnapshot` (`internal/observability/metrics.go:19-27`) ولا `OperationalMetricsStore` (`internal/persistence/postgres/reliability/operational_metrics.go`) أي مقياس لعدد المفاتيح المتوقفة (`StalledConvoyKeys`) أو الأحداث المحتجزة خلفها (`BlockedConvoyEvents`)، ولا يوجد تنبيه في `deploy/monitoring/alerts.yaml`.
   - **غياب آلية فك احتجاز محكومة للمشغّل (`Controlled Convoy Unblock`):** إذا دخل الحدث الرأسي في `TERMINAL_FAILED` أو `ENGINE_REJECTED` وتعذّر إصلاحه فوراً، لا يملك المشغّل طريقة موثقة ومدققة لتجاوز حظر ذلك الحدث (بوسم `convoy_unblocked` أو فك ارتباطه بـ `ordering_key` مع حفظ سجل التدقيق) دون تعديل قاعدة البيانات يدوياً.
   - **غياب ضوابط جودة `ordering_key` عند الاستيعاب (`internal/ingestion/service.go:83,142`):** يقبل `Service.Accept` أي سلسلة نصية كـ `ordering_key` دون حد طول أو توثيق لنطاق المفتاح (فإذا أرسل نظام قطاعي `company_id` كمفتاح ترتيبي، سيتوقف طابور الشركة كاملة عند أول فشل).

---

## 2. التوافق مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وخطط `ARCH-001`..`ARCH-004`

| الموضع / المكون | علاقته بـ `ARCH-001`..`ARCH-004` | تصميم `ARCH-005` المتوافق | التوافق مع المواصفة المعمارية |
| --- | --- | --- | --- |
| `internal/orchestration` و`lifecycle_store.go` | يبني على `orchestration.ClaimPolicy` المعتمد في `ARCH-002` | إبقاء الحظر الافتراضي لـ `TERMINAL_FAILED`/`ENGINE_REJECTED` كما هو، مع استثناء الأحداث المعلّمة صراحةً بـ `convoy_bypassed_at IS NOT NULL` (أو ما يعادلها) | يطابق `§2.9` (`orchestration` تملك سياسة `Sequential Convoy`) و`§2.13` (SQL ينفذ السياسة فقط) |
| `internal/observability` و`persistence/postgres/reliability` | لا تعارض مع `ARCH-001`..`ARCH-004` | إضافة `StalledConvoys` و`BlockedConvoyEvents` إلى `OperationalSnapshot` و`OperationalMetricsStore` | يطابق `§2.13` (`observability` المستوى 1 دون منطق أعمال) |
| `internal/admin` (`Service` + `Handler`) | يتكامل مع فصل `admin.Service` عن `Handler` في `ARCH-004` ومع `AuditStore` في `persistence/postgres/security` (`ARCH-002`) | إضافة حالة استخدام `UnblockConvoy` في `admin.Service` محمية بدور `RoleReplayOperator` + `TenantGuard` + `Audit.Append` قبل التنفيذ | يطابق `§2.12` (صلاحيات `REPLAY_OPERATOR` وسجل تدقيق غير قابل للتعديل) |
| `internal/ingestion/service.go` | غير معدل في `ARCH-001`..`ARCH-004` | التحقق الشكلي من طول/صيغة `ordering_key` في `Accept` دون افتراضات محاسبية | يطابق `§2.2` (التحقق الأولي من الهوية والبيانات عند الدخول) |
| `docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` | يتكامل مع تحديثات `ARCH-001` و`ARCH-003` | توثيق سياسة `Sequential Convoy` وحق المشغّل المحكوم في فك الاحتجاز في `§2.9` و`§2.12` | لا ينشئ أي اعتمادية جديدة أو دورة (`0 SCC`) |

---

## 3. خارطة التنفيذ المرحلية (Phased Execution Plan)

---

### المرحلة 1: رصد وتنبيه توقف القوافل (`Convoy Stall Observability & Alerting`)

- **الجهد التقديري:** `S`
- **المخاطر:** منخفضة جداً (قراءة فقط؛ لا تعدل مسار المعالجة)

#### الخطوات التنفيذية

1. **توسيع `OperationalSnapshot` في `internal/observability/metrics.go`:**
   - إضافة حقلين:
     - `StalledConvoyKeys int64` (عدد مفاتيح `ordering_key` التي لديها حدث أقدم في `TERMINAL_FAILED` أو `ENGINE_REJECTED` أو `RECONCILIATION_REQUIRED` وله أحداث لاحقة منتظرة في `ACCEPTED`/`QUEUED`/`RETRY_WAIT`).
     - `BlockedConvoyEvents int64` (إجمالي الأحداث المنتظرة المحتجزة خلف قافلة متوقفة).
   - تصدير مقياسي Prometheus في `MetricsHandler`:
     - `accountant_integration_stalled_convoy_keys`
     - `accountant_integration_blocked_convoy_events`
2. **تنفيذ الاستعلام في `internal/persistence/postgres/reliability/operational_metrics.go`:**
   - استعلام خفيف يستفيد من الفهرس الجزئي `idx_inbox_events_ordering_key_active` (`migrations/000002_align_lifecycle_and_idempotency.up.sql:95-97`).
3. **إضافة تنبيهات التشغيل في `deploy/monitoring/alerts.yaml`:**
   - تنبيه `AccountantIntegrationConvoyStalled` (`accountant_integration_blocked_convoy_events > 0` لمدة `5m`، شدة `warning`/`critical`) يوجه المشغّل لفحص الحدث الرأسي وإجراء `Replay` أو فك الاحتجاز المحكوم.

#### معيار التحقق للمرحلة 1

- نجاح اختبارات `internal/observability` و`internal/persistence/postgres/reliability` وتصدير المقياسين في `/metrics`.

---

### المرحلة 2: آلية فك احتجاز القافلة المحكومة للمشغّل (`Controlled Convoy Unblock`)

- **الجهد التقديري:** `M`
- **المخاطر:** متوسطة (تعديل مخطط DB بهجرة جديدة `000015`؛ يجب أن تكون idempotent وقابلة للتراجع)

#### الخطوات التنفيذية

1. **هجرة قاعدة البيانات `migrations/000015_convoy_unblock_audit.up.sql` (و`.down.sql`):**
   - إضافة عمود `convoy_bypassed_at TIMESTAMPTZ` (يسمح بـ `NULL`) على جدول `inbox_events` مع فهرس جزئي داعم لـ `ClaimNext`.
   - **قاعدة الأمان:** لا يُسمح بتعيين `convoy_bypassed_at` إلا للأحداث في حالتي `TERMINAL_FAILED` أو `ENGINE_REJECTED` (أو عبر CAS صريح).
2. **تحديث استعلام `ClaimNext` في `internal/persistence/postgres/ingestion/lifecycle_store.go:53-59`:**
   - تعديل شرط المنع ليصبح:

     ```sql
     AND prior.convoy_bypassed_at IS NULL
     AND prior.status NOT IN ('POSTED', 'REJECTED', 'NO_FINANCIAL_IMPACT')
     ```

   - يحافظ ذلك 100% على السلوك الافتراضي المختبر في `p2_postgres_integration_test.go:185-187` (يبقى الحدث اللاحق محجوزاً ما لم يأذن المشغّل صراحةً بتجاوز الرأس المتعثر).
3. **إضافة حالة استخدام `BypassConvoyBlock` في `internal/admin` (متوافقة مع `ARCH-004`):**
   - في `admin.Service` (`ARCH-004`): دالة `BypassConvoyBlock(ctx, principal, companyID, eventID, reason)`:
     - تتطلب دور `security.RoleReplayOperator` + فحص `tenant.RequireCompany`.
     - تشترط وجود `reason` غير فارغ (مثل `Replay`).
     - تسجل أثر تدقيق غير قابل للتعديل (`Audit.Append` لحدث `CONVOY_BLOCK_BYPASSED` قبل التنفيذ).
     - تنفذ تحديث `convoy_bypassed_at = NOW()` في المخزن بشرط أن يكون الحدث في `TERMINAL_FAILED` أو `ENGINE_REJECTED` وبحفظ `version = version + 1`.
   - تسجيل المسار `POST /admin/v1/events/{id}/bypass-convoy` في `admin.Handler` وتوثيقه في `docs/api/openapi-admin.yaml`.

#### معيار التحقق للمرحلة 2

- بقاء اختبار `p2_postgres_integration_test.go:185-187` ناجحاً بدون أي تعديل.
- اختبار تكامل جديد يثبت: (1) الحدث اللاحق محجوز عند `TERMINAL_FAILED`، (2) بعد استدعاء `BypassConvoyBlock` مع سجل تدقيق، يتمكن `ClaimNext` من سحب الحدث اللاحق بنجاح.
- اختبار `swagger-cli validate docs/api/openapi-admin.yaml` وتمرير هجرة `000015` ذهاباً وإياباً (`up`/`down`).

---

### المرحلة 3: ضبط حدود `ordering_key` في الاستيعاب وتوثيق السياسة

- **الجهد التقديري:** `XS`
- **المخاطر:** منخفضة جداً

#### الخطوات التنفيذية

1. **تحقق حدود `ordering_key` في `internal/ingestion/service.go`:**
   - فرض حد أقصى معقول لطول `wire.OrderingKey` (مثلاً `<= 256` حرفاً بعد `TrimSpace`) ورفض القيم الأطول بـ `ErrInvalidInbound`.
2. **تحديث التوثيق المعماري:**
   - توثيق سياسة `Sequential Convoy` في `docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` (§2.2 و§2.9 و§2.12):
     - التوصية بأن يكون `ordering_key` على مستوى الكيان/المستند (`document_id` / `register_id`) وليس على مستوى الشركة كاملة لتفادي HoL Blocking واسع النطاق.
     - توثيق سلوك التوقف الافتراضي عند `TERMINAL_FAILED`/`ENGINE_REJECTED` وآلية التجاوز اليدوي المدققة (`BypassConvoyBlock`).

#### قائمة التحقق النهائية (Verification Checklist)

- [ ] `go vet ./...` و`go build ./...`
- [ ] `go test -race -count=1 ./internal/ingestion ./internal/observability ./internal/admin ./tests/contract`
- [ ] `go test -race -count=1 ./internal/persistence/postgres/... ./tests/integration` (مع PostgreSQL 16 وتطبيق هجرة `000015`)
- [ ] `npx -y @apidevtools/swagger-cli validate docs/api/openapi-admin.yaml`
- [ ] `python3 scripts/check_docs_links.py`
