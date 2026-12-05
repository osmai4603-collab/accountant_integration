# `ARD-L1-L4` — دورة حياة السرفر (`Go Server Lifecycle`)

- **المهمة:** `L1`–`L4` (توسيع الإعدادات، حزمة `internal/server`، ربط الثنائيات، التحقق)
- **المرحلة:** البنية الأساسية لدورة حياة السرفر
- **تاريخ الإتمام:** 2026-12-02
- **الحالة عند الإغلاق:** منفذة
- **Commit:** غير متاح؛ لم يُنشأ commit ضمن طلب التنفيذ.
- **الفرع/بيئة التنفيذ:** `main`، Go 1.26.
- **التغييرات المعتمدة ذات الصلة:** `CHG-003`.

## 1. ملخص التنفيذ وحدوده

- **الالتزام بالنطاق:** أُضيفت حقول المهلات الأربعة و`DrainDelay` إلى `internal/config`، وأُنشئت حزمة `internal/server` تحوي `HealthRegistry` و`Lifecycle` و`RunHTTPServer` و`RunCleanup`. رُبطت الثنائيات الثلاثة بالحزمة، وأُضيف `WaitGroup` و`Drain` و`Cleanup` بترتيب عكسي إلى العامل.
- **الالتزام بحدود الخطة الجارية:** لم تُعدّل `internal/contracts` أو `migrations/` أو `go.mod`. التغيير على `cmd/*` محصور في دورة الحياة فقط، مع الإبقاء على مسارات العمل الحالية (`POST /v1/inbound/...` و`GET /admin/v1/events`) ومسارات الصحة القديمة.
- **التنسيق والدمج:** سُجل `CHG-003` في `docs/archive/plans/vertical_slice_impl_plan.md` وأُضيفت ملكية `internal/server/*`، مع إلزام `P2-01` و`P2-04` و`P4-04` باستخدام الحزمة بدل إعادة تعريف دورة الحياة.
- **التحقق المستقل:** أُجريت مراجعة ذاتية بعد التنفيذ؛ لا أدعي مراجعة مستقلة من منفذ آخر.

## 2. سجل الملفات والتغييرات

| الملف/المسار | نوع التغيير | وصف التغيير | علاقته بالنطاق |
| --- | --- | --- | --- |
| `internal/config/config.go` | عُدّل | إضافة `HTTPReadTimeout` و`HTTPReadHeaderTimeout` و`HTTPWriteTimeout` و`HTTPIdleTimeout` و`DrainDelay` و`WorkerHealthAddr`، مع تحقق يرفض المهلات غير الموجبة وقيم `DrainDelay` السالبة. | `L1-01` |
| `internal/config/config_test.go` | أُنشئ | اختبارات الافتراضيات (محلي/إنتاج)، التجاوز الصريح، رفض القيم السالبة والصفرية. | `L1-01` |
| `internal/server/health.go` | أُنشئ | `HealthRegistry` بحالات ذرية، وفحوص `livez`/`readyz`/`startupz`، و`ReadinessCheck` بمهلة قصيرة. | `L1-02` |
| `internal/server/lifecycle.go` | أُنشئ | `Lifecycle` مع المهلات الأربعة، `ListenAndServe` في goroutine، `SIGINT`/`SIGTERM`، `Drain`، `Shutdown`، و`RunCleanup` العكسي. | `L1-02` |
| `internal/server/health_test.go` | أُنشئ | اختبارات الفحوص وسلوك `readyz` أثناء الاستنزاف وغياب فحص الاعتمادية في `livez`. | `L4-01` |
| `internal/server/lifecycle_test.go` | أُنشئ | اختبارات المهلات، تحول `readyz` إلى `503`، إتمام الطلب قيد التنفيذ، ترتيب `Cleanup`، وتنظيف فشل الربط. | `L4-01` |
| `cmd/api/main.go` | عُدّل | إزالة `panic`، تسجيل منظم، تسجيل المسارات القياسية والقديمة، `ReadinessCheck` جاهز لـ `pgxpool`، وخطاف تنظيف. | `L2-01` |
| `cmd/admin/main.go` | عُدّل | نفس نمط `cmd/api` مع الحفاظ على مسارات `/admin/v1/health/*` وإضافة المسارات القياسية. | `L2-02` |
| `cmd/worker/main.go` | عُدّل | `WaitGroup`، إيقاف السحب ثم انتظار المهام بمهلة، `Drain`، تنظيف عكسي، خادم صحة اختياري عبر `WORKER_HEALTH_ADDR`، وأولوية للإشارة على الـ ticker مع حد أقصى دفعة واحدة قيد التنفيذ. | `L3-01` |
| `.gitignore` | عُدّل | تجاهل ثنائيات `cmd/*` المحلية (`/api`, `/admin`, `/worker`) لمنع إدراجها في المستودع. | نظافة المستودع |
| `README.md` | عُدّل | توثيق `internal/server` ومتغيرات دورة الحياة. | توثيق التنفيذ |
| `docs/archive/plans/vertical_slice_impl_plan.md` | عُدّل | تسجيل `CHG-003` وإضافة ملكية الحزمة وحدود التنسيق مع `P2` و`P4`. | توثيق التنفيذ |

## 3. إثبات معايير القبول

| معيار القبول | نوع الدليل | الدليل الفعلي/مساره | النتيجة |
| --- | --- | --- | --- |
| ضبط المهلات الأربع في `http.Server` | اختبار وحدة | `TestNewServerAppliesAllTimeouts` | محقق |
| `ListenAndServe` داخل goroutine و`ErrServerClosed` غير قاتل | مراجعة كود + اختبار تشغيل | `Lifecycle.Serve` يستخدم `errors.Is(err, http.ErrServerClosed)`، والاختبارات التشغيلية تنتهي بـ `exit=0`. | محقق |
| التقاط `SIGINT` و`SIGTERM` | اختبار تشغيل فعلي | `lifecycle-smoke.sh` أرسل `SIGTERM` للثنائيات الثلاثة وسجل `exit=0`. | محقق |
| `/readyz` يتحول إلى `503` أثناء `Drain` و`/livez` يبقى `200` | اختبار وحدة + تشغيل فعلي | `TestReadinessFlipsTo503DuringDrainWhileLivenessStays200` و`lifecycle-drain-smoke.sh` (`drain ready=503 live=200 exit=0`). | محقق |
| `Shutdown` بمهلة بدل `Close` | مراجعة كود + اختبار | `context.WithTimeout(..., shutdownGrace())` ثم `srv.Shutdown(...)`؛ لا استدعاء لـ `Close`. | محقق |
| `livez` لا يفحص أي اعتمادية خارجية | اختبار وحدة | `TestLivenessNeverChecksDependencies` يؤكد عدم استدعاء الفحص. | محقق |
| `readyz` يفحص الاعتمادية الحرجة ويفشل عند تعذرها | اختبار وحدة | `TestReadinessReportsDependencyFailure` و`TestReadinessCheckTimeout`. | محقق |
| `startupz` لا ينجح قبل اكتمال التهيئة | اختبار وحدة | `TestStartupProbe`. | محقق |
| إتمام الطلب قيد التنفيذ قبل انتهاء `Shutdown` | اختبار وحدة | `TestInFlightRequestCompletesDuringGracefulShutdown`. | محقق |
| تنفيذ `Cleanup` بترتيب عكسي | اختبار وحدة | `TestCleanupRunsInReverseOrder` و`TestRunCleanupAttemptsEveryStepAndJoinsErrors`. | محقق |
| انتظار مهام العامل الجارية عبر `WaitGroup` | مراجعة كود + بناء | `cmd/worker/main.go` يستخدم `wg.Add(1)`/`defer wg.Done()` و`wg.Wait()` بمهلة. | محقق |
| عدم بدء دفعة جديدة بعد إشارة الإيقاف | مراجعة كود | فحص `ctx.Err()` قبل كل tick وداخله، مع أولوية لمسار `ctx.Done()`. | محقق |
| عدم تضخم goroutines عند بطء المعالجة | مراجعة كود | `batchSlot` بسعة 1 يحد التنفيذ بدفعة واحدة، وتُتخطى الـ ticks أثناء الانشغال. | محقق |
| عدم تعطيل عزل `cmd/api` عن `accountant_engine` | فحص ساكن | `go list` أظهر استيرادات `cmd/api` القياسية والداخلية فقط دون `accounting_engine`. | محقق |

## 4. الاختبارات والفحوصات

| الأمر/الفحص | الغرض | النتيجة الفعلية | ملاحظات |
| --- | --- | --- | --- |
| `go build ./...` | بناء جميع الحزم والثنائيات | نجح؛ exit code `0` | — |
| `go test -race ./internal/server/... ./internal/config/... -count=1` | اختبارات دورة الحياة والإعدادات مع كاشف التسابق | نجح؛ exit code `0` | الحزمتان `ok` |
| `go test -race ./... -count=1` | كاشف التسابق على كامل المشروع | نجح؛ exit code `0` | جميع الحزم `ok` أو `no test files` |
| `gofmt -l cmd internal` | التحقق من التنسيق | لا مخرجات | — |
| `go test ./... -count=1` | عدم كسر بقية المشروع | نجح؛ exit code `0` | جميع الحزم `ok` أو `no test files` |
| `go vet ./...` | فحص ساكن | نجح؛ لا مخرجات | — |
| `git diff --check` | سلامة تنسيق الفروق | نجح؛ لا مخرجات | — |
| `go list -f '{{.Imports}}' ./cmd/api ./cmd/admin ./cmd/worker` | التحقق من العزل المعماري | لا استيراد لـ `accounting_engine` أو `sdk` | — |
| `lifecycle-smoke.sh` | تشغيل الثنائيات الثلاثة وفحص `livez`/`readyz` ثم `SIGTERM` | `api live=200 ready=200 exit=0`، `admin live=200 ready=200 exit=0`، `worker live=200 ready=200 exit=0` | يستخدم `WORKER_HEALTH_ADDR=127.0.0.1:18082` |
| `lifecycle-drain-smoke.sh` | التحقق الفعلي من `Drain` | `drain ready=503 live=200 exit=0` | `DRAIN_DELAY=2s` |
| `go run ./cmd/worker` + `SIGTERM` مع `WORKER_HEALTH_ADDR` | التحقق من مسار العامل الكامل | سجل `shutdown signal received` ثم `all in-flight worker batches completed` ثم `HTTP server stopped gracefully` ثم `worker cleanup` | لا دفعات جديدة بعد الإشارة |

- **الاختبارات التي لم تُنفذ:** لا اختبارات إجهاد أو WebSocket/Hijacked connections؛ لا توجد مسارات WebSocket في النطاق الحالي.
- **الاختبارات التي فشلت:** لا توجد إخفاقات نهائية.

## 5. التوافق والأثر الفني

- **توافق API:** بقيت مسارات `/v1/health/live` و`/v1/health/ready` و`/admin/v1/health/live` و`/admin/v1/health/ready` عاملة، وأُضيفت `/livez` و`/readyz` و`/startupz`.
- **توافق الإعدادات:** جميع الحقول الجديدة لها افتراضيات آمنة، ولا تكسر استدعاءات `config.Load(...)` الحالية. `DRAIN_DELAY=0s` مسموح صراحةً للاختبارات والتشغيل المحلي.
- **الأمن والثوابت الحرجة:** رُفضت المهلات غير الموجبة، ولا يستخدم `livez` أي اعتمادية خارجية. لا أسرار أو بيانات اعتماد في الكود أو السجلات.
- **الأداء:** لا تغيير على مسار المعالجة؛ أُضيفت فحوص خفيفة وخادم صحة عامل اختياري معطّل افتراضياً.

## 6. النواقص والمخاطر

- `ReadinessCheck` في `cmd/api` و`cmd/admin` ما زال no-op حتى ربط `pgxpool` في `P2-01`/`P4-04`.
- خطاطيف تنظيف موارد العامل (`IntegrationDB`, `EngineDB`, `SDKGateway`) placeholders حتى `P2-04`؛ الترتيب العكسي مثبت ومختبر، لكن الإغلاق الفعلي غير مربوط بعد.
- خادم صحة العامل معطّل افتراضياً (`WORKER_HEALTH_ADDR` فارغ) لتفادي تعارض المنفذ محلياً؛ يجب ضبطه صراحةً عند النشر في Kubernetes.
- `Shutdown` لا يغلق اتصالات `Hijacked` (WebSocket)؛ لا توجد اتصالات كهذه حالياً، ويجب معالجتها يدوياً عند إضافتها.
