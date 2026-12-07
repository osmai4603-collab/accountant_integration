# الخطة التنفيذية الشاملة لمعالجة المشكلة المعمارية `ARCH-001`

> [!NOTE]
> **وثيقة مؤرشفة:** خطة تاريخية لمعالجة `ARCH-001`. لا تمثل الحالة الحالية أو دليل إغلاق قيد التنفيذ؛ انظر [سجلات ARD](../../ard/) و[حالة المشروع](../../../CURRENT_PROJECT_STATUS.md).

> **المشكلة المستهدفة:** `ARCH-001` — اقتران مباشر بتخزين المحرك الداخلي (`accountant_engine/storage/postgres`) وقاعدة بياناته من `cmd/admin` و`internal/engine/gateway` مع انحراف التوثيق  
> **المرجع:** [ARCHITECTURE_AUDIT_REPORT_AR.md](./ARCHITECTURE_AUDIT_REPORT_AR.md) (القسم 7 — `ARCH-001`، والقسم 15 — الانجراف بين التوثيق والشيفرة)  
> **المراجعة المرجعية للشيفرة:** الالتزام `20d7588` (فرع `main`)  
> **تاريخ الإعداد:** `2026-12-07`  
> **النطاق:** معالجة `ARCH-001` حصراً دون التوسع إلى نتائج التدقيق الأخرى (`ARCH-002`..`ARCH-008`).

---

## 1. تشخيص السبب الجذري الدقيق في الشيفرة

استناداً إلى الفحص المباشر للملفات، ينشأ `ARCH-001` من **سببين تقنيين مترابطين** و**انحرافين توثيقيين/تكوينيين**:

1. **غياب واجهة عامة لقراءة حالة عدم التكرار وتهيئة التخزين في `accountant_engine/pkg/sdk`:**
   - يوضح التعليق في `internal/engine/gateway/gateway.go:158-160` أن `sdk.Engine` لا يوفّر دالة عامة للاستعلام عن حالة الحدث (`GetStatus`)، ما اضطر `SDKGateway` و`StatusReader` إلى استهلاك `publicevents.IdempotencyStore` القادم من `storage.Ports().Events.Idempotency` و`storage.Driver()`.
   - يعتمد `internal/engine/gateway/runtime.go:10,43-47` و`internal/engine/gateway/status_source.go:9,33-34` على استيراد `github.com/osmai4603-collab/accountant_engine/storage/postgres` (وهي حزمة تخزين داخلية خارج نطاق `pkg/sdk`, `pkg/api/v1`, `pkg/spi/*`).
2. **اتصال `cmd/admin` (Control Plane) مباشرة بقاعدة بيانات المحرك:**
   - يستورد `cmd/admin/main.go:17,59` حزمة `internal/engine/gateway` ويستدعي `gateway.OpenEngineStatusSource(startupCtx, cfg.EngineAdminReadOnlyDSN)` لفتح `pgxpool` مباشر إلى قاعدة بيانات `accountant_engine`، وذلك لخدمة `reliability.NewReplayService` فقط (`Check-Before-Replay` في `internal/reliability/replay.go:65`).
   - في `internal/config/config.go:69-73`، إذا غاب `ENGINE_ADMIN_READONLY_DB_DSN` يعود النظام تلقائياً إلى `ENGINE_DB_DSN` ذي الصلاحيات الكاملة.
3. **انحراف التوثيق والتكوين:**
   - يدّعي `README.md:3` استخدام الواجهات العامة المنشورة فقط (`pkg/sdk`, `pkg/api/v1`, `pkg/spi/*`) بينما يذكر `README.md:27` استيراد `accountant_engine/storage/postgres`.
   - يدّعي `README.md:22` و`INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md:251` عزل `cmd/admin` عن المحرك، ويدّعي `configs/.env.example:26` أن قاعدة المحرك يستخدمها `cmd/worker` فقط.
   - يستخدم `deploy/compose/docker-compose.prod.yml:150` المتغير `ENGINE_DB_DSN` لخدمة `admin` بدلاً من `ENGINE_ADMIN_READONLY_DB_DSN` المعتمد في `deploy/k8s/admin-deployment.yaml:47`.

---

## 2. أهداف الخطة ومعايير النجاح

1. **إزالة التناقض الفوري** في التوثيق وملفات النشر والتكوين بحيث تعكس الواقع التشغيلي بدقة وتمنع استخدام `ENGINE_DB_DSN` كامل الصلاحيات في `admin`.
2. **فصل `cmd/admin` عن `internal/engine/gateway` وعن الاتصال المباشر بقاعدة بيانات المحرك** مع الحفاظ الكامل على ضمان `Check-Before-Replay` في `reliability.ReplayService`.
3. **حصر اعتماد `internal/engine/gateway` على الواجهات العامة المنشورة فقط (`pkg/*`)** وإزالة استيراد `accountant_engine/storage/postgres` من كود الإنتاج.
4. **تحصين الحل آلياً** عبر توسيع قواعد `tests/contract/architecture_boundaries_test.go` في CI.

---

## 3. خارطة التنفيذ المرحلية (Phased Execution Plan)

تنقسم الخطة إلى **أربع مراحل متتابعة** تفصل بين ما يمكن تنفيذه فوراً داخل مستودع `accountant_integration` وما يتطلب تنسيقاً مع المستودع الشقيق `accountant_engine`.

---

### المرحلة 0: الاحتواء الفوري وتصحيح الانحراف التوثيقي والتكويني (داخل `accountant_integration` فقط)

- **الجهد التقديري:** `XS` (يوم عمل واحد أو أقل)
- **المخاطر:** منخفضة جداً (لا تعدل منطق التشغيل أو واجهات API)

#### الخطوات التنفيذية

1. **توحيد متغير البيئة في النشر:**
   - تعديل `deploy/compose/docker-compose.prod.yml` (السطر `150` في خدمة `admin`) لاستخدام `ENGINE_ADMIN_READONLY_DB_DSN` بدلاً من `ENGINE_DB_DSN`، أسوةً بـ `deploy/k8s/admin-deployment.yaml:47-51`.
   - تحديث التعليق في `configs/.env.example:26` ليوضح أن `ENGINE_DB_DSN` مخصص لـ `cmd/worker`، وأن `cmd/admin` يستخدم `ENGINE_ADMIN_READONLY_DB_DSN` (بصلاحية `SELECT` فقط على جدول `idempotency` الخاص بالمحرك).
   - في `internal/config/config.go:69-73`: إزالة السقوط الضمني من `ENGINE_ADMIN_READONLY_DB_DSN` إلى `ENGINE_DB_DSN` في بيئة الإنتاج (`AppEnv != "local" && AppEnv != "test"` أو عند بدء `cmd/admin`) لمنع تشغيل `admin` بصلاحيات كتابة على قاعدة المحرك عن طريق الخطأ.
2. **تصحيح الانحراف التوثيقي مؤقتاً (Interim Truth Alignment):**
   - تحديث `README.md:3,22,27` و`docs/architecture/INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md:251` لتوضيح الوضع الانتقالي الحالي بدقة:
     - `cmd/admin` لا يرسل قيوداً إلى المحرك، لكنه يستعلم عن حالة عدم التكرار للقراءة فقط عبر `gateway.OpenEngineStatusSource` ريثما يتوفر منفذ خدمة/SDK عام.
     - `internal/engine/gateway` يغلف مؤقتاً `accountant_engine/storage/postgres` إلى جانب `pkg/sdk`.
3. **تضييق اختبار الحدود المعمارية مؤقتاً:**
   - تحديث `tests/contract/architecture_boundaries_test.go` لإضافة قاعدة تمنع `cmd/admin` من استيراد أي رمز تشغيلي لـ `OpenRuntime` أو `SDKGateway` (أو حصر الاستيراد المسموح مؤقتاً بـ `OpenEngineStatusSource` فقط مع تعليق `TODO(ARCH-001)`).

#### معيار التحقق للمرحلة 0

- نجاح `python3 scripts/check_docs_links.py` و`go test -race -count=1 ./internal/config ./tests/contract`.
- عدم وجود `ENGINE_DB_DSN` في تعريف خدمة `admin` ضمن `deploy/compose/docker-compose.prod.yml`.

---

### المرحلة 1: توحيد عقد قراءة الحالة في `internal/engine/port` (داخل `accountant_integration` فقط)

- **الجهد التقديري:** `S`
- **المخاطر:** منخفضة (إعادة هيكلة داخلية للواجهات بدون تغيير السلوك)

#### الخطوات التنفيذية

1. **ترقية واجهة `EngineStatusReader` إلى `internal/engine/port/port.go`:**
   - تعريف واجهة `EngineStatusReader` (أو تضمينها مع `EngineGateway`) في `internal/engine/port/port.go`:

     ```go
     type EngineStatusReader interface {
         GetStatus(ctx context.Context, companyID uuid.UUID, sourceSystem, idempotencyKey string) (EngineResult, error)
     }
     ```

   - جعل `EngineGateway` يضمّن `EngineStatusReader` للحفاظ على التوافق الكامل مع `SDKGateway`.
2. **تحديث `internal/reliability/replay.go`:**
   - استبدال الواجهة المحلية `reliability.EngineStatusReader` (الأسطر `38-40`) بالاعتماد على `port.EngineStatusReader` (أو جعلها alias متوافقاً) بحيث يصبح العقد مملوكاً لحد المحرك `internal/engine/port`.
3. **إعداد فاصل التركيب في `cmd/admin`:**
   - عزل تهيئة `EngineStatusReader` في دالة تركيب مستقلة داخل `cmd/admin` (مثلاً `cmd/admin/engine_status.go`) تقبل `port.EngineStatusReader` وفحص الجاهزية، تمهيداً لاستبدال `gateway.OpenEngineStatusSource` في المرحلة 3 دون المساس بـ `run()` أو `ReplayService`.

#### معيار التحقق للمرحلة 1

- نجاح `go build ./...` و`go test -race -count=1 ./internal/reliability ./internal/engine/... ./cmd/admin`.

---

### المرحلة 2: إزالة `accountant_engine/storage/postgres` من `internal/engine/gateway` (تعديل مشترك مع `accountant_engine`)

- **الجهد التقديري:** `M` إلى `L` (يتطلب إصداراً جديداً من `accountant_engine`، مثلاً `v1.1.0`)
- **المخاطر:** متوسطة (تعتمد على دورة إصدار المستودع الشقيق `accountant_engine`)

#### الخطوات التنفيذية

1. **في مستودع `accountant_engine` (متطلب مسبق):**
   - **2أ — إتاحة قراءة حالة عدم التكرار عبر `pkg/sdk`:** إضافة دالة عامة على `sdk.Engine` (أو عميل قراءة مخصص في `pkg/sdk`) مثل `Events().GetStatus(ctx, companyID, sourceSystem, idempotencyKey)` تُرجع حالة المعالجة دون الحاجة لوصول المستهلك إلى `storage.Ports().Events.Idempotency`.
   - **2ب — إتاحة مصنع تخزين PostgreSQL ضمن `pkg/`:** نقل أو تصدير مُنشئ التخزين و`Ping`/`Close` عبر واجهة عامة تحت `pkg/sdk` (مثل `sdk.NewPostgresEngine(ctx, dsn)` أو `pkg/storage/postgres`) بحيث لا يضطر المستهلكون لاستيراد حزمة `storage/postgres` الداخلية.
2. **في مستودع `accountant_integration`:**
   - تحديث `go.mod` إلى الإصدار الجديد من `accountant_engine`.
   - إعادة كتابة `internal/engine/gateway/runtime.go` و`gateway.go` لاستخدام `pkg/sdk` فقط في إنشاء المحرك وفحص الصحة (`HealthCheck`) وقراءة الحالة (`GetStatus`).
   - إزالة `internal/engine/gateway/status_source.go` (أو استبداله بغلاف `pkg/sdk` إذا تأخرت المرحلة 3).
   - تحديث اختبارات التكامل (`cmd/api/p2_e2e_integration_test.go`, `tests/testsupport/fixture.go`, `internal/engine/gateway/status_source_test.go`) لتستخدم الواجهة العامة الجديدة.

#### معيار التحقق للمرحلة 2

- اختفاء أي سطر `accountant_engine/storage/postgres` من جميع ملفات `internal/engine/gateway/*.go`.
- نجاح كامل حزمة `make test-race` واختبارات التكامل على PostgreSQL 16.

---

### المرحلة 3: فك اتصال `cmd/admin` المباشر بقاعدة بيانات المحرك (Control Plane Isolation)

- **الجهد التقديري:** `M`
- **المخاطر:** متوسطة (تغيّر طوبولوجيا الاتصال لـ `cmd/admin` وإعدادات النشر)

#### القرار المعماري المطلوب (خياران واضحان)

- **الخيار أ (الموصى به معمارياً):** توفير نقطة قراءة حالة عن بُعد في `accountant_engine` (HTTP/gRPC Read-Only Endpoint، مثلاً `GET /internal/v1/events/status`) أو عبر خدمة `accountant_engine` مستقلة، وتنفيذ محوّل HTTP خفيف في `accountant_integration` (مثل `internal/engine/statusclient`) ينفّذ `port.EngineStatusReader`.
  - **المزايا:** يحقق عزلاً تاماً لـ `cmd/admin` عن قاعدة بيانات المحرك، ويزيل `internal/engine/gateway` و`ENGINE_ADMIN_READONLY_DB_DSN` من `cmd/admin` نهائياً، ويطابق `README.md` و`INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` بنسبة 100%.
  - **المقايضة:** يضيف قفزة شبكة (`HTTP/gRPC`) لعملية `POST /admin/v1/events/{id}/replay` ويستلزم مصادقة خدمة-إلى-خدمة (mTLS أو HMAC/Bearer) ومهلة واضحة (`timeout`).
- **الخيار ب (إذا بقي `accountant_engine` مكتبة In-Process بلا خادم شبكة):** إبقاء الاستعلام عن حالة المحرك معزولاً عبر `cmd/worker` (مثلاً تعريض نقطة داخلية مقيدة على شبكة المراقبة/الداخلية في `cmd/worker` يستدعيها `cmd/admin` أو تنفيذ `Check-Before-Replay` في Worker عند استلام حدث `QUEUED` معاد تشغيله مع قفل تسييج).
  - **المزايا:** لا يتطلب تشغيل خادم جديد لـ `accountant_engine`، ويزيل `ENGINE_ADMIN_READONLY_DB_DSN` من `cmd/admin`.
  - **المقايضة:** ينقل مسؤولية التحقق الأولي من `ReplayService` المتزامن في `cmd/admin` إلى مسار غير متزامن أو يضيف اعتماداً شبكياً من `cmd/admin` إلى `cmd/worker`.

#### الخطوات التنفيذية (بافتراض اعتماد الخيار أ)

1. استبدال `gateway.OpenEngineStatusSource` في `cmd/admin/main.go` بمحوّل `port.EngineStatusReader` الشبكي (محمي بـ `internal/netguard` أو `TLS` ومهلة `5s`).
2. إزالة `import "github.com/osmai4603-collab/accountant_integration/internal/engine/gateway"` من `cmd/admin/main.go`.
3. إزالة `ENGINE_ADMIN_READONLY_DB_DSN` من `cmd/admin/main.go`، و`internal/config/config.go`، و`deploy/k8s/admin-deployment.yaml`، و`deploy/k8s/secret.example.yaml`، و`deploy/compose/docker-compose.prod.yml`، واستبداله بعنوان خدمة المحرك (`ENGINE_STATUS_BASE_URL` + بيانات المصادقة).
4. تحديث `README.md` و`INTEGRATION_COMPONENTS_AND_BOUNDARIES_SPEC_AR.md` لإزالة الاستثناء المؤقت من المرحلة 0 وتأكيد العزل الكامل.

---

### المرحلة 4: تحصين الحدود في CI والتحقق النهائي

- **الجهد التقديري:** `XS`
- **المخاطر:** منخفضة

#### الخطوات التنفيذية

1. تحديث `tests/contract/architecture_boundaries_test.go` لإضافة قاعدتين إلزاميتين:
   - **منع استيراد `accountant_engine/storage/*`** في كامل شجرة الإنتاج (`cmd/` و`internal/`).
   - **منع `cmd/admin`** من استيراد `internal/engine/gateway` (بمجرد إتمام المرحلة 3).
2. إضافة اختبار Fixture في `architecture_boundaries_test.go` (على غرار `TestArchitectureImportBoundariesRejectsForbiddenFixture`) يثبت فشل الاختبار إذا حاول `cmd/admin` استيراد `internal/engine/gateway` أو حاول `gateway` استيراد `accountant_engine/storage/postgres`.

#### قائمة التحقق النهائية (Verification Checklist)

- [ ] `go vet ./...`
- [ ] `go build ./...`
- [ ] `go test -race -count=1 ./tests/contract` (مع القواعد الجديدة)
- [ ] `go test -race -count=1 ./...` (مع توفر `INTEGRATION_DB_DSN` و`ENGINE_DB_DSN` منفصلين في PostgreSQL 16)
- [ ] التحقق من `tests/integration/p4_reliability_governance_test.go` (حالة `Check-Before-Replay` عند وجود قيد مرحّل بالفعل في المحرك)
- [ ] التحقق من بناء الحاويات: `make docker-build && make docker-smoke`

---

## 4. ملخص الجدول الزمني والتبعيات

| المرحلة | النطاق | التبعية الخارجية | الأثر على `ARCH-001` |
| --- | --- | --- | --- |
| **المرحلة 0** | التوثيق + `docker-compose` + `config.go` + قاعدة `contract` مؤقتة | لا يوجد | احتواء فوري + إزالة تضليل التوثيق + منع صلاحيات الكتابة في `admin` |
| **المرحلة 1** | ترقية `EngineStatusReader` إلى `internal/engine/port` | لا يوجد | توحيد العقد المجرد وتجهيز فصل `cmd/admin` |
| **المرحلة 2** | إزالة `accountant_engine/storage/postgres` من `gateway` | إصدار جديد من `accountant_engine` (`pkg/sdk`) | إنهاء الاقتران بتخزين المحرك الداخلي |
| **المرحلة 3** | فصل `cmd/admin` عن قاعدة بيانات المحرك و`gateway` | قرار معماري (خيار أ أو ب) | عزل كامل لـ Control Plane عن المحرك |
| **المرحلة 4** | قواعد حظر دائمة في `architecture_boundaries_test.go` + اختبارات CI | إتمام المراحل 2 و3 | منع عودة المشكلة مستقبلاً (`Regression Prevention`) |
