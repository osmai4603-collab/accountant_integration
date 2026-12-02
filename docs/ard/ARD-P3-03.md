# سجل القرار والتنفيذ — `P3-03`

- **المهمة:** `P3-03`
- **المرحلة:** `P3`
- **تاريخ الإتمام:** 2026-12-02
- **الحالة عند الإغلاق:** منفذة
- **Commit:** غير متاح؛ لم يُنشأ commit.
- **البيئة:** PostgreSQL 18.6 محلي، ومخططان معزولان للتكامل والمحرك.

## 1. ملخص التنفيذ وحدوده

أُنشئ `tests/integration/isolation_and_ambiguous_outcome_test.go` لسيناريوهين:

1. يرسل الاختبار عبر API حدثاً صحيح التوقيع يحمل شركة غير مربوطة بالمصدر. يُعاد `202` لأن الاستقبال غير متزامن ويحفظ الحدث أولاً؛ ثم يرفضه `Processor` بالحالة `TERMINAL_FAILED` والرمز `UNAUTHORIZED_SOURCE_BINDING` قبل `EngineGateway`. يثبت الاختبار غياب سجل التسليم والقيد للشركة غير المخوّلة.
2. ينفذ Wrapper استدعاء `SDKGateway.Submit` الحقيقي حتى يرحّل المحرك القيد، ثم يخفي الرد بإرجاع `context.DeadlineExceeded`. يتحقق `GetStatus` من أن `RECONCILIATION_REQUIRED` التزمت في PostgreSQL قبل الاستعلام، ثم يستدعي البوابة الحقيقية ويؤكد `POSTED`. يسجل الاختبار استدعاء `Submit` واحداً و`GetStatus` واحداً وقيداً واحداً.

كشف السيناريو الثاني أن `Processor` كان ينقل الحدث إلى `RECONCILIATION_REQUIRED` وينهي الدورة دون استدعاء `GetStatus`. عولج ذلك بـ`CHG-004`؛ لا توجد إعادة إرسال عمياء ولا إضافة لمنطق retry التلقائي المؤجل إلى P4.

## 2. الملفات

| المسار | التغيير |
| --- | --- |
| `tests/integration/isolation_and_ambiguous_outcome_test.go` | فحص عزل الشركة ونتيجة المحرك الملتبسة مع PostgreSQL وSDK حقيقيين. |
| `internal/orchestration/processor.go` | حفظ حالة المصالحة ثم استعلام `GetStatus` وتطبيق النتيجة المؤكدة (`CHG-004`). |
| `internal/orchestration/processor_test.go` | اختبار تسلسل الحالة وفشل الاستعلام وعدم إعادة الإرسال. |

## 3. أدلة القبول

| المعيار | الدليل | النتيجة |
| --- | --- | --- |
| رفض شركة غير مربوطة بالمصدر قبل المحرك | حالة `TERMINAL_FAILED` ورسالة `UNAUTHORIZED_SOURCE_BINDING`، مع صفر `engine_submissions` و`account_moves` للشركة | محقق |
| عدم إعلان النجاح عند غموض الرد | Wrapper يقرأ `RECONCILIATION_REQUIRED` من DB داخل `GetStatus` قبل التفويض للمحرك | محقق |
| حسم النتيجة المؤكدة من دون Submit ثانٍ | حالة أخيرة `POSTED`، `SubmitCalls=1` و`GetStatusCalls=1` وقيد محرك واحد | محقق |

## 4. الاختبارات والفحوصات

- نجح `go test ./tests/integration -run '^TestTenantIsolationAndAmbiguousOutcome$' -count=1 -v` على PostgreSQL المحلي.
- نجح `go test ./tests/... -v -count=1` و`go test ./... -count=1` مع DSNs، دون تخطٍ لاختبارات P3.
- نجح `go build ./...`.

## 5. النواقص والمخاطر

إذا تعذر الاستعلام أو ظلت حالة المحرك `IN_PROGRESS` تبقى الحالة `RECONCILIATION_REQUIRED`. أتمتة المحاولات اللاحقة وعمليات DLQ/Replay خارج نطاق P3 وتبدأ في P4.
