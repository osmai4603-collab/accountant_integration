# الخطة التنفيذية الشاملة لمعالجة المشكلة المعمارية `ARCH-004`

> [!NOTE]
> **وثيقة مؤرشفة:** خطة تاريخية لمعالجة `ARCH-004`. لا تمثل دليل إغلاق أو حالة تنفيذ قيد التشغيل؛ انظر [سجلات ARD](../../ard/) و[حالة المشروع](../../../CURRENT_PROJECT_STATUS.md).

> **المشكلة المستهدفة:** `ARCH-004` — خلط طبقة النقل (`net/http`) بمنطق التطبيق والتخويل في `internal/admin` و`cmd/api`  
> **المرجع:** [ARCHITECTURE_AUDIT_REPORT_AR.md](./ARCHITECTURE_AUDIT_REPORT_AR.md) (القسم 7 — `ARCH-004`، والقسم 8 و16)  
> **الوثيقة المعمارية المرجعية:** [INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md](../../architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md)  
> **التنسيق مع الخطط السابقة:** [ARCH-001](./ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md)، [ARCH-002](./ARCH_002_REMEDIATION_EXECUTION_PLAN_AR.md)، و[ARCH-003](./ARCH_003_REMEDIATION_EXECUTION_PLAN_AR.md)  
> **المراجعة المرجعية للشيفرة:** الالتزام `20d7588` (فرع `main`)  
> **تاريخ الإعداد:** `2026-12-07`  
> **النطاق:** معالجة `ARCH-004` حصراً مع ضمان التوافق التام مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وخطط `ARCH-001`..`ARCH-003`.

---

## 1. تشخيص المشكلة وحصر مواضع خلط النقل بمنطق التطبيق في الشيفرة

ينقسم `ARCH-004` إلى **مسارين متمايزين**:

1. **تسرب منطق التحقق الأمني للموصلات إلى `cmd/api` (`Data Plane`):**
   - يحتوي `cmd/api/status.go:74-145` على منطق التوقيع الكامل (`verifyStatusSignature`, `canonicalStatusPayload`, `statusScopedSecretProvider`, `verifyStatusHMAC`): تحليل الطابع الزمني وفحص النافذة الزمنية (`DefaultTolerance`), فك `sha256=` السداسي، مقارنة HMAC بالزمن الثابت، وشرط عدم السقوط إلى أسرار عامة غير مقيدة بالنطاق.
   - يتكرر بذلك جزء كبير من منطق `internal/connectors/webhook.go` (`WebhookVerifier`) داخل `package main` في `cmd/api`، خلافاً لحدود `§2.1` في `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` التي تحصر التحقق التقني من أصالة الرسالة وسلامة المصدر داخل `internal/connectors`.
2. **خلط طبقة `net/http` بمنطق التطبيق والتخويل والتدقيق في `internal/admin` (`Control Plane`):**
   - تدمج ملفات `internal/admin/handler.go:62-175`, `events_handler.go:59-177`, `connectors.go:41-321`, `ufis_handler.go:14-334` تسجيل مسارات `http.ServeMux` وقراءة/ترميز JSON مع فحص RBAC (`h.authorizer.Require`)، وعزل الشركة (`h.tenant.RequireCompany`)، وتسجيل التدقيق الإلزامي قبل التنفيذ (`audit`/`auditDenied`)، واستدعاء المخازن وخدمات `Reconciliation` و`Replay`.
   - النتيجة: لا يمكن اختبار حالات الاستخدام الإدارية أو إعادة استخدامها (مثلاً عبر CLI أو gRPC مستقبلاً) دون `net/http` و`httptest`.

---

## 2. التوافق مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` وخطط `ARCH-001`..`ARCH-003`

### 2.1 التوافق مع المواصفة المعمارية

- **نقل `verifyStatusSignature` إلى `internal/connectors`:** يندرج مباشرة تحت مسؤولية مكون الموصلات في `§2.1` («التحقق التقني من سلامة المصدر وأصالة الرسالة») ولا يضيف أي اعتمادية جديدة على `internal/connectors` (التي تملك أصلاً `SecretProvider` و`SecretCandidate` و`ErrInvalidSignature` و`DefaultTolerance`).
- **فصل `Service` عن `Handler` داخل `internal/admin` (أو `internal/admin/http`):** يبقي `internal/admin` في **المستوى 3** كما في `§2.12` و`§5` دون تغيير اتجاه الاعتماديات، مع تطابق تام مع مبدأ فصل طبقة النقل عن بوابة التطبيق.

### 2.2 مراجعة مواضع التقاطع مع تعديلات `ARCH-001` و`ARCH-002` و`ARCH-003`

| الملف / الموضع المشترك | تعديلات `ARCH-001`..`ARCH-003` | تعديل `ARCH-004` | حالة التوافق |
| --- | --- | --- | --- |
| `cmd/api/status.go` | غير معدل في `ARCH-001`..`ARCH-003` | حذف `verifyStatusSignature` و`statusScopedSecretProvider` واستدعاء `connectors.StatusVerifier` | **متوافق تماماً** — لا تعارض |
| `cmd/admin/main.go` | `ARCH-001` يزيل `gateway`؛ `ARCH-002` ينقل `AuditStore`/`ReconciliationStore` | يظل استدعاء `admin.NewHandler(admin.Dependencies{...})` كما هو (واجهة توافقية) أو يمر عبر `admin.NewService` | **متوافق تماماً** — يحافظ على توقيع `NewHandler` لـ `cmd/admin/main.go` و`main_test.go` و`connector_p12_integration_test.go` |
| `internal/admin/connectors.go` | `ARCH-002` يفصل `ConnectorRegistration` إلى `internal/connectors` (مع aliases مؤقتة) | نقل منطق الأعمال من دوال `http.Handler` إلى `Service`؛ وتُبقي طبقة HTTP على فك الطلبات فقط | **متوافق تماماً** — يُنفَّذ بعد أو مع `ARCH-002` المرحلة 1 دون تعارض |
| `internal/admin/ufis.go` و`ufis_handler.go` | `ARCH-003` يربط `ValidateUFISDefinition` بـ `rules`/`mapping` | استدعاء `ValidateUFISDefinition` من `Service` بدلاً من داخل `http.Handler` مباشرة | **متوافق تماماً** — يعزز نظافة `ARCH-003` |
| `tests/contract/architecture_boundaries_test.go` | قواعد `ARCH-001`, `ARCH-002`, `ARCH-003` | إضافة قاعدة تمنع `cmd/api` من استيراد `crypto/hmac` أو حسابات توقيع مباشرة (أو فحص وجود `StatusVerifier` في `connectors`) | **متوافق تماماً** |

---

## 3. خارطة التنفيذ المرحلية (Phased Execution Plan)

---

### المرحلة 1: نقل منطق تحقق توقيع Status API من `cmd/api` إلى `internal/connectors`

- **الجهد التقديري:** `XS`
- **المخاطر:** منخفضة جداً (إعادة تنظيم نقية مغطاة باختبارات `cmd/api/status_test.go`)

#### الخطوات التنفيذية

1. **إنشاء `internal/connectors/status_verifier.go` (أو إضافته إلى `webhook.go`):**
   - تعريف `ScopedSecretProvider` (استبدالاً لـ `statusScopedSecretProvider` المحلية في `cmd/api/status.go:123`):

     ```go
     type ScopedSecretProvider interface {
         StatusSecretCandidates(ctx context.Context, sourceSystem, tenantID string, companyID uuid.UUID) ([]SecretCandidate, error)
     }
     ```

   - تعريف `StatusAuthRequest` (`Method`, `SourceSystem`, `EventID`, `TenantID`, `CompanyID`, `Timestamp`, `Signature`) و`StatusVerifier` (بنفس نمط `WebhookVerifier`: `Secrets`, `Tolerance`, `Now`).
   - نقل منطق التحقق من الطابع الزمني والنافذة وفك `sha256=` وبناء الحمولة المعيارية (`CanonicalStatusPayload`) والمقارنة الثابتة الزمن (`verifyHMAC`) إلى `StatusVerifier.Verify(ctx, req)` مع إعادة استخدام أخطاء `connectors` الموحدة (`ErrInvalidTimestamp`, `ErrStaleTimestamp`, `ErrInvalidSignature`, `ErrUnknownConnector`).
2. **تبسيط `cmd/api/status.go`:**
   - استبدال الأسطر `74-145` في `cmd/api/status.go` باستدعاء `verifier.Verify(r.Context(), connectors.StatusAuthRequest{...})`.
   - إزالة استيرادات `crypto/hmac`, `crypto/sha256`, `crypto/subtle`, `encoding/hex`, `strconv` من `cmd/api/status.go`.
3. **إضافة اختبارات وحدة في `internal/connectors/`:**
   - نقل/إضافة اختبارات `StatusVerifier` (توقيع صحيح، مفتاح سابق ضمن فترة السماح، نافذة منتهية، غياب `ScopedSecretProvider` يرفض بـ `ErrUnknownConnector`)، مع إبقاء `cmd/api/status_test.go` لاختبار خرائط HTTP (`200`, `400`, `401`, `404`).

#### معيار التحقق للمرحلة 1

- خلو `cmd/api/status.go` من أي منطق تشفير/HMAC.
- نجاح `go test -race -count=1 ./internal/connectors ./cmd/api`.

---

### المرحلة 2: استخراج طبقة خدمة التطبيق (`admin.Service`) وفصلها عن `net/http` في `internal/admin`

- **الجهد التقديري:** `M`
- **المخاطر:** متوسطة (حجم الملفات في `internal/admin`: 4 ملفات معالجات، لكن التوقيع العام لـ `admin.NewHandler` يظل مستقراً)

#### الخطوات التنفيذية

1. **تعريف `admin.Service` الخالي من `net/http`:**
   - إنشاء `internal/admin/service.go` (وملفات مقسمة حسب المجال: `service_events.go`, `service_reconciliation.go`, `service_connectors.go`, `service_ufis.go`) بدون استيراد `net/http`.
   - يمتلك `Service` الاعتماديات (`Dependencies`) و`authorizer` و`tenant` و`cursorSecret`.
   - تحويل الأخطاء إلى أخطاء تطبيقية واضحة (مثل `security.ErrForbidden`, `ErrInvalidRequest`, `ErrAuditFailed`, `ErrNotFound`, `ErrConflict`).
   - نقل تسلسل العمليات من المعالجات إلى `Service`:
     1. التحقق من الدور (`authorizer.Require`)، مع تسجيل `auditDenied` عند الرفض.
     2. التحقق من نطاق الشركة (`tenant.RequireCompany`)، مع تسجيل `auditDenied` عند الرفض.
     3. التحقق من صحة المدخلات (بما في ذلك `ValidateUFISDefinition` الموحدة في `ARCH-003`).
     4. تسجيل أثر التدقيق الإلزامي قبل التنفيذ (`Audit.Append`).
     5. تنفيذ العملية (`Events`, `Replay`, `Reconciliation`, `Discrepancies`, `UFIS`, `Connectors`).
2. **تحويل `Handler` في `internal/admin` إلى غلاف نقل HTTP رقيق (Thin HTTP Adapter):**
   - يحتفظ `Handler` بمرجع `*Service` و`Verifier`.
   - تقتصر دوال `http.Handler` في `handler.go`, `events_handler.go`, `connectors.go`, `ufis_handler.go` على:
     - استخراج `principal` من سياق الطلب، ومعاملات المسار/الاستعلام، وفك جسم JSON (`decode`).
     - استدعاء الدالة المقابلة في `h.service`.
     - ترجمة الخطأ المُرجع إلى رمز حالة HTTP ورسالة JSON (`mapServiceErrorToHTTP`).
   - الإبقاء على `NewHandler(deps Dependencies) (*Handler, error)` لإنشاء `Service` داخلياً ثم تغليفه بـ `Handler`؛ وبذلك لا تنكسر نقاط التركيب في `cmd/admin/main.go` و`cmd/admin/main_test.go` و`connector_p12_integration_test.go`.
3. **إضافة اختبارات وحدة صافية لـ `admin.Service`:**
   - اختبار حالات الاستخدام الإدارية (`ReplayEvent`, `CreateReconciliation`, `CreateUFISDraft`, `CreateConnectorSystem`) مباشرةً عبر استدعاء دوال `Service` دون `httptest`، مع إبقاء `handler_test.go` و`connectors_test.go` و`ufis_test.go` لاختبارات طبقة HTTP.

#### معيار التحقق للمرحلة 2

- عدم وجود أي استيراد لـ `net/http` في ملفات `service*.go` داخل `internal/admin`.
- نجاح جميع الاختبارات الحالية (`handler_test.go`, `connectors_test.go`, `ufis_test.go`, `cmd/admin/main_test.go`, `connector_p12_integration_test.go`) دون تعديل في عقود OpenAPI (`docs/api/openapi-admin.yaml`).

---

### المرحلة 3: (اختياري/هيكلي) فصل الحزمة الفرعية `internal/admin/http` وتحصين الحدود

- **الجهد التقديري:** `XS`
- **المخاطر:** منخفضة

#### الخطوات التنفيذية

1. بعد استقرار `Service`، يمكن مستقبلاً نقل غلاف HTTP إلى حزمة `internal/admin/http` (أو إبقائه داخل `internal/admin` في ملفات `*_http.go`) حسب تفضيل الفريق، مع التحقق عبر `tests/contract/architecture_boundaries_test.go` من عدم استيراد `net/http` في `internal/admin/service*.go` أو `cmd/api` لحسابات HMAC مباشرة.

#### قائمة التحقق النهائية (Verification Checklist)

- [ ] `go vet ./...`
- [ ] `go build ./...`
- [ ] `go test -race -count=1 ./internal/connectors ./cmd/api ./internal/admin ./cmd/admin ./tests/contract`
- [ ] التحقق من `docs/api/openapi-admin.yaml` و`docs/api/openapi-inbound.yaml` (عدم تغيير أي مسار أو حقل استجابة)
- [ ] التحقق من تطابق المكونات والاعتماديات مع `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` (§2.1 و§2.12).

---

## 4. ملخص المراحل والتبعيات

| المرحلة | النطاق | التوافق مع `ARCH-001`..`ARCH-003` | الأثر على `ARCH-004` |
| --- | --- | --- | --- |
| **المرحلة 1** | نقل `verifyStatusSignature` إلى `internal/connectors` | لا تداخل؛ يطابق `§2.1` في المواصفة | تنظيف `cmd/api/status.go` وإزالة تكرار منطق HMAC |
| **المرحلة 2** | فصل `admin.Service` عن `Handler` (`net/http`) داخل `internal/admin` | يحافظ على توقيع `NewHandler` لـ `cmd/admin` ويتكامل مع `ARCH-002` و`ARCH-003` | إمكانية اختبار وإعادة استخدام منطق `admin` بدون `net/http` |
| **المرحلة 3** | تثبيت قواعد العزل والتحقق في CI | يتكامل في `architecture_boundaries_test.go` | منع عودة خلط النقل بمنطق التطبيق |
