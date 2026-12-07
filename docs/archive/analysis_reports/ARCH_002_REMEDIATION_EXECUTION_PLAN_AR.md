# الخطة التنفيذية الشاملة لمعالجة المشكلة المعمارية `ARCH-002`

> [!NOTE]
> **وثيقة مؤرشفة:** خطة تاريخية لمعالجة `ARCH-002`. لا تمثل الحالة الحالية أو دليل إغلاق قيد التنفيذ؛ انظر [سجلات ARD](../../ard/) و[حالة المشروع](../../../CURRENT_PROJECT_STATUS.md).

> **المشكلة المستهدفة:** `ARCH-002` — تسرب منطق الأعمال وتنسيق الآثار الجانبية إلى `internal/persistence/postgres/*` وتداخل حزم المحوّلات  
> **المرجع:** [ARCHITECTURE_AUDIT_REPORT_AR.md](./ARCHITECTURE_AUDIT_REPORT_AR.md) (القسم 7 — `ARCH-002`، والأقسام 8 و9 و10 و15)  
> **التنسيق مع `ARCH-001`:** راجع [ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md](./ARCH_001_REMEDIATION_EXECUTION_PLAN_AR.md) لمواضع التقاطع المشتركة  
> **المراجعة المرجعية للشيفرة:** الالتزام `20d7588` (فرع `main`)  
> **تاريخ الإعداد:** `2026-12-07`  
> **النطاق:** معالجة `ARCH-002` حصراً دون التوسع إلى نتائج التدقيق الأخرى (`ARCH-003`..`ARCH-008`).

---

## 1. تشخيص المشكلة وحصر التبعيات المتقاطعة في الشيفرة

يكشف الفحص الميداني لطبقة `internal/persistence/postgres/*` عن **خمسة مواضع خرق** للحدود الموصوفة في `INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` (§2.13 و§5):

1. **تموضع خاطئ لـ `StatusStore` (`cmd/api -> persistence/postgres/admin`):**
   - يوجد `internal/persistence/postgres/admin/status_store.go` داخل حزمة `admin` التخزينية رغم أنه ينفذ استعلام حالة `ingestion.StatusService` لـ **Data Plane**.
   - يجبر ذلك `cmd/api/main.go:18,78` على استيراد `internal/persistence/postgres/admin`.
   - المستدعون المتأثرون: `cmd/api/main.go:18,78`، `internal/persistence/postgres/admin/status_store_integration_test.go:20`.
2. **تموضع خاطئ لـ `AuditStore` و`ReconciliationStore` (`cmd/admin -> persistence/postgres/orchestration`):**
   - يوجد `audit_store.go` (منفّذ `security.AuditLogStore`) و`reconciliation_store.go` (منفّذ `reconciliation`) داخل `internal/persistence/postgres/orchestration`، ما يرفع `Ce` لها إلى `9` (`I = 0.82`).
   - يجبر ذلك `cmd/admin/main.go:20,96,102` (Control Plane) على استيراد `persistence/postgres/orchestration`.
   - المستدعون المتأثرون: `cmd/admin/main.go:20,96,102`، `tests/integration/p4_reliability_governance_test.go:17,336,394`، `internal/persistence/postgres/connectors/connector_p12_integration_test.go:22,223`، `internal/persistence/postgres/ufis/ufis_admin_store_integration_test.go:16,122`، `internal/persistence/postgres/orchestration/reconciliation_store_integration_test.go`، `tests/integration/p9_security_hardening_test.go`، `tests/integration/ufis_verification_test.go`، `tests/testsupport/fixture.go`.
3. **اعتماد محوّل على محوّل شقيق + منطق أعمال داخل SQL في `ReplayStore`:**
   - ينشئ `internal/persistence/postgres/admin/replay_store.go:56-65` مثيلاً من `ingestionpostgres.NewLifecycleStore(s.pool)` داخل `MarkReplayPosted` (تبعية أفقية `postgres/admin -> postgres/ingestion`).
   - تنفذ `ReplayStore.QueueReplay` (`replay_store.go:69-120`) قواعد أهلية الحالات، وقرار الانتقال (`RETRY_WAIT` مقابل `QUEUED`)، وتعديل `idempotency_key` داخل JSONB لـ `envelope` عبر `jsonb_set`.
4. **استيراد `internal/admin` (المستوى 3) من محوّل `persistence/postgres/connectors`:**
   - يستورد `internal/persistence/postgres/connectors/connector_admin_store.go:15` حزمة `internal/admin` فقط لاستخدام `admin.ConnectorRegistration` وأخطاء `ErrConnectorSystemNotFound` و`ErrConnectorStateConflict`.
5. **تسرب منطق `Sequential Convoy` وتنسيق الآثار الجانبية إلى `LifecycleStore`:**
   - يضمّن `internal/persistence/postgres/ingestion/lifecycle_store.go:40-62` منطق `Sequential Convoy` (`ordering_key`) والتحقق من `posting_sets` وحساب `retry_attempt` داخل SQL.
   - تنسق `LifecycleStore.Transition` (`lifecycle_store.go:147-161`) الآثار الجانبية تلقائياً (`recordAttempt`, `recordSubmission`, `recordDeadLetter`, `enqueueTerminalNotification` إلى `outbox_messages`) بدلاً من تلقي نية صريحة من `orchestration`.

---

## 2. مراجعة مواضع التقاطع والتعديل المشترك مع خطة `ARCH-001`

قبل تنفيذ أي تعديل، يجب ضبط **ثلاث نقاط تقاطع مباشرة** بين خطتي `ARCH-001` و`ARCH-002` لمنع تعارض التعديلات أو كسر البناء:

| الملف المشترك | تعديل `ARCH-001` | تعديل `ARCH-002` | قاعدة التنسيق المعتمدة |
| --- | --- | --- | --- |
| `cmd/admin/main.go` | إزالة `internal/engine/gateway` واستبدال `OpenEngineStatusSource` بعقد `port.EngineStatusReader` (المرحلة 1 و3 من `ARCH-001`) | تغيير `import` في السطر `20` واستبدال `orchestrationpostgres.NewReconciliationStore` و`NewAuditStore` بحزم `persistence/postgres/reconciliation` و`persistence/postgres/security` | تُنفّذ تعديلات `import` في `cmd/admin/main.go` بشكل متسلسل أو في فرع واحد؛ النتيجة النهائية: خلو `cmd/admin` من `gateway` ومن `postgres/orchestration` معاً |
| `internal/reliability/replay.go` | ترقية `EngineStatusReader` إلى `internal/engine/port` واعتماد `port.EngineStatusReader` | نقل منطق قرار `Replay` (تحديد الحالة الهدف وتدوير المفتاح) من `ReplayStore` إلى `ReplayService` | يحافظ `ReplayService` على نفس توقيع `NewReplayService(store, engine)`؛ لا يغيّر `ARCH-002` واجهة `port.EngineStatusReader` |
| `tests/contract/architecture_boundaries_test.go` | إضافة قواعد حظر `accountant_engine/storage/*` و`cmd/admin -> engine/gateway` | إضافة قواعد حظر `postgres/<x> -> postgres/<y>`، و`postgres/connectors -> internal/admin`، و`cmd/api -> postgres/admin`، و`cmd/admin -> postgres/orchestration` | توحيد فحص القواعد في جدول (`slice` من القواعد) داخل `findArchitectureViolations` لتتراكم قواعد `ARCH-001` و`ARCH-002` دون تعارض |

---

## 3. خارطة التنفيذ المرحلية (Phased Execution Plan)

تُنفّذ الخطة على **أربع مراحل** مرتبة من الأقل مخاطرةً والأعلى عائداً معمارياً إلى إعادة الهيكلة الأعمق في طبقة التخزين.

---

### المرحلة 1: إعادة تموضع مخازن التخزين وفك الترابط العابر للمستويات (نقل ملفات دون تغيير SQL)

- **الجهد التقديري:** `S`
- **المخاطر:** منخفضة (تغيير مسارات `package`/`import` فقط دون تغيير سلوك أو مخطط DB)

#### الخطوات التنفيذية

1. **نقل `StatusStore` إلى `internal/persistence/postgres/ingestion`:**
   - نقل `internal/persistence/postgres/admin/status_store.go` و`status_store_integration_test.go` إلى `internal/persistence/postgres/ingestion/` (تغيير `package admin` إلى `package ingestion`).
   - تحديث `cmd/api/main.go`: إزالة `adminpostgres` (السطر `18`) واستدعاء `ingestionpostgres.NewStatusStore(integrationPool)` في السطر `78`.
2. **نقل `AuditStore` و`ReconciliationStore` من `persistence/postgres/orchestration`:**
   - إنشاء `internal/persistence/postgres/security/audit_store.go` بنقل `audit_store.go` من `postgres/orchestration`.
   - إنشاء `internal/persistence/postgres/reconciliation/reconciliation_store.go` (مع `reconciliation_store_integration_test.go`) بنقل الملفات من `postgres/orchestration`.
   - تحديث كافة المستدعين:
     - `cmd/admin/main.go:20,96,102` (بالتنسيق مع تعديلات `ARCH-001` على `cmd/admin/main.go`).
     - `internal/persistence/postgres/connectors/connector_p12_integration_test.go:22,223`.
     - `internal/persistence/postgres/ufis/ufis_admin_store_integration_test.go:16,122`.
     - `tests/integration/p4_reliability_governance_test.go:17,336,394`.
     - أي مراجع متبقية في `tests/integration/` و`tests/testsupport/fixture.go`.
3. **فك اعتماد `persistence/postgres/connectors` على `internal/admin`:**
   - نقل `ConnectorRegistration` و`ErrConnectorSystemNotFound` و`ErrConnectorStateConflict` (أو تعريفها في `internal/connectors/admin_types.go`) مع إبقاء `type ... = ...` aliases مؤقتة في `internal/admin/connectors.go` لضمان التوافق الخلفي.
   - تحديث `internal/persistence/postgres/connectors/connector_admin_store.go` ليستورد `internal/connectors` فقط (إزالة `import .../internal/admin`).

#### معيار التحقق للمرحلة 1

- `cmd/api` لا يستورد `persistence/postgres/admin`.
- `cmd/admin` لا يستورد `persistence/postgres/orchestration`.
- `persistence/postgres/connectors` لا يستورد `internal/admin`.
- نجاح `go build ./...` و`go test -race -count=1 ./...`.

---

### المرحلة 2: فك اعتماد `postgres/admin` على `postgres/ingestion` ونقل منطق `Replay` إلى `internal/reliability`

- **الجهد التقديري:** `M`
- **المخاطر:** متوسطة (تمس مسار `Replay`؛ مغطاة باختبارات `p4_reliability_governance_test.go`)

#### الخطوات التنفيذية

1. **فصل `MarkReplayPosted` عن `ingestionpostgres.NewLifecycleStore`:**
   - في `internal/reliability/replay.go`: تحديث `ReplayStore` (أو حقن `orchestration.LifecycleStore` / منفذ انتقال مخصص) بحيث يستدعي `ReplayService.Replay` الانتقال مباشرة عبر منفذ الانتقال المحقون في `cmd/admin/main.go`، أو حقن واجهة `LifecycleTransitioner` في `NewReplayService` بدلاً من إنشاء `LifecycleStore` داخل `ReplayStore.MarkReplayPosted` (`replay_store.go:56-65`).
   - إزالة `import ingestionpostgres` و`import .../internal/orchestration` من `internal/persistence/postgres/admin/replay_store.go`.
2. **نقل قواعد قرار `Replay` من SQL إلى `reliability.ReplayService`:**
   - نقل منطق تحديد الحالة الهدف (`QUEUED` مقابل `RETRY_WAIT` عند `RECONCILIATION_REQUIRED`) والتحقق من `contracts.ValidateTransition` وبناء المفتاح المدوَّر (`newKey`) من `replay_store.go:69-108` إلى `reliability.ReplayService.Replay`.
   - اختزال دور `ReplayStore.QueueReplay` إلى عملية تخزين صرفة تنفّذ `UPDATE` مشروطاً بـ `version` و`fencing_token` وتُرجع خطأ `ErrReplayConflict` (يُترجم من `pgx.ErrNoRows`) دون احتواء قواعد انتقال حالات.

#### معيار التحقق للمرحلة 2

- خلو `internal/persistence/postgres/admin` من استيراد `persistence/postgres/ingestion`.
- اختبارات وحدة جديدة في `internal/reliability/replay_test.go` تتحقق من منطق `RECONCILIATION_REQUIRED -> RETRY_WAIT` وتدوير المفتاح بدون قاعدة بيانات.
- نجاح `TestP4...` في `tests/integration/p4_reliability_governance_test.go` ضد PostgreSQL 16.

---

### المرحلة 3: عزل تنسيق الآثار الجانبية ومنطق `Sequential Convoy` عن `LifecycleStore`

- **الجهد التقديري:** `M` إلى `L`
- **المخاطر:** متوسطة–عالية (تمس المسار الساخن لـ `cmd/worker` وذرية المعاملات، لذا يجب الحفاظ على ذرية `tx` واحدة)

#### الخطوات التنفيذية

1. **جعل الآثار الجانبية (`DeadLetter`, `OutboxNotification`) نية صريحة في `EventTransition`:**
   - في `internal/orchestration/processor.go` (`EventTransition`): إضافة حقول نية صريحة (مثل `RecordDeadLetter bool` و`EnqueueNotification bool` أو `SideEffects`), بحيث يقرر `orchestration.Processor` و`UFISProcessor` متى يُسجَّل DLQ أو يُدرج إشعار `Outbox` وفق قواعد النطاق.
   - في `internal/persistence/postgres/ingestion/lifecycle_store.go:147-161`: إزالة الشروط المضمنة (`if transition.To == contracts.StatusTerminalFailed || ...`) واستبدالها بتنفيذ النية الصريحة الممررة داخل نفس معاملة SQL (`tx`) للحفاظ على الذرية (Atomicity) دون أن يمتلك محوّل التخزين قرار الأعمال.
2. **فصل مواصفات استعلام `ClaimNext` عن قواعد `orchestration`:**
   - تعريف معايير السحب (`ClaimPolicy`: الحالات المؤهلة، وحالات `ordering_key` غير المانعة) في `internal/orchestration` وتمريرها إلى `LifecycleStore.ClaimNext` كمعاملات أو خيارات، بدلاً من ترميزها الصلب داخل SQL في `lifecycle_store.go:44-59`.
   - التحقق من أن استعلام `posting_sets` في السطر `49` يظل معزولاً أو موثقاً كجزء من عقد الاسترداد (`UFIS`) عند تفعيله.

#### معيار التحقق للمرحلة 3

- نجاح اختبارات `tests/integration/p15_soak_test.go` و`tests/e2e/sale_completed_e2e_test.go` و`tests/integration/p4_reliability_governance_test.go` تحت `-race`.
- اختبار وحدة في `internal/orchestration` يثبت تحديد نية `Outbox` و`DLQ` قبل استدعاء المخزن.

---

### المرحلة 4: تحصين الحدود المعمارية لطبقة التخزين في CI

- **الجهد التقديري:** `XS`
- **المخاطر:** منخفضة

#### الخطوات التنفيذية

1. تحديث `tests/contract/architecture_boundaries_test.go` (بالتكامل مع قواعد `ARCH-001`) لإضافة القواعد التالية:
   - **منع الاعتماد الأفقي بين محولات التخزين:** أي حزمة تحت `internal/persistence/postgres/<A>` يُمنع عليها استيراد `internal/persistence/postgres/<B>` (باستثناء `testutil` في الاختبارات).
   - **منع محولات التخزين من استيراد الطبقة التطبيقية `internal/admin`:** باستثناء `internal/persistence/postgres/admin` و`internal/persistence/postgres/ufis` (أو نقل عقود `UFIS` لاحقاً).
   - **عزل مستويات التشغيل:** منع `cmd/api` من استيراد `internal/persistence/postgres/admin`، ومنع `cmd/admin` من استيراد `internal/persistence/postgres/orchestration`.
2. إضافة اختبارات Fixture سلبية في `tests/contract/architecture_boundaries_test.go` للتحقق من رفض هذه التبعيات تلقائياً.

#### قائمة التحقق النهائية (Verification Checklist)

- [ ] `go vet ./...`
- [ ] `go build ./...`
- [ ] `go test -race -count=1 ./tests/contract` (مع قواعد `ARCH-001` + `ARCH-002`)
- [ ] `go test -race -count=1 ./...` (تشمل PostgreSQL 16 لـ `internal/persistence/postgres/...`, `tests/integration`, `tests/e2e`)
- [ ] مطابقة رسم التبعيات عبر `go list -json ./cmd/... ./internal/...` للتأكد من انخفاض `Ce` في `postgres/orchestration` و`postgres/admin` واختفاء التبعيات العابرة للمستويات.

---

## 4. ملخص المراحل والتبعيات

| المرحلة | النطاق | الاعتماد على `ARCH-001` | الأثر على `ARCH-002` |
| --- | --- | --- | --- |
| **المرحلة 1** | نقل `StatusStore`, `AuditStore`, `ReconciliationStore` وفصل `postgres/connectors` عن `admin` | تنسيق تعديل `cmd/admin/main.go` فقط | إزالة `cmd/api -> postgres/admin` و`cmd/admin -> postgres/orchestration` و`postgres/connectors -> admin` |
| **المرحلة 2** | فصل `ReplayStore` عن `postgres/ingestion` ونقل قرار `Replay` لـ `reliability` | تشارك `internal/reliability/replay.go` | إنهاء التبعية الأفقية `postgres/admin -> postgres/ingestion` |
| **المرحلة 3** | نقل قرار الآثار الجانبية ومعايير السحب من `LifecycleStore` إلى `orchestration` | لا يوجد | إزالة منطق الأعمال والتنسيق الضمني من `LifecycleStore` مع بقاء الذرية |
| **المرحلة 4** | إضافة قواعد الحظر في `architecture_boundaries_test.go` | دمج جدول القواعد في نفس الملف | منع عودة تداخل المحوّلات مستقبلاً |
