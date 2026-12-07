# المرحلة `P1` — فك الاقتران التشغيلي وتحسين المسار الحرج لـ UFIS

> [!NOTE]
> **وثيقة مؤرشفة:** تفاصيل التنفيذ تاريخية بعد إغلاق الخطة. راجع [الخطة الرئيسية](../architecture_remediation_v2_impl_plan.md) و[حالة المشروع المعتمدة](../../../../CURRENT_PROJECT_STATUS.md).

- **الخطة الأم:** [architecture_remediation_v2_impl_plan.md](../architecture_remediation_v2_impl_plan.md)
- **الاعتمادية:** لا شيء (نقطة البداية).
- **المهام:** `P1-01`، `P1-02` (مجموعة التوازي `G-P1`: مسموح بالتنفيذ المتوازي لعدم تداخل الملفات).

---

## `P1-01` — فك اقتران جاهزية وإقلاع `cmd/admin` عن `cmd/worker` (`ARCH-001`)

### السياق الفني الدقيق

1. في [cmd/admin/main.go](../../../../cmd/admin/main.go#L66-L72)، يستدعي `run()` الدالة `engineStatus.Ping(startupCtx)` ضمن `errors.Join(...)`، وإذا فشل الاتصال بـ `worker` يتوقف إقلاع `cmd/admin` بالكامل.
2. في [cmd/admin/main.go](../../../../cmd/admin/main.go#L146-L152)، تُدرج `readinessCheck` (`/readyz`) أيضاً `engineStatus.Ping(checkCtx)`؛ مما يعني أن توقف `worker` أو دخوله في `DrainDelay` يحوّل `/readyz` لـ `admin` إلى `503`.
3. في [cmd/worker/main.go](../../../../cmd/worker/main.go#L99-L103)، إذا فشل `net.Listen("tcp", cfg.WorkerHealthAddr)` فإن العامل يطبع تحذيراً فقط ويعطل خادم الصحة ونقطة `/internal/v1/engine/events/status` دون إيقاف نفسه.

### خطوات التنفيذ التفصيلية

1. **تعديل `cmd/admin/main.go`:**
   - إبقاء `openEngineStatusSource(cfg)` لتهيئة `statusclient.Client` عند الإقلاع (التحقق من صحة `ENGINE_STATUS_BASE_URL` و`ENGINE_STATUS_AUTH_TOKEN` ثابتاً بدون اتصال شبكي).
   - إزالة `engineStatus.Ping(startupCtx)` من كتلة الإقلاع الإلزامية (`L66-72`).
   - إزالة `engineStatus.Ping(checkCtx)` من `readinessCheck` (`L146-152`) بحيث يقتصر `/readyz` لـ `admin` على صحة اتصال `integrationPool` واكتمال مخطط التكامل ومخطط `UFIS Admin`.
2. **ضبط معالجة تعذر الوصول في `Replay`:**
   - التحقق في `internal/admin/events_http.go` / `internal/admin/service_events.go` من أن خطأ الشبكة/الاتصال القادم من `statusclient` أثناء `Replay` يُترجم إلى `503 Service Unavailable` (`ErrUnavailable`) ولا يتسبب في خطأ داخلي `500`.
3. **تشديد `cmd/worker/main.go`:**
   - في `L99-103`، إذا كان `cfg.EngineStatusToken != ""` وفشل `net.Listen("tcp", cfg.WorkerHealthAddr)`، يجب إرجاع الخطأ وإيقاف الإقلاع بدلاً من تجاهله بتحذير صامت (لأن نقطة الحالة الداخلية مطلوبة صراحةً بالتهيئة).
   - إبقاء السلوك الاختياري فقط عندما يكون `WORKER_HEALTH_ADDR` فارغاً و`ENGINE_STATUS_AUTH_TOKEN` فارغاً في البيئات المحلية البسيطة.
4. **الاختبار والتحقق:**
   - إضافة اختبار في `cmd/admin/main_test.go` يثبت أن `readinessCheck` ينجح و`GET /admin/v1/events` يعمل عندما لا يستجيب `ENGINE_STATUS_BASE_URL`، بينما يعيد `POST /admin/v1/events/{id}/replay` حالة `503`.
   - إضافة اختبار في `cmd/worker/main_test.go` يثبت فشل الإقلاع عند تعارض منفذ `WORKER_HEALTH_ADDR` مع ضبط `ENGINE_STATUS_AUTH_TOKEN`.

### خطة التراجع (Rollback)

- التراجع الموضعي على `cmd/admin/main.go` و`cmd/worker/main.go` عبر استعادة السطرين المتعلقين بـ `engineStatus.Ping` و`net.Listen` فقط دون أي أثر على قاعدة البيانات أو العقود.

---

## `P1-02` — إلغاء استدعاء `GetStatus` المزدوج في المسار الطبيعي لـ `UFIS` (`ARCH-003`)

### السياق الفني الدقيق

في [internal/orchestration/ufis_posting.go](../../../../internal/orchestration/ufis_posting.go#L15-L62):

- في `L16`: إذا كان `member.Status == "PENDING"`، يتم استدعاء `p.apply(...)` لتحويله إلى `"SUBMITTED"` ثم يُحدّث `member.Status = "SUBMITTED"` (`L24`).
- في `L26`: الشرط `if member.Status == "SUBMITTED" || member.Status == "RECONCILIATION_REQUIRED"` ينطبق فوراً على العضو الذي كان `PENDING` قبل سطرين، فيستدعي `p.engine.GetStatus(...)` دون مبرر قبل `p.engine.Submit(...)`.

### خطوات التنفيذ التفصيلية

1. في `processMember` داخل `internal/orchestration/ufis_posting.go`:
   - حفظ `wasPending := member.Status == "PENDING"` قبل `L16`.
   - تعديل شرط `L26` ليصبح:
     `if !wasPending && (member.Status == "SUBMITTED" || member.Status == "RECONCILIATION_REQUIRED")`
   - التأكد من أن `L41` (`if member.Status == "SUBMITTED" || member.Status == "RECONCILIATION_REQUIRED"`) لا يزال ينفذ `p.engine.Submit(...)` لكلتا الحالتين (الجديد والمستأنف بعد `ErrStatusNotFound`).
2. إضافة اختبارات في `internal/orchestration/ufis_processor_test.go`:
   - حالة 1: عضو `PENDING` -> يتحقق الاختبار من أن `GetStatus` لم يُستدعَ (`calls == 0`) وأن `Submit` استُدعي مرة واحدة.
   - حالة 2: عضو مستأنف بحالة `SUBMITTED` -> يتحقق الاختبار من استدعاء `GetStatus` أولاً (`calls == 1`)، وعدم استدعاء `Submit` إذا أعاد المحرك `StatusPosted`.

### خطة التراجع (Rollback)

- إزالة شرط `!wasPending` وإعادة السطر `L26` إلى صيغته السابقة؛ تغيير سلوكي آمن داخل دالة واحدة دون أثر على المخطط.
